//go:build integration && cgo

package code

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/golang"
	"github.com/smacker/go-tree-sitter/java"
	"github.com/smacker/go-tree-sitter/javascript"
	"github.com/smacker/go-tree-sitter/python"
	"github.com/smacker/go-tree-sitter/typescript/tsx"
	"github.com/smacker/go-tree-sitter/typescript/typescript"
)

// TreeSitterBuilt reports whether this build parses with tree-sitter.
const TreeSitterBuilt = true

// treeSitterVersion is the smacker/go-tree-sitter module version whose bundled
// grammars produce the index; it is part of the cache key.
const treeSitterVersion = "tree-sitter-smacker-20240827"

// DefaultParser returns the tree-sitter parser.
func DefaultParser() Parser { return treeSitter{} }

type treeSitter struct{}

func (treeSitter) Name() string    { return "tree-sitter" }
func (treeSitter) Version() string { return treeSitterVersion }

func grammar(lang Language, path string) *sitter.Language {
	switch lang {
	case Go:
		return golang.GetLanguage()
	case Python:
		return python.GetLanguage()
	case JavaScript:
		return javascript.GetLanguage()
	case TypeScript:
		if strings.HasSuffix(strings.ToLower(path), ".tsx") {
			return tsx.GetLanguage()
		}
		return typescript.GetLanguage()
	case Java:
		return java.GetLanguage()
	}
	return nil
}

func (treeSitter) Parse(lang Language, path string, src []byte) (FileIndex, error) {
	g := grammar(lang, path)
	if g == nil {
		return FileIndex{}, fmt.Errorf("code: tree-sitter has no grammar for %s", lang)
	}
	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(g)
	tree, err := p.ParseCtx(context.Background(), nil, src)
	if err != nil {
		return FileIndex{}, fmt.Errorf("code: parse %s: %w", path, err)
	}
	defer tree.Close()
	w := &tsWalker{lang: lang, path: path, src: src, out: FileIndex{Path: path, Lang: lang}}
	root := tree.RootNode()
	w.walk(root, "")
	if root.HasError() && len(w.out.Symbols) == 0 && len(w.out.Calls) == 0 && len(w.out.Imports) == 0 {
		return FileIndex{}, fmt.Errorf("code: parse %s: syntax error", path)
	}
	w.out.Imports = dedupe(w.out.Imports)
	return w.out, nil
}

type tsWalker struct {
	lang Language
	path string
	src  []byte
	out  FileIndex
}

func (w *tsWalker) text(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	return n.Content(w.src)
}

func row(n *sitter.Node) int    { return int(n.StartPoint().Row) + 1 }
func endRow(n *sitter.Node) int { return int(n.EndPoint().Row) + 1 }

func (w *tsWalker) symbol(name, kind, container string, n *sitter.Node) {
	if name == "" {
		return
	}
	w.out.Symbols = append(w.out.Symbols, Symbol{Name: name, Kind: kind, Container: container, File: w.path, Line: row(n), EndLine: endRow(n)})
}

func (w *tsWalker) call(name string, n *sitter.Node) {
	if name != "" {
		w.out.Calls = append(w.out.Calls, Call{Name: name, Line: row(n)})
	}
}

func unquote(s string) string { return strings.Trim(s, "\"'`") }

// leafName returns the last identifier of a callee expression such as a.b.c.
func (w *tsWalker) leafName(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	switch n.Type() {
	case "identifier", "field_identifier", "property_identifier", "type_identifier":
		return w.text(n)
	case "selector_expression":
		return w.leafName(n.ChildByFieldName("field"))
	case "member_expression":
		return w.leafName(n.ChildByFieldName("property"))
	case "attribute":
		return w.leafName(n.ChildByFieldName("attribute"))
	case "parenthesized_expression":
		if n.NamedChildCount() > 0 {
			return w.leafName(n.NamedChild(0))
		}
	}
	return ""
}

func (w *tsWalker) walk(n *sitter.Node, container string) {
	if n == nil || n.IsNull() {
		return
	}
	next := container
	switch w.lang {
	case Go:
		next = w.goNode(n, container)
	case Python:
		next = w.pyNode(n, container)
	case Java:
		next = w.javaNode(n, container)
	default:
		next = w.jsNode(n, container)
	}
	for i := 0; i < int(n.ChildCount()); i++ {
		w.walk(n.Child(i), next)
	}
}

func (w *tsWalker) goNode(n *sitter.Node, container string) string {
	switch n.Type() {
	case "function_declaration":
		w.symbol(w.text(n.ChildByFieldName("name")), "function", "", n)
	case "method_declaration":
		recv := ""
		if r := n.ChildByFieldName("receiver"); r != nil {
			recv = lastTypeName(w.text(r))
		}
		w.symbol(w.text(n.ChildByFieldName("name")), "method", recv, n)
	case "type_spec":
		kind := "type"
		if t := n.ChildByFieldName("type"); t != nil {
			switch t.Type() {
			case "struct_type":
				kind = "struct"
			case "interface_type":
				kind = "interface"
			}
		}
		w.symbol(w.text(n.ChildByFieldName("name")), kind, "", n)
	case "call_expression":
		w.call(w.leafName(n.ChildByFieldName("function")), n)
		if args := n.ChildByFieldName("arguments"); args != nil {
			for i := 0; i < int(args.NamedChildCount()); i++ {
				if a := args.NamedChild(i); a.Type() == "identifier" || a.Type() == "selector_expression" {
					w.call(w.leafName(a), a)
				}
			}
		}
	case "import_spec":
		if p := n.ChildByFieldName("path"); p != nil {
			w.out.Imports = append(w.out.Imports, unquote(w.text(p)))
		}
	}
	return container
}

