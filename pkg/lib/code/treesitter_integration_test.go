//go:build integration && cgo

package code

import "testing"

func TestCode_AC6_treeSitterParsesFiveLanguages(t *testing.T) {
	if !TreeSitterBuilt || DefaultParser().Name() != "tree-sitter" {
		t.Fatalf("integration build must parse with tree-sitter, got %s", DefaultParser().Name())
	}
	checkLanguages(t, treeSitter{})
}

func TestCode_AC6_treeSitterReadsTSXAndJSX(t *testing.T) {
	src := []byte("import { Panel } from \"../components/Panel\";\nexport function Home() {\n  return <Panel title=\"x\">{render()}</Panel>;\n}\n")
	for _, path := range []string{"Home.tsx", "Home.jsx"} {
		lang, _ := LanguageOf(path)
		f, err := treeSitter{}.Parse(lang, path, src)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, c := range f.Calls {
			names[c.Name] = true
		}
		if !names["Panel"] || !names["render"] {
			t.Errorf("%s calls = %v, want Panel and render", path, f.Calls)
		}
		if len(f.Imports) != 1 || f.Imports[0] != "../components/Panel" {
			t.Errorf("%s imports = %v", path, f.Imports)
		}
	}
}

func TestCode_AC6_treeSitterAndLexicalAgreeOnSymbols(t *testing.T) {
	for _, c := range langCases {
		if c.lang == Go {
			continue
		}
		a, b := parseSample(t, treeSitter{}, c), parseSample(t, lexicalParser{}, c)
		if !equalStrings(qualified(a), qualified(b)) {
			t.Errorf("%s: tree-sitter %v, lexical %v", c.file, qualified(a), qualified(b))
		}
	}
}
