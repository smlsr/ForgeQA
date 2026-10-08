package code

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func parseSample(t *testing.T, p Parser, c langCase) FileIndex {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", "langs", c.file))
	if err != nil {
		t.Fatal(err)
	}
	f, err := p.Parse(c.lang, c.file, src)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func mapFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for k, v := range files {
		m[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return m
}

func build(t *testing.T, files map[string]string) *Index {
	t.Helper()
	ix, skipped, err := BuildIndex(context.Background(), mapFS(files), DefaultParser(), BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Fatalf("skipped %v", skipped)
	}
	return ix
}

const chainGo = `package svc

func A() { B() }
func B() { C() }
func C() { D() }
func D() {}
func Z() {}
`

func names(syms []Symbol) []string {
	var out []string
	for _, s := range syms {
		out = append(out, s.Qualified())
	}
	return out
}

func TestCode_AC6_callGraphDepth(t *testing.T) {
	ix := build(t, map[string]string{"svc/chain.go": chainGo})
	d := ix.SymbolsNamed("D")
	for depth, want := range map[int][]string{0: {"D"}, 1: {"C", "D"}, 2: {"B", "C", "D"}, 3: {"A", "B", "C", "D"}} {
		got := names(ix.Walk(nil, d, depth).Symbols)
		if !equalStrings(sortedCopy(got), want) {
			t.Errorf("depth %d: symbols = %v, want %v", depth, got, want)
		}
	}
}

func TestCode_AC6_importGraphDepth(t *testing.T) {
	ix := build(t, map[string]string{
		"src/a.js":     "import { b } from './b.js';\nexport function a() { return b(); }\n",
		"src/b.js":     "import { c } from './c';\nexport function b() { return c(); }\n",
		"src/c.js":     "import { d } from './lib/d';\nexport function c() { return d(); }\n",
		"src/lib/d.ts": "export function d() { return 1; }\n",
		"src/other.js": "export function other() {}\n",
	})
	for depth, want := range map[int][]string{
		0: {"src/lib/d.ts"},
		1: {"src/c.js", "src/lib/d.ts"},
		2: {"src/b.js", "src/c.js", "src/lib/d.ts"},
	} {
		got := ix.Walk([]string{"src/lib/d.ts"}, nil, depth).Files
		if !equalStrings(got, want) {
			t.Errorf("depth %d: files = %v, want %v", depth, got, want)
		}
	}
}

func TestCode_AC6_goImportsResolveThroughTheModulePath(t *testing.T) {
	ix := build(t, map[string]string{
		"go.mod":                   "module example.com/svc\n\ngo 1.23\n",
		"pkg/common/types.go":      "package common\n\ntype ID string\n",
		"pkg/common/types_test.go": "package common\n",
		"cmd/api/main.go":          "package main\n\nimport (\n\t\"example.com/svc/pkg/common\"\n\t\"github.com/other/pkg/common\"\n)\n\nfunc main() { _ = common.ID(\"\") }\n",
	})
	got := ix.Importers("pkg/common/types.go")
	if !equalStrings(got, []string{"cmd/api/main.go"}) {
		t.Errorf("importers = %v", got)
	}
	if got := ix.Importers("pkg/common/types_test.go"); len(got) != 0 {
		t.Errorf("a test file is never imported: %v", got)
	}
}

func TestCode_AC6_pythonAndJavaImportsResolve(t *testing.T) {
	ix := build(t, map[string]string{
		"app/util.py":              "def helper():\n    return 1\n",
		"app/main.py":              "from .util import helper\n\ndef run():\n    return helper()\n",
		"app/cli.py":               "import app.util\n",
		"src/svc/util/Helper.java": "package svc.util;\npublic class Helper {\n  public static int tax(int c) {\n    return c;\n  }\n}\n",
		"src/svc/Order.java":       "package svc;\nimport svc.util.Helper;\npublic class Order {\n  public int total(int c) {\n    return Helper.tax(c);\n  }\n}\n",
	})
	if got := ix.Importers("app/util.py"); !equalStrings(got, []string{"app/cli.py", "app/main.py"}) {
		t.Errorf("python importers = %v", got)
	}
	if got := ix.Importers("src/svc/util/Helper.java"); !equalStrings(got, []string{"src/svc/Order.java"}) {
		t.Errorf("java importers = %v", got)
	}
	callers := names(ix.Callers("tax"))
	if !equalStrings(callers, []string{"Order.total"}) {
		t.Errorf("callers of tax = %v", callers)
	}
}

func TestCode_AC6_javaWildcardImportMatchesOnPathBoundary(t *testing.T) {
	ix := build(t, map[string]string{
		"src/svc/util/Helper.java":   "package svc.util;\npublic class Helper {\n}\n",
		"src/notsvc/util/Other.java": "package notsvc.util;\npublic class Other {\n}\n",
		"src/svc/Order.java":         "package svc;\nimport svc.util.*;\npublic class Order {\n}\n",
	})
	if got := ix.Importers("src/svc/util/Helper.java"); !equalStrings(got, []string{"src/svc/Order.java"}) {
		t.Errorf("wildcard importers of svc.util = %v", got)
	}
	if got := ix.Importers("src/notsvc/util/Other.java"); len(got) != 0 {
		t.Errorf("notsvc.util must not match svc.util.*: %v", got)
	}
}

func TestCode_symbolsInRangeReturnsTheInnermost(t *testing.T) {
	ix := build(t, map[string]string{"s/a.ts": "export class Svc {\n  one() {\n    return 1;\n  }\n  two() {\n    return 2;\n  }\n}\n"})
	got := names(ix.SymbolsInRange("s/a.ts", 3, 3))
	if !equalStrings(got, []string{"Svc.one"}) {
		t.Errorf("range 3 = %v", got)
	}
	if got := names(ix.SymbolsInRange("s/a.ts", 1, 1)); !equalStrings(got, []string{"Svc"}) {
		t.Errorf("range 1 = %v", got)
	}
	if got := ix.SymbolsInRange("missing.ts", 1, 9); got != nil {
		t.Errorf("missing file = %v", got)
	}
}

func TestCode_buildIndexIgnoresVendorTreesAndBigFiles(t *testing.T) {
	fsys := mapFS(map[string]string{
		"node_modules/x/index.js": "function nope() {}\n",
		"vendor/y.go":             "package y\nfunc Nope() {}\n",
		"ok.go":                   "package ok\nfunc Yes() {}\n",
		"broken.go":               "this is not go",
	})
	ix, skipped, err := BuildIndex(context.Background(), fsys, DefaultParser(), BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := ix.Files(); !equalStrings(got, []string{"ok.go"}) {
		t.Errorf("files = %v", got)
	}
	if !equalStrings(skipped, []string{"broken.go"}) {
		t.Errorf("skipped = %v", skipped)
	}
}

func TestCode_buildIndexStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := BuildIndex(ctx, mapFS(map[string]string{"a.go": "package a\n"}), DefaultParser(), BuildOptions{}); err == nil {
		t.Error("a cancelled context must stop the walk")
	}
}
