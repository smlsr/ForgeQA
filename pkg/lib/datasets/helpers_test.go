package datasets

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const testProject = "p-hos"

// ordersBaseline loads the reference schema the skill ships.
func ordersBaseline(t testing.TB) Schema {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "skills", "synthetic-data", "examples", "orders-baseline.json"))
	if err != nil {
		t.Fatalf("reference schema: %v", err)
	}
	s, err := ParseSchema(raw)
	if err != nil {
		t.Fatalf("reference schema: %v", err)
	}
	return s
}

type env struct {
	engine  *Engine
	store   *fakes.ObjectStore
	catalog *MemoryCatalog
}

func newEnv(t testing.TB, prefix string) env {
	t.Helper()
	store := fakes.NewObjectStore()
	cat := NewMemoryCatalog()
	e, err := New(Config{ProjectID: testProject, Store: store, Catalog: cat, KeyPrefix: prefix})
	if err != nil {
		t.Fatal(err)
	}
	return env{engine: e, store: store, catalog: cat}
}

func ctx() context.Context { return context.Background() }

// canonical decodes data.json into table -> rows.
func canonical(t testing.TB, raw []byte) map[string][]map[string]any {
	t.Helper()
	var doc struct {
		Tables map[string][]map[string]any `json:"tables"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("data.json is not JSON: %v", err)
	}
	return doc.Tables
}

func fileNamed(t testing.TB, files []File, name string) File {
	t.Helper()
	for _, f := range files {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("no file %s in %v", name, fileNames(files))
	return File{}
}

func fileNames(files []File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Name
	}
	return out
}

// oneColumn builds a one-table dataset with a single column plus an id and
// returns that column's values.
func oneColumn(t testing.TB, c Column, rows int, seed int64, locales ...string) []any {
	t.Helper()
	s := Schema{Name: "probe", Locales: locales, Tables: []Table{{Name: "t", Rows: rows, Columns: []Column{c}}}}
	d, err := Build(s, seed)
	if err != nil {
		t.Fatalf("Build(%s): %v", c.Generator, err)
	}
	out := make([]any, len(d.Tables[0].Rows))
	for i, r := range d.Tables[0].Rows {
		out[i] = r[0]
	}
	return out
}
