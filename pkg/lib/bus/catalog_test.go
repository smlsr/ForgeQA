package bus

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type docRow struct {
	required, optional []string
}

// parseBusEvents reads the Publish table of BUS_EVENTS.md: type -> data keys.
func parseBusEvents(t *testing.T) map[string]docRow {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "technical", "contracts", "BUS_EVENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]docRow{}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "| com.forgeqa.") {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) != 5 {
			t.Fatalf("row has %d cells, want 5: %s", len(cells), line)
		}
		var row docRow
		for _, tok := range regexp.MustCompile(`[,\s]+`).Split(strings.TrimSpace(cells[3]), -1) {
			if tok == "" {
				continue
			}
			key := strings.ReplaceAll(strings.TrimSuffix(tok, "?"), "[]", "")
			if strings.HasSuffix(tok, "?") {
				row.optional = append(row.optional, key)
			} else {
				row.required = append(row.required, key)
			}
		}
		rows[strings.TrimSpace(cells[0])] = row
	}
	if len(rows) == 0 {
		t.Fatal("no event rows found in BUS_EVENTS.md")
	}
	return rows
}

// typeConsts returns every string constant declared in types.go.
func typeConsts(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			for _, v := range spec.(*ast.ValueSpec).Values {
				lit, ok := v.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, s)
			}
		}
	}
	return out
}

func sorted(in []string) []string {
	out := append([]string{}, in...)
	sort.Strings(out)
	return out
}

func equal(a, b []string) bool {
	a, b = sorted(a), sorted(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBus_AC3_TypesMatchBusEventsDoc(t *testing.T) {
	rows := parseBusEvents(t)
	consts := typeConsts(t)

	inConsts := map[string]bool{}
	for _, c := range consts {
		inConsts[c] = true
		if _, ok := rows[c]; !ok {
			t.Errorf("const %q is in types.go but not in BUS_EVENTS.md", c)
		}
		if _, ok := Catalog[c]; !ok {
			t.Errorf("const %q has no Catalog entry", c)
		}
	}
	for typ := range rows {
		if !inConsts[typ] {
			t.Errorf("type %q is in BUS_EVENTS.md but not a const in types.go", typ)
		}
	}
	for typ := range Catalog {
		if !inConsts[typ] {
			t.Errorf("Catalog key %q is not a const in types.go", typ)
		}
	}
	if len(consts) != len(rows) || len(consts) != len(Catalog) {
		t.Errorf("counts differ: consts %d, doc rows %d, catalog %d", len(consts), len(rows), len(Catalog))
	}
}

func TestBus_AC3_CatalogKeysMatchBusEventsDoc(t *testing.T) {
	for typ, row := range parseBusEvents(t) {
		spec := Catalog[typ]
		if !equal(spec.Required, row.required) {
			t.Errorf("%s required keys: catalog %v, doc %v", typ, sorted(spec.Required), sorted(row.required))
		}
		if !equal(spec.Optional, row.optional) {
			t.Errorf("%s optional keys: catalog %v, doc %v", typ, sorted(spec.Optional), sorted(row.optional))
		}
		if len(spec.Publishers) == 0 || len(spec.Subscribers) == 0 {
			t.Errorf("%s needs at least one publisher and one subscriber, got %v / %v", typ, spec.Publishers, spec.Subscribers)
		}
	}
}

func TestBus_AC3_NoCatalogKeyIsForbidden(t *testing.T) {
	for typ, spec := range Catalog {
		for _, key := range append(append([]string{}, spec.Required...), spec.Optional...) {
			if forbiddenKey.MatchString(key) {
				t.Errorf("%s declares key %q that the redaction guard refuses", typ, key)
			}
		}
	}
}

func TestBus_AC3_UnknownTypeRefused(t *testing.T) {
	fb := NewFakeBus("qa-api")
	err := fb.Publish(context.Background(), Event{Type: "com.forgeqa.made.up", Subject: "r1", Data: map[string]any{"runId": "r1"}})
	if !errors.Is(err, ErrUnknownType) || err.Error() != "bus: unknown type" {
		t.Fatalf("err = %v, want bus: unknown type", err)
	}
	if n := len(fb.Events()); n != 0 {
		t.Fatalf("recorded %d events, want 0", n)
	}

	side := &stubSidecar{}
	pub := NewDaprPublisher("qa-api", withClientFactory(func() (pubsubClient, error) { return side, nil }))
	if err := pub.Publish(context.Background(), Event{Type: "com.forgeqa.made.up"}); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("DaprPublisher err = %v, want ErrUnknownType", err)
	}
	if side.count() != 0 {
		t.Fatal("DaprPublisher sent an unknown type")
	}
}
