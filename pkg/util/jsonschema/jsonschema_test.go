package jsonschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/schemas"
)

const fixtureRoot = "../../../fixtures/data/schemas"

func readFixture(t *testing.T, kind, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureRoot, kind, file))
	if err != nil {
		t.Fatalf("fixture %s/%s: %v", kind, file, err)
	}
	return b
}

func TestValidate_AC3_ticketKindPointer(t *testing.T) {
	doc := `{
	  "summary": "s", "issueType": "Story", "why": "w", "what": "x",
	  "acceptanceCriteria": [
	    {"id": "AC-1", "kind": "sometimes", "text": "Given a, when b, then c"},
	    {"id": "AC-2", "kind": "happy", "text": "Given d, when e, then f"}
	  ]
	}`
	err := Validate("ticket", []byte(doc))
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want *ValidationError, got %T: %v", err, err)
	}
	if !ve.Has("/acceptanceCriteria/0/kind") {
		t.Fatalf("no violation at /acceptanceCriteria/0/kind: %v", ve.Violations)
	}
	if ve.Has("/acceptanceCriteria/1/kind") {
		t.Fatalf("the valid second criterion was reported: %v", ve.Violations)
	}
	if !strings.Contains(err.Error(), "ticket.json: /acceptanceCriteria/0/kind: value must be one of") {
		t.Fatalf("error text lacks schema, pointer and rule: %v", err)
	}
}

func TestValidate_AC3_ticketFixtureFailsAtKindPointer(t *testing.T) {
	err := Validate("schemas/ticket.json", readFixture(t, "invalid", "ticket.json"))
	var ve *ValidationError
	if !errors.As(err, &ve) || !ve.Has("/acceptanceCriteria/0/kind") {
		t.Fatalf("got %v", err)
	}
}

func TestValidate_AC3_otherPointers(t *testing.T) {
	cases := []struct {
		name, doc, pointer string
	}{
		{"bad ac id", `{"summary":"s","issueType":"Story","why":"w","what":"x","acceptanceCriteria":[{"id":"AC-x","kind":"happy","text":"t"}]}`, "/acceptanceCriteria/0/id"},
		{"missing what", `{"summary":"s","issueType":"Story","why":"w","acceptanceCriteria":[{"id":"AC-1","kind":"happy","text":"t"}]}`, ""},
		{"empty criteria", `{"summary":"s","issueType":"Story","why":"w","what":"x","acceptanceCriteria":[]}`, "/acceptanceCriteria"},
		{"too many impacts", `{"summary":"s","issueType":"Story","why":"w","what":"x","acceptanceCriteria":[{"id":"AC-1","kind":"happy","text":"t"}],"releaseNotes":{"title":"t","description":"d","audience":"internal","visibility":"silent","impacts":["a","b","c","d"]}}`, "/releaseNotes/impacts"},
		{"wrong issue type", `{"summary":"s","issueType":"Epic","why":"w","what":"x","acceptanceCriteria":[{"id":"AC-1","kind":"happy","text":"t"}]}`, "/issueType"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var ve *ValidationError
			if err := Validate("ticket", []byte(c.doc)); !errors.As(err, &ve) || !ve.Has(c.pointer) {
				t.Fatalf("want a violation at %q, got %v", c.pointer, err)
			}
		})
	}
}

func TestValidate_validTicketPasses(t *testing.T) {
	if err := Validate("ticket", readFixture(t, "valid", "ticket.json")); err != nil {
		t.Fatal(err)
	}
}

func TestValidate_namesAreNormalised(t *testing.T) {
	doc := readFixture(t, "valid", "ticket.json")
	for _, name := range []string{"ticket", "ticket.json", "schemas/ticket.json"} {
		if err := Validate(name, doc); err != nil {
			t.Errorf("Validate(%q): %v", name, err)
		}
	}
}

func TestValidate_unknownSchemaAndBadJSON(t *testing.T) {
	if err := Validate("nope", []byte(`{}`)); !errors.Is(err, ErrUnknownSchema) {
		t.Fatalf("unknown schema: %v", err)
	}
	if err := Validate("ticket", []byte(`{not json`)); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("bad json: %v", err)
	}
	if err := Validate("ticket", nil); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("empty document: %v", err)
	}
	var ve *ValidationError
	if err := Validate("ticket", []byte(`[]`)); !errors.As(err, &ve) || !ve.Has("") {
		t.Fatalf("wrong root type should be a root violation: %v", err)
	}
}

func TestValidate_errorNeverEchoesDocumentValues(t *testing.T) {
	secret := "tok-SECRET-VALUE-123"
	doc := `{"summary":"s","issueType":"` + secret + `","why":"w","what":"x","acceptanceCriteria":[{"id":"AC-1","kind":"happy","text":"t"}]}`
	err := Validate("ticket", []byte(doc))
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("validation error leaks a document value: %v", err)
	}
}

