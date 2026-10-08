package datasets

import (
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func tbl(rows int, cols ...Column) Schema {
	return Schema{Name: "probe", Tables: []Table{{Name: "t", Rows: rows, Columns: cols}}}
}

func TestDatasets_AC3_piiColumnNeedsMaskedGenerator(t *testing.T) {
	err := Validate(tbl(5, Column{Name: "card_number", Generator: "text"}))
	if !HasCode(err, CodePIIColumn) {
		t.Fatalf("err = %v, want %s", err, CodePIIColumn)
	}
	if CodePIIColumn != "pii_column_requires_masked_generator" {
		t.Errorf("code = %q", CodePIIColumn)
	}
	if !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("the error does not match ports.ErrInvalid")
	}

	if err := Validate(tbl(5, Column{Name: "card_number", Generator: "template:'tok_{{uuid}}'"})); err != nil {
		t.Errorf("template tok_{{uuid}} on card_number: %v", err)
	}
	if err := Validate(tbl(5, Column{Name: "card_number", Generator: "text", Pattern: "4111-####-####-####"})); err != nil {
		t.Errorf("masked pattern on card_number: %v", err)
	}
	if _, err := Build(tbl(5, Column{Name: "card_number", Generator: "text"}), 1); !HasCode(err, CodePIIColumn) {
		t.Errorf("Build must refuse a PII column too, err = %v", err)
	}
}

func TestDatasets_AC3_piiColumnNames(t *testing.T) {
	flagged := []string{"card_number", "cardNumber", "CardNumber", "credit_card", "card", "ssn", "SSN", "user_ssn", "pan", "pan_number", "customerPan", "cvv", "social_security_number", "cc-number"}
	clean := []string{"cardinality", "discard", "scorecard", "company", "panel", "span", "expand", "id", "email", "status"}
	for _, n := range flagged {
		if !IsPIIColumnName(n) {
			t.Errorf("%q should be flagged", n)
		}
	}
	for _, n := range clean {
		if IsPIIColumnName(n) {
			t.Errorf("%q should not be flagged", n)
		}
	}
}

