package code

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
)

// goParser reads Go with the standard library.
type goParser struct{}

func (goParser) Name() string    { return "go-ast" }
func (goParser) Version() string { return "go-ast-1" }

func (goParser) Parse(lang Language, path string, src []byte) (FileIndex, error) {
	if lang != Go {
		return FileIndex{}, fmt.Errorf("code: go parser cannot read %s", lang)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if f == nil || (err != nil && len(f.Decls) == 0) {
		return FileIndex{}, fmt.Errorf("code: parse %s: %w", path, err)
	}
	out := FileIndex{Path: path, Lang: Go}
	line := func(p token.Pos) int { return fset.Position(p).Line }
	for _, imp := range f.Imports {
		if p, uerr := strconv.Unquote(imp.Path.Value); uerr == nil {
			out.Imports = append(out.Imports, p)
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			s := Symbol{Name: d.Name.Name, Kind: "function", File: path, Line: line(d.Pos()), EndLine: line(d.End())}
			if d.Recv != nil && len(d.Recv.List) > 0 {
				s.Kind, s.Container = "method", receiverName(d.Recv.List[0].Type)
			}
			out.Symbols = append(out.Symbols, s)
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, sp := range d.Specs {
				ts := sp.(*ast.TypeSpec)
				kind := "type"
				switch ts.Type.(type) {
				case *ast.StructType:
					kind = "struct"
				case *ast.InterfaceType:
					kind = "interface"
				}
				out.Symbols = append(out.Symbols, Symbol{Name: ts.Name.Name, Kind: kind, File: path, Line: line(ts.Pos()), EndLine: line(ts.End())})
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fn := c.Fun.(type) {
		case *ast.Ident:
			out.Calls = append(out.Calls, Call{Name: fn.Name, Line: line(fn.Pos())})
		case *ast.SelectorExpr:
			out.Calls = append(out.Calls, Call{Name: fn.Sel.Name, Line: line(fn.Sel.Pos())})
		}
		// A function passed as an argument (a handler registered on a mux) is a reference.
		for _, a := range c.Args {
			switch arg := a.(type) {
			case *ast.Ident:
				out.Calls = append(out.Calls, Call{Name: arg.Name, Line: line(arg.Pos())})
			case *ast.SelectorExpr:
				out.Calls = append(out.Calls, Call{Name: arg.Sel.Name, Line: line(arg.Sel.Pos())})
			}
		}
		return true
	})
	out.Imports = dedupe(out.Imports)
	return out, nil
}

func receiverName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return receiverName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return receiverName(t.X)
	case *ast.IndexListExpr:
		return receiverName(t.X)
	}
	return ""
}
