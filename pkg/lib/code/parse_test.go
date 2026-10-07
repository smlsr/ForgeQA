package code

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

type langCase struct {
	file    string
	lang    Language
	symbols []string
	calls   []string
	imports []string
}

var langCases = []langCase{
	{"sample.go", Go,
		[]string{"Store", "Order", "Total", "helper", "Order.Price"},
		[]string{"helper", "Total", "Sprint"},
		[]string{"fmt", "example.com/svc/pkg/common"}},
	{"sample.ts", TypeScript,
		[]string{"Order", "Id", "OrderService", "OrderService.total", "applyTax", "fmt"},
		[]string{"applyTax"},
		[]string{"./panel", "../util"}},
	{"sample.js", JavaScript,
		[]string{"OrderService", "OrderService.total", "applyTax", "fmt"},
		[]string{"applyTax", "require"},
		[]string{"./util", "./panel.js"}},
	{"sample.py", Python,
		[]string{"Service", "Service.total", "apply_tax"},
		[]string{"helper"},
		[]string{"os", ".util"}},
	{"Sample.java", Java,
		[]string{"OrderService", "OrderService.total", "OrderService.name"},
		[]string{"tax"},
		[]string{"svc.util.Helper"}},
}

func qualified(f FileIndex) []string {
	var out []string
	for _, s := range f.Symbols {
		out = append(out, s.Qualified())
	}
	sort.Strings(out)
	return out
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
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

// checkLanguages is shared by the default build and the tree-sitter build.
func checkLanguages(t *testing.T, p Parser) {
	t.Helper()
	for _, c := range langCases {
		src, err := os.ReadFile(filepath.Join("testdata", "langs", c.file))
		if err != nil {
			t.Fatal(err)
		}
		f, err := p.Parse(c.lang, c.file, src)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if got, want := qualified(f), sortedCopy(c.symbols); !equalStrings(got, want) {
			t.Errorf("%s symbols = %v, want %v", c.file, got, want)
		}
		for _, want := range c.calls {
			found := false
			for _, call := range f.Calls {
				found = found || call.Name == want
			}
			if !found {
				t.Errorf("%s: no call to %q in %v", c.file, want, f.Calls)
			}
		}
		if got, want := sortedCopy(f.Imports), sortedCopy(c.imports); !equalStrings(got, want) {
			t.Errorf("%s imports = %v, want %v", c.file, got, want)
		}
		for _, s := range f.Symbols {
			if s.Line < 1 || s.EndLine < s.Line {
				t.Errorf("%s: symbol %s has lines %d-%d", c.file, s.Name, s.Line, s.EndLine)
			}
		}
	}
}

func TestCode_AC6_parsesFiveLanguages(t *testing.T) {
	checkLanguages(t, DefaultParser())
}

func TestCode_AC6_lexicalParserOnItsOwn(t *testing.T) {
	for _, c := range langCases {
		if c.lang == Go {
			continue
		}
		src, _ := os.ReadFile(filepath.Join("testdata", "langs", c.file))
		f, err := lexicalParser{}.Parse(c.lang, c.file, src)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := qualified(f), sortedCopy(c.symbols); !equalStrings(got, want) {
			t.Errorf("%s symbols = %v, want %v", c.file, got, want)
		}
	}
	if _, err := (lexicalParser{}).Parse(Go, "x.go", nil); err == nil {
		t.Error("the lexical parser must refuse Go")
	}
}

func TestCode_symbolRangesCoverBodies(t *testing.T) {
	src, _ := os.ReadFile(filepath.Join("testdata", "langs", "sample.go"))
	f, err := DefaultParser().Parse(Go, "sample.go", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range f.Symbols {
		if s.Name == "helper" && s.EndLine-s.Line != 3 {
			t.Errorf("helper spans %d-%d, want 4 lines", s.Line, s.EndLine)
		}
	}
}

func TestCode_languageOf(t *testing.T) {
	for path, want := range map[string]Language{"a/b.go": Go, "x.tsx": TypeScript, "x.mjs": JavaScript, "x.py": Python, "X.JAVA": Java} {
		if got, ok := LanguageOf(path); !ok || got != want {
			t.Errorf("LanguageOf(%q) = %q, %v", path, got, ok)
		}
	}
	if _, ok := LanguageOf("README.md"); ok {
		t.Error("markdown is not a language")
	}
	if _, ok := LanguageOf("Makefile"); ok {
		t.Error("a file without an extension is not a language")
	}
}