func TestDatasets_AC5_validationCodes(t *testing.T) {
	ref := func(g string) Column { return Column{Name: "r", Generator: g} }
	id := Column{Name: "id", Generator: "uuid", Unique: true}
	cases := []struct {
		name string
		s    Schema
		code string
	}{
		{"bad dataset name", Schema{Name: "Bad Name", Tables: tbl(1, id).Tables}, CodeNameInvalid},
		{"no tables", Schema{Name: "x"}, CodeNoTables},
		{"bad table name", Schema{Name: "x", Tables: []Table{{Name: "T-1", Columns: []Column{id}}}}, CodeTableInvalid},
		{"duplicate table", Schema{Name: "x", Tables: []Table{{Name: "t", Columns: []Column{id}}, {Name: "t", Columns: []Column{id}}}}, CodeTableDuplicate},
		{"no columns", Schema{Name: "x", Tables: []Table{{Name: "t"}}}, CodeNoColumns},
		{"bad column name", tbl(1, Column{Name: "Bad", Generator: "uuid"}), CodeColumnInvalid},
		{"duplicate column", tbl(1, id, id), CodeColumnDuplicate},
		{"too many rows", tbl(MaxRows+1, id), CodeRowsOutOfRange},
		{"negative rows", tbl(-1, id), CodeRowsOutOfRange},
		{"unknown generator", tbl(1, Column{Name: "c", Generator: "bogus"}), CodeUnknownGenerator},
		{"missing generator", tbl(1, Column{Name: "c"}), CodeGeneratorRequired},
		{"ref format", tbl(1, ref("ref:nodot")), CodeRefInvalid},
		{"ref unknown table", tbl(1, ref("ref:nope.id")), CodeRefUnknownTable},
		{"ref unknown column", tbl(1, id, ref("ref:t.nope")), CodeRefUnknownColumn},
		{"ref target not unique", tbl(1, Column{Name: "k", Generator: "int"}, ref("ref:t.k")), CodeRefTargetNotUnique},
		{"ref target nullable", tbl(1, Column{Name: "k", Generator: "int", Unique: true, Nullable: true}, ref("ref:t.k")), CodeRefTargetNotUnique},
		{"self reference is a cycle", tbl(1, id, ref("ref:t.id")), CodeRelationCycle},
		{"enum without values", tbl(1, Column{Name: "c", Generator: "enum"}), CodeEnumValuesRequired},
		{"enum mixed values", tbl(1, Column{Name: "c", Generator: "enum", Values: []any{"a", 1.0}}), CodeValueInvalid},
		{"enum NUL", tbl(1, Column{Name: "c", Generator: "enum", Values: []any{"a\x00"}}), CodeValueInvalid},
		{"unique enum too small", tbl(5, Column{Name: "c", Generator: "enum", Values: []any{"a", "b"}, Unique: true}), CodeUniqueCapacityExceeded},
		{"unique bool", tbl(3, Column{Name: "c", Generator: "bool", Unique: true}), CodeUniqueCapacityExceeded},
		{"unique int range", tbl(20, Column{Name: "c", Generator: "int", Min: f64(0), Max: f64(5), Unique: true}), CodeUniqueCapacityExceeded},
		{"weighted not json", tbl(1, Column{Name: "c", Generator: "weighted:abc"}), CodeWeightedInvalid},
		{"weighted empty", tbl(1, Column{Name: "c", Generator: "weighted:[]"}), CodeWeightedInvalid},
		{"weighted zero weight", tbl(1, Column{Name: "c", Generator: `weighted:[["a",0]]`}), CodeWeightedInvalid},
		{"weighted mixed types", tbl(1, Column{Name: "c", Generator: `weighted:[["a",1],[2,1]]`}), CodeWeightedInvalid},
		{"template unclosed", tbl(1, Column{Name: "c", Generator: "template:'a{{uuid'"}), CodeTemplateInvalid},
		{"template unknown placeholder", tbl(1, Column{Name: "c", Generator: "template:'{{nope}}'"}), CodeTemplateInvalid},
		{"template enum placeholder", tbl(1, Column{Name: "c", Generator: "template:'{{enum}}'"}), CodeTemplateInvalid},
		{"template digits length", tbl(1, Column{Name: "c", Generator: "template:'{{digits:0}}'"}), CodeTemplateInvalid},
		{"pattern with another generator", tbl(1, Column{Name: "c", Generator: "uuid", Pattern: "##"}), CodePatternInvalid},
		{"pattern trailing backslash", tbl(1, Column{Name: "c", Generator: "text", Pattern: `ab\`}), CodePatternInvalid},
		{"int range reversed", tbl(1, Column{Name: "c", Generator: "int", Min: f64(5), Max: f64(1)}), CodeRangeInvalid},
		{"int range fractional", tbl(1, Column{Name: "c", Generator: "int", Min: f64(0.5)}), CodeRangeInvalid},
		{"float range reversed", tbl(1, Column{Name: "c", Generator: "float", Min: f64(5), Max: f64(1)}), CodeRangeInvalid},
		{"date reversed", tbl(1, Column{Name: "c", Generator: "date", From: "2025-01-02", To: "2025-01-01"}), CodeRangeInvalid},
		{"date unparsable", tbl(1, Column{Name: "c", Generator: "date", From: "yesterday"}), CodeRangeInvalid},
		{"unknown type", tbl(1, Column{Name: "c", Generator: "uuid", Type: "blob"}), CodeTypeInvalid},
		{"type mismatch", tbl(1, Column{Name: "c", Generator: "uuid", Type: "int"}), CodeTypeMismatch},
		{"unknown locale", Schema{Name: "x", Locales: []string{"xx_XX"}, Tables: tbl(1, id).Tables}, CodeUnknownLocale},
		{"relation conflict", Schema{Name: "x", Tables: []Table{{Name: "p", Rows: 1, Columns: []Column{id}}, {Name: "c", Rows: 1, Columns: []Column{{Name: "pid", Generator: "uuid"}}}}, Relations: []Relation{{From: "c.pid", To: "p.id"}}}, CodeRelationConflict},
		{"relation unknown column", Schema{Name: "x", Tables: tbl(1, id).Tables, Relations: []Relation{{From: "t.nope", To: "t.id"}}}, CodeRefUnknownColumn},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.s)
			if !HasCode(err, tc.code) {
				t.Fatalf("err = %v, want code %s", err, tc.code)
			}
			if !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("err does not match ports.ErrInvalid")
			}
		})
	}
}

func TestDatasets_AC5_cycleIsReportedWithItsPath(t *testing.T) {
	s := Schema{Name: "x", Tables: []Table{
		{Name: "a", Rows: 1, Columns: []Column{{Name: "id", Generator: "uuid", Unique: true}, {Name: "b_id", Generator: "ref:b.id"}}},
		{Name: "b", Rows: 1, Columns: []Column{{Name: "id", Generator: "uuid", Unique: true}, {Name: "a_id", Generator: "ref:a.id"}}},
	}}
	err := Validate(s)
	if !HasCode(err, CodeRelationCycle) {
		t.Fatalf("err = %v", err)
	}
}

func TestDatasets_AC5_everyIssueIsListed(t *testing.T) {
	err := Validate(Schema{Name: "BAD", Tables: []Table{{Name: "t", Rows: 1, Columns: []Column{{Name: "card", Generator: "text"}, {Name: "c", Generator: "bogus"}}}}})
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Issues) != 3 {
		t.Fatalf("err = %v, want 3 issues (name, pii, generator)", err)
	}
}

func TestDatasets_AC5_parseSchemaRejectsUnknownFields(t *testing.T) {
	if _, err := ParseSchema([]byte(`{"name":"x","tabels":[]}`)); !HasCode(err, CodeSchemaMalformed) {
		t.Errorf("unknown field: err = %v", err)
	}
	if _, err := ParseSchema([]byte(`{"name":"x"} {}`)); !HasCode(err, CodeSchemaMalformed) {
		t.Errorf("trailing data: err = %v", err)
	}
	if _, err := ParseSchema([]byte(`not json`)); !HasCode(err, CodeSchemaMalformed) {
		t.Errorf("bad json: err = %v", err)
	}
}

func TestDatasets_AC5_relationsDeclareForeignKeys(t *testing.T) {
	s := Schema{Name: "x", Tables: []Table{
		{Name: "child", Rows: 20, Columns: []Column{{Name: "parent_id"}}},
		{Name: "parent", Rows: 5, Columns: []Column{{Name: "id", Generator: "uuid", Unique: true}}},
	}, Relations: []Relation{{From: "child.parent_id", To: "parent.id"}}}
	d, err := Build(s, 9)
	if err != nil {
		t.Fatal(err)
	}
	if d.Tables[0].Name != "parent" || d.Tables[1].Name != "child" {
		t.Fatalf("order = %s, %s; parents must come first", d.Tables[0].Name, d.Tables[1].Name)
	}
	ids := map[any]bool{}
	for _, r := range d.Tables[0].Rows {
		ids[r[0]] = true
	}
	for _, r := range d.Tables[1].Rows {
		if !ids[r[0]] {
			t.Fatalf("child.parent_id %v has no parent", r[0])
		}
	}
}
