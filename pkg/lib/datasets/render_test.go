package datasets

import (
	"encoding/csv"
	"regexp"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

// childFirst declares the child before its parent on purpose: FK-safe order
// must come from the relations, not from the order in the file.
func childFirst() Schema {
	return Schema{Name: "shop", Tables: []Table{
		{Name: "refunds", Rows: 3, Columns: []Column{
			{Name: "id", Generator: "uuid", Unique: true},
			{Name: "order_id", Generator: "ref:orders.id"},
		}},
		{Name: "orders", Rows: 250, Columns: []Column{
			{Name: "id", Generator: "uuid", Unique: true},
			{Name: "customer_id", Generator: "ref:customers.id"},
			{Name: "status", Generator: "enum", Values: []any{"it's paid", "O'Brien"}},
			{Name: "note", Generator: "text", Nullable: true},
			{Name: "paid", Generator: "bool"},
			{Name: "total", Generator: "money"},
			{Name: "qty", Generator: "int"},
		}},
		{Name: "customers", Rows: 4, Columns: []Column{
			{Name: "id", Generator: "uuid", Unique: true},
			{Name: "name", Generator: "name"},
		}},
	}}
}

func TestDatasets_AC4_sqlInsertsInFKOrder(t *testing.T) {
	d, err := Build(childFirst(), 5)
	if err != nil {
		t.Fatal(err)
	}
	sql := string(d.SQL())

	insertRe := regexp.MustCompile(`(?m)^INSERT INTO "([a-z_]+)" \(`)
	var order []string
	for _, m := range insertRe.FindAllStringSubmatch(sql, -1) {
		order = append(order, m[1])
	}
	want := []string{"customers", "orders", "orders", "orders", "refunds"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("INSERT order = %v, want %v (parents first, 100 rows per statement)", order, want)
	}

	if !strings.Contains(sql, "'it''s paid'") || !strings.Contains(sql, "'O''Brien'") {
		t.Errorf("single quotes are not doubled")
	}
	if !strings.Contains(sql, "NULL") {
		t.Errorf("nullable column never rendered NULL in 250 rows")
	}
	if !strings.Contains(sql, "TRUE") || !strings.Contains(sql, "FALSE") {
		t.Errorf("booleans are not TRUE/FALSE")
	}
	if strings.Count(sql, ";\n") != 5 {
		t.Errorf("want 5 statements, got %d", strings.Count(sql, ";\n"))
	}
	if !strings.HasPrefix(sql, "-- forge-qa synthetic dataset shop, generator v"+GeneratorVersion+"\n") {
		t.Errorf("header = %q", strings.SplitN(sql, "\n", 2)[0])
	}

	ddl := string(d.DDL())
	pos := func(s string) int { return strings.Index(ddl, `CREATE TABLE "`+s+`"`) }
	if !(pos("customers") < pos("orders") && pos("orders") < pos("refunds")) {
		t.Errorf("DDL is not parents first:\n%s", ddl)
	}
	for _, frag := range []string{
		`"customer_id" uuid NOT NULL REFERENCES "customers" ("id")`,
		`"order_id" uuid NOT NULL REFERENCES "orders" ("id")`,
		`"id" uuid NOT NULL UNIQUE`,
		`"note" text,`,
		`"total" numeric NOT NULL`,
		`"qty" bigint NOT NULL`,
		`"paid" boolean NOT NULL`,
	} {
		if !strings.Contains(ddl, frag) {
			t.Errorf("DDL lacks %q:\n%s", frag, ddl)
		}
	}
}

func TestDatasets_AC4_everyFormatIsRenderedFromTheSameRows(t *testing.T) {
	d, err := Build(childFirst(), 5)
	if err != nil {
		t.Fatal(err)
	}
	files := d.Files()
	names := fileNames(files)
	if strings.Join(names, ",") != "data.json,customers.csv,orders.csv,refunds.csv,schema.sql,data.sql" {
		t.Fatalf("files = %v", names)
	}
	rows := canonical(t, fileNamed(t, files, "data.json").Content)
	for _, tb := range d.Tables {
		recs, err := csv.NewReader(strings.NewReader(string(fileNamed(t, files, tb.Name+".csv").Content))).ReadAll()
		if err != nil {
			t.Fatalf("%s.csv: %v", tb.Name, err)
		}
		if len(recs) != len(tb.Rows)+1 || strings.Join(recs[0], ",") != strings.Join(tb.Columns, ",") {
			t.Errorf("%s.csv has %d records and header %v", tb.Name, len(recs), recs[0])
		}
		if len(rows[tb.Name]) != len(tb.Rows) {
			t.Errorf("data.json %s has %d rows, want %d", tb.Name, len(rows[tb.Name]), len(tb.Rows))
		}
	}
	if got := len(FilesFor(files, FormatCSV)); got != 3 {
		t.Errorf("csv files = %d", got)
	}
	if got := len(FilesFor(files, FormatSQL)); got != 2 {
		t.Errorf("sql files = %d", got)
	}
}

func TestDatasets_AC4_csvQuotesAndNulls(t *testing.T) {
	tb := TableData{Name: "t", Columns: []string{"a", "b", "c"}, Rows: [][]any{{"x,y", nil, int64(3)}, {"say \"hi\"", 1.5, true}}}
	want := "a,b,c\n\"x,y\",,3\n\"say \"\"hi\"\"\",1.5,true\n"
	if got := string(tb.CSV()); got != want {
		t.Errorf("csv = %q, want %q", got, want)
	}
}

func TestDatasets_AC4_jsonKeepsColumnOrderAndSkipsHTMLEscapes(t *testing.T) {
	d, err := Build(Schema{Name: "x", Tables: []Table{{Name: "t", Rows: 2, Columns: []Column{
		{Name: "z", Generator: "template:'<b>&{{row}}'"},
		{Name: "a", Generator: "int", Min: f64(1), Max: f64(1)},
	}}}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"tables\":{\n\"t\":[\n{\"z\":\"<b>&1\",\"a\":1},\n{\"z\":\"<b>&2\",\"a\":1}\n]\n}}\n"
	if got := string(d.JSON()); got != want {
		t.Errorf("json = %q\nwant   %q", got, want)
	}
}

func TestDatasets_AC5_fingerprintIgnoresTheFormat(t *testing.T) {
	d, err := Build(childFirst(), 5)
	if err != nil {
		t.Fatal(err)
	}
	e, _ := Build(childFirst(), 5)
	if d.Fingerprint() != e.Fingerprint() {
		t.Errorf("same seed, different fingerprint")
	}
	f, _ := Build(childFirst(), 6)
	if d.Fingerprint() == f.Fingerprint() {
		t.Errorf("seeds 5 and 6 share a fingerprint")
	}
}

func TestDatasets_AC5_aNewTableDoesNotMoveTheOthers(t *testing.T) {
	base := childFirst()
	more := childFirst()
	more.Tables = append(more.Tables, Table{Name: "extra", Rows: 3, Columns: []Column{{Name: "id", Generator: "uuid"}}})
	a, _ := Build(base, 5)
	b, err := Build(more, 5)
	if err != nil {
		t.Fatal(err)
	}
	for i, tb := range a.Tables {
		for j := range tb.Rows {
			for k := range tb.Rows[j] {
				if b.Tables[i].Name == tb.Name && b.Tables[i].Rows[j][k] != tb.Rows[j][k] {
					t.Fatalf("table %s row %d changed when an unrelated table was added", tb.Name, j)
				}
			}
		}
	}
}

func TestDatasets_AC5_portConformance(t *testing.T) {
	portstest.DatasetsSuite(t, func() ports.Datasets {
		e := newEnv(t, "")
		return NewPort(e.engine)
	})
}