func TestValidator_compiledSchemasAreCached(t *testing.T) {
	v := New(schemas.FS)
	for i := 0; i < 3; i++ {
		if err := v.Validate("ticket", readFixture(t, "valid", "ticket.json")); err != nil {
			t.Fatal(err)
		}
	}
	if len(v.cache) != 1 {
		t.Fatalf("cache has %d entries, want 1", len(v.cache))
	}
	first := v.cache["ticket.json"]
	_ = v.Validate("ticket", []byte(`{}`))
	if v.cache["ticket.json"] != first {
		t.Fatal("schema was recompiled")
	}
}

func TestValidator_concurrentUse(t *testing.T) {
	v := New(schemas.FS)
	doc := readFixture(t, "valid", "ticket.json")
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, name := range []string{"ticket", "verdict", "run-request"} {
				_ = v.Validate(name, doc)
			}
		}()
	}
	wg.Wait()
}

func TestValidator_customFS(t *testing.T) {
	fsys := fstest.MapFS{"thing.json": {Data: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","required":["a"],"properties":{"a":{"type":"integer"}}}`)}}
	v := New(fsys)
	if err := v.Validate("thing", []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	var ve *ValidationError
	if err := v.Validate("thing", []byte(`{"a":"x"}`)); !errors.As(err, &ve) || !ve.Has("/a") {
		t.Fatalf("got %v", err)
	}
	if got := v.Names(); len(got) != 1 || got[0] != "thing.json" {
		t.Fatalf("Names() = %v", got)
	}
}

func TestSchemas_AC6_validFixture(t *testing.T) {
	for _, s := range common.Schemas() {
		t.Run(s.File, func(t *testing.T) {
			if err := Validate(s.File, readFixture(t, "valid", s.File)); err != nil {
				t.Fatalf("valid fixture rejected: %v", err)
			}
		})
	}
}

func TestSchemas_AC6_invalidFixture(t *testing.T) {
	for _, s := range common.Schemas() {
		t.Run(s.File, func(t *testing.T) {
			err := Validate(s.File, readFixture(t, "invalid", s.File))
			var ve *ValidationError
			if !errors.As(err, &ve) || len(ve.Violations) == 0 {
				t.Fatalf("invalid fixture accepted or failed for another reason: %v", err)
			}
		})
	}
}

func TestSchemas_AC6_everySchemaFileHasAFixturePairAndAType(t *testing.T) {
	registered := map[string]bool{}
	for _, s := range common.Schemas() {
		registered[s.File] = true
	}
	embedded := Names()
	if len(embedded) != len(registered) {
		t.Fatalf("%d embedded schemas, %d registered types", len(embedded), len(registered))
	}
	for _, n := range embedded {
		if !registered[n] {
			t.Errorf("schemas/%s has no Go type in common.Schemas()", n)
		}
	}
	for _, kind := range []string{"valid", "invalid"} {
		entries, err := os.ReadDir(filepath.Join(fixtureRoot, kind))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		if len(names) != len(registered) {
			t.Errorf("%s/ has %d files, want %d", kind, len(names), len(registered))
		}
		for _, n := range names {
			if !registered[n] {
				t.Errorf("fixture %s/%s has no schema", kind, n)
			}
		}
	}
}

// A fixture that the schema accepts must also decode into the Go type the schema came from
// (no unknown fields) and re-encode to a document the schema still accepts.
func TestSchemas_AC6_validFixturesRoundTripThroughGoTypes(t *testing.T) {
	for _, s := range common.Schemas() {
		t.Run(s.File, func(t *testing.T) {
			raw := readFixture(t, "valid", s.File)
			ptr := newOf(s)
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(ptr); err != nil {
				t.Fatalf("decode into %s: %v", s.Type, err)
			}
			out, err := json.Marshal(ptr)
			if err != nil {
				t.Fatal(err)
			}
			if err := Validate(s.File, out); err != nil {
				t.Fatalf("re-encoded document no longer validates: %v\n%s", err, out)
			}
		})
	}
}

func TestSchemas_everyPropertyHasADescription(t *testing.T) {
	for _, name := range Names() {
		raw, err := schemas.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		walkProperties(t, name, "", doc)
		if defs, ok := doc["$defs"].(map[string]any); ok {
			for dn, d := range defs {
				walkProperties(t, name, "$defs/"+dn, d.(map[string]any))
			}
		}
	}
}

func walkProperties(t *testing.T, file, at string, node map[string]any) {
	t.Helper()
	props, _ := node["properties"].(map[string]any)
	for name, p := range props {
		pm := p.(map[string]any)
		if d, _ := pm["description"].(string); strings.TrimSpace(d) == "" {
			t.Errorf("%s %s.%s has no description", file, at, name)
		}
	}
}
