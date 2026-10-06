package ports_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const contractFile = "../../../docs/technical/contracts/PORTS.md"

type contractRow struct {
	ports   []string
	methods map[string][]string
	suites  []string
}

var methodName = regexp.MustCompile(`^[A-Za-z]+(?:/[A-Za-z]+)*`)

// parseContract reads the port table of PORTS.md. A methods cell with one
// slash-separated group per port assigns methods per port; otherwise the methods
// belong to the row as a whole and are compared as a union.
func parseContract(md string) []contractRow {
	var rows []contractRow
	for _, line := range strings.Split(md, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| port ") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "| "), " | ")
		if len(cells) < 5 {
			continue
		}
		row := contractRow{methods: map[string][]string{}}
		for _, p := range strings.Split(cells[0], " / ") {
			row.ports = append(row.ports, strings.TrimSpace(p))
		}
		groups := strings.Split(cells[1], " / ")
		for i, g := range groups {
			key := ""
			if len(groups) == len(row.ports) {
				key = row.ports[i]
			}
			for _, tok := range strings.Split(g, " · ") {
				m := methodName.FindString(strings.TrimSpace(tok))
				for _, n := range strings.Split(m, "/") {
					if n != "" {
						row.methods[key] = append(row.methods[key], n)
					}
				}
			}
		}
		for _, s := range strings.Split(cells[len(cells)-1], " · ") {
			row.suites = append(row.suites, strings.Trim(strings.TrimSpace(s), "`"))
		}
		rows = append(rows, row)
	}
	return rows
}

type iface struct {
	methods      []string
	typeDoc      bool
	undocumented []string
}

func parseInterfaces(dir string) (map[string]iface, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	out := map[string]iface{}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				gd, ok := d.(*ast.GenDecl)
				if !ok || gd.Tok != token.TYPE {
					continue
				}
				for _, sp := range gd.Specs {
					ts := sp.(*ast.TypeSpec)
					it, ok := ts.Type.(*ast.InterfaceType)
					if !ok || !ts.Name.IsExported() {
						continue
					}
					info := iface{typeDoc: gd.Doc != nil || ts.Doc != nil}
					for _, m := range it.Methods.List {
						for _, n := range m.Names {
							info.methods = append(info.methods, n.Name)
							if m.Doc == nil {
								info.undocumented = append(info.undocumented, n.Name)
							}
						}
					}
					out[ts.Name.Name] = info
				}
			}
		}
	}
	return out, nil
}

func funcNames(dir string) (map[string]bool, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil {
					out[fd.Name.Name] = true
				}
			}
		}
	}
	return out, nil
}

func sorted(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func sameSet(a, b []string) bool {
	return strings.Join(sorted(a), ",") == strings.Join(sorted(b), ",")
}

// checkContract returns one message per drift between the PORTS.md table and the
// Go package: a listed port without an interface, an exported interface the
// table does not list, a missing doc comment, a method set that differs, and a
// fake constructor or conformance suite that does not exist.
func checkContract(md string, ifaces map[string]iface, fakes, suites map[string]bool) []string {
	var problems []string
	listed := map[string]bool{}
	for _, row := range parseContract(md) {
		union := map[string]bool{}
		var unionNames []string
		for _, p := range row.ports {
			listed[p] = true
			info, ok := ifaces[p]
			if !ok {
				problems = append(problems, fmt.Sprintf("port %s is listed in PORTS.md but has no interface", p))
				continue
			}
			if !info.typeDoc {
				problems = append(problems, fmt.Sprintf("port %s has no godoc on the interface", p))
			}
			for _, m := range info.undocumented {
				problems = append(problems, fmt.Sprintf("port %s method %s has no godoc", p, m))
			}
			if want, perPort := row.methods[p]; perPort && !sameSet(want, info.methods) {
				problems = append(problems, fmt.Sprintf("port %s methods %v differ from PORTS.md %v", p, sorted(info.methods), sorted(want)))
			}
			for _, m := range info.methods {
				if !union[m] {
					union[m] = true
					unionNames = append(unionNames, m)
				}
			}
			if p != "Session" && !fakes["New"+p] {
				problems = append(problems, fmt.Sprintf("port %s has no fakes.New%s", p, p))
			}
		}
		if whole, ok := row.methods[""]; ok && !sameSet(whole, unionNames) {
			problems = append(problems, fmt.Sprintf("ports %v methods %v differ from PORTS.md %v", row.ports, sorted(unionNames), sorted(whole)))
		}
		for _, s := range row.suites {
			if !suites[s] {
				problems = append(problems, fmt.Sprintf("PORTS.md names suite %s which portstest does not define", s))
			}
		}
	}
	for name := range ifaces {
		if !listed[name] {
			problems = append(problems, fmt.Sprintf("interface %s is not listed in PORTS.md", name))
		}
	}
	sort.Strings(problems)
	return problems
}

func repoFiles(root string) ([]string, error) {
	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(path, ".go") {
			files = append(files, path)
		}
		return err
	})
	return files, err
}