// lastTypeName extracts T from a receiver such as "(s *T)" or "(T)".
func lastTypeName(recv string) string {
	recv = strings.Trim(recv, "() \t")
	fields := strings.Fields(recv)
	if len(fields) == 0 {
		return ""
	}
	t := strings.TrimLeft(fields[len(fields)-1], "*")
	if i := strings.IndexByte(t, '['); i >= 0 {
		t = t[:i]
	}
	return t
}

func (w *tsWalker) pyNode(n *sitter.Node, container string) string {
	switch n.Type() {
	case "function_definition":
		kind := "function"
		if container != "" {
			kind = "method"
		}
		w.symbol(w.text(n.ChildByFieldName("name")), kind, container, n)
	case "class_definition":
		name := w.text(n.ChildByFieldName("name"))
		w.symbol(name, "class", "", n)
		return name
	case "call":
		w.call(w.leafName(n.ChildByFieldName("function")), n)
	case "import_statement":
		for i := 0; i < int(n.NamedChildCount()); i++ {
			c := n.NamedChild(i)
			switch c.Type() {
			case "dotted_name":
				w.out.Imports = append(w.out.Imports, w.text(c))
			case "aliased_import":
				w.out.Imports = append(w.out.Imports, w.text(c.ChildByFieldName("name")))
			}
		}
	case "import_from_statement":
		if m := n.ChildByFieldName("module_name"); m != nil {
			w.out.Imports = append(w.out.Imports, w.text(m))
		}
	}
	return container
}

func (w *tsWalker) javaNode(n *sitter.Node, container string) string {
	switch n.Type() {
	case "class_declaration", "interface_declaration", "enum_declaration", "record_declaration":
		name := w.text(n.ChildByFieldName("name"))
		w.symbol(name, strings.TrimSuffix(n.Type(), "_declaration"), "", n)
		return name
	case "method_declaration":
		w.symbol(w.text(n.ChildByFieldName("name")), "method", container, n)
	case "constructor_declaration":
		w.symbol(w.text(n.ChildByFieldName("name")), "constructor", container, n)
	case "method_invocation":
		w.call(w.text(n.ChildByFieldName("name")), n)
	case "object_creation_expression":
		w.call(w.leafName(n.ChildByFieldName("type")), n)
	case "import_declaration":
		text := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(w.text(n), "import")), ";")
		text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "static"))
		w.out.Imports = append(w.out.Imports, strings.ReplaceAll(text, " ", ""))
	}
	return container
}

func (w *tsWalker) jsNode(n *sitter.Node, container string) string {
	switch n.Type() {
	case "function_declaration", "generator_function_declaration":
		w.symbol(w.text(n.ChildByFieldName("name")), "function", "", n)
	case "class_declaration", "abstract_class_declaration":
		name := w.text(n.ChildByFieldName("name"))
		w.symbol(name, "class", "", n)
		return name
	case "method_definition":
		w.symbol(w.text(n.ChildByFieldName("name")), "method", container, n)
	case "interface_declaration":
		w.symbol(w.text(n.ChildByFieldName("name")), "interface", "", n)
	case "type_alias_declaration":
		w.symbol(w.text(n.ChildByFieldName("name")), "type", "", n)
	case "enum_declaration":
		w.symbol(w.text(n.ChildByFieldName("name")), "enum", "", n)
	case "variable_declarator":
		if v := n.ChildByFieldName("value"); v != nil {
			switch v.Type() {
			case "arrow_function", "function", "function_expression", "generator_function":
				w.symbol(w.text(n.ChildByFieldName("name")), "function", "", n)
			}
		}
	case "call_expression":
		fn := n.ChildByFieldName("function")
		name := w.leafName(fn)
		w.call(name, n)
		if fn != nil && (fn.Type() == "import" || name == "require") {
			if args := n.ChildByFieldName("arguments"); args != nil && args.NamedChildCount() > 0 && args.NamedChild(0).Type() == "string" {
				w.out.Imports = append(w.out.Imports, unquote(w.text(args.NamedChild(0))))
			}
		}
	case "new_expression":
		w.call(w.leafName(n.ChildByFieldName("constructor")), n)
	case "jsx_opening_element", "jsx_self_closing_element":
		name := w.text(n.ChildByFieldName("name"))
		if i := strings.IndexByte(name, '.'); i >= 0 {
			name = name[:i]
		}
		if name != "" && unicode.IsUpper(rune(name[0])) {
			w.call(name, n)
		}
	case "import_statement", "export_statement":
		if s := n.ChildByFieldName("source"); s != nil {
			w.out.Imports = append(w.out.Imports, unquote(w.text(s)))
		}
	}
	return container
}
