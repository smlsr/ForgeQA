package code

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

type scriptedRunner struct {
	argv []string
	out  string
	exit int
	err  error
}

func (s *scriptedRunner) Run(_ context.Context, _ string, argv []string) ([]byte, int, error) {
	s.argv = argv
	return []byte(s.out), s.exit, s.err
}

func TestCode_AC6_ripgrepOutputIsParsed(t *testing.T) {
	r := &scriptedRunner{out: "./svc/a.go:12:func Total() {\n./svc/b.go:3:a:b:c\n\n"}
	got, err := (Ripgrep{Runner: r}).Search(context.Background(), "/repo", `func Total`, []string{"*.go"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []Match{{"svc/a.go", 12, "func Total() {"}, {"svc/b.go", 3, "a:b:c"}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("matches = %+v", got)
	}
	joined := strings.Join(r.argv, " ")
	for _, frag := range []string{"rg ", "--line-number", "-e func Total", "--glob *.go", "-- ."} {
		if !strings.Contains(joined, frag) {
			t.Errorf("argv %q lacks %q", joined, frag)
		}
	}
}

func TestCode_ripgrepExitCodes(t *testing.T) {
	ctx := context.Background()
	if got, err := (Ripgrep{Runner: &scriptedRunner{exit: 1}}).Search(ctx, ".", "x", nil, 0); err != nil || len(got) != 0 {
		t.Errorf("no match: %v, %v", got, err)
	}
	if _, err := (Ripgrep{Runner: &scriptedRunner{exit: 2}}).Search(ctx, ".", "(", nil, 0); err == nil {
		t.Error("exit 2 is an error")
	}
	if _, err := (Ripgrep{Runner: &scriptedRunner{err: errors.New("no binary")}}).Search(ctx, ".", "x", nil, 0); err == nil {
		t.Error("a runner error is an error")
	}
	if (Ripgrep{Runner: &scriptedRunner{err: errors.New("no binary")}}).Available(ctx) {
		t.Error("a missing binary is not available")
	}
	capped := &scriptedRunner{out: "a:1:x\nb:2:y\nc:3:z\n"}
	if got, _ := (Ripgrep{Runner: capped}).Search(ctx, ".", "x", nil, 2); len(got) != 2 {
		t.Errorf("limit 2 returned %d", len(got))
	}
}

func TestCode_AC6_ripgrepBinaryAndFallbackAgree(t *testing.T) {
	bin, err := exec.LookPath("rg")
	if err != nil {
		t.Skip("rg is not installed; the worker image has it")
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "svc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "svc", "a.go"), []byte("package svc\n\nfunc Total() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rg := Ripgrep{Bin: bin}
	if !rg.Available(context.Background()) {
		t.Fatal("rg is on PATH but not available")
	}
	viaRg, err := rg.Search(context.Background(), dir, `func Total`, []string{"*.go"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	viaFS, err := SearchFS(os.DirFS(dir), `func Total`, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(viaRg) != 1 || len(viaFS) != 1 || viaRg[0] != viaFS[0] {
		t.Errorf("rg %+v, fs %+v", viaRg, viaFS)
	}
}

func TestCode_searchFSLimitsAndRejectsBadPatterns(t *testing.T) {
	fsys := mapFS(map[string]string{"a.txt": "hit\nhit\nhit\n", "node_modules/b.txt": "hit\n", "bin.dat": "hit\x00"})
	got, err := SearchFS(fsys, "hit", 2)
	if err != nil || len(got) != 2 {
		t.Errorf("limited = %v, %v", got, err)
	}
	all, _ := SearchFS(fsys, "hit", 0)
	if len(all) != 3 {
		t.Errorf("ignored dirs and binary files must be skipped: %v", all)
	}
	if _, err := SearchFS(fsys, "(", 0); err == nil {
		t.Error("an invalid pattern is an error")
	}
}

func TestCode_AC6_remoteReferencesMergeWithLocalCallers(t *testing.T) {
	ix := build(t, map[string]string{"svc/chain.go": chainGo})
	var gotTool string
	var gotArgs map[string]any
	remote := MCPReferences{Service: "serena", Tool: "find_referencing_symbols", Caller: ToolCallerFunc(
		func(_ context.Context, tool string, args map[string]any) (json.RawMessage, error) {
			gotTool, gotArgs = tool, args
			return json.RawMessage(`[{"name":"Generated.run","kind":"method","file":"gen/run.go","line":9},{"name":"C","kind":"function","file":"svc/chain.go","line":5}]`), nil
		})}
	e := NewEngine(ix, remote)
	refs, err := e.References(context.Background(), "D")
	if err != nil {
		t.Fatal(err)
	}
	if gotTool != "find_referencing_symbols" || gotArgs["symbol"] != "D" {
		t.Errorf("remote call = %s %v", gotTool, gotArgs)
	}
	var got []string
	for _, r := range refs {
		got = append(got, r.Name)
	}
	if !equalStrings(sortedCopy(got), []string{"C", "Generated.run"}) {
		t.Errorf("refs = %v: the local caller C and the remote one, once each", got)
	}
}

func TestCode_remoteFailureKeepsLocalReferences(t *testing.T) {
	ix := build(t, map[string]string{"svc/chain.go": chainGo})
	bad := MCPReferences{Service: "codegraph", Tool: "callers", Caller: ToolCallerFunc(func(context.Context, string, map[string]any) (json.RawMessage, error) {
		return json.RawMessage(`{"not":"an array"}`), nil
	})}
	refs, err := NewEngine(ix, bad).References(context.Background(), "D")
	if err == nil || len(refs) != 1 {
		t.Errorf("refs = %v, err = %v", refs, err)
	}
	down := MCPReferences{Service: "codegraph", Tool: "callers", Caller: ToolCallerFunc(func(context.Context, string, map[string]any) (json.RawMessage, error) {
		return nil, errors.New("down")
	})}
	if _, err := NewEngine(ix, down).References(context.Background(), "D"); err == nil {
		t.Error("a failing remote reports its error")
	}
}

func TestCode_AC6_engineImplementsTheCodeIndexPort(t *testing.T) {
	var _ ports.CodeIndex = (*Engine)(nil)
	ix := build(t, map[string]string{"svc/chain.go": chainGo})
	e := NewEngine(ix, nil)
	ctx := context.Background()

	syms, err := e.Symbols(ctx, "abc")
	if err != nil || len(syms) != 5 {
		t.Errorf("symbols = %v, %v", syms, err)
	}
	set, err := e.Impact(ctx, []string{"D"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !equalStrings(set.Symbols, []string{"B", "C", "D"}) || !equalStrings(set.Files, []string{"svc/chain.go"}) {
		t.Errorf("impact = %+v", set)
	}
	if _, err := e.Impact(ctx, []string{"D"}, -1); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("negative depth = %v, want ErrInvalid", err)
	}
	fileSet, _ := e.Impact(ctx, []string{"svc/chain.go"}, 0)
	if len(fileSet.Symbols) != 5 {
		t.Errorf("a file seed seeds its symbols: %+v", fileSet)
	}
}

func TestCode_engineConformsToTheCodeIndexPort(t *testing.T) {
	portstest.CodeIndexSuite(t, func() ports.CodeIndex {
		return NewEngine(build(t, map[string]string{"svc/chain.go": chainGo}), nil)
	})
}
