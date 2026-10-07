package brief_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/brief"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const openapiDoc = `openapi: 3.0.3
paths:
  /orders/{id}:
    get:
      operationId: getOrder
      summary: Fetch one order
      responses:
        "200": {description: ok}
        "404": {description: missing}
  /healthz:
    get:
      operationId: health
      summary: Liveness
`

func toolbox(t *testing.T, sb *fakes.Sandbox) *brief.Toolbox {
	t.Helper()
	idx := fakes.NewCodeIndex().
		Define(common.CodeSymbol{Name: "Consume", Kind: "func", File: "consumer.go", Line: 24}).
		Define(common.CodeSymbol{Name: "main", Kind: "func", File: "main.go", Line: 9}).
		Refer("main", "Consume")
	mem := fakes.NewMemory()
	e, err := mem.Propose(context.Background(), common.MemoryEntry{ProjectID: projectID, Section: common.MemorySectionTestCommands, Body: "`make test` (go test ./...)"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mem.Confirm(context.Background(), e.ID, "tester"); err != nil {
		t.Fatal(err)
	}
	return &brief.Toolbox{Session: session(t, sb), Index: idx, Memory: mem, ProjectID: projectID, OpenAPI: []string{"openapi.yaml", "https://example.test/live.json"}}
}

func run(t *testing.T, tb *brief.Toolbox, name string, args any) brief.ToolResult {
	t.Helper()
	raw, _ := json.Marshal(args)
	r, err := tb.Call(context.Background(), brief.ToolCall{Name: name, Args: raw})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return r
}

func TestToolbox_searchRunsRipgrepWithoutAShell(t *testing.T) {
	sb := fakes.NewSandbox().OnExec("rg --color=never --line-number", common.ExecOutput{Stdout: "consumer.go:24:func Consume(\n"})
	tb := toolbox(t, sb)
	r := run(t, tb, brief.ToolSearch, map[string]string{"pattern": "Consume; rm -rf /", "path": "pkg", "glob": "*.go"})
	if !strings.Contains(r.Output, "consumer.go:24") {
		t.Fatalf("output = %q", r.Output)
	}
	var argv []string
	for _, c := range sb.CallsTo("Exec") {
		argv = append(argv, c.Args...)
	}
	if got := strings.Join(argv, " "); !strings.Contains(got, "-e Consume; rm -rf / -- pkg") {
		t.Errorf("exec = %q: the pattern must be one argument after -e and the path after --", got)
	}
	if none := run(t, toolbox(t, fakes.NewSandbox()), brief.ToolSearch, map[string]string{"pattern": "zzz"}); none.Output != "no matches" {
		t.Errorf("empty search = %+v", none)
	}
	if bad := run(t, toolbox(t, fakes.NewSandbox().OnExec("rg", common.ExecOutput{ExitCode: 2, Stderr: "regex parse error\nmore"})), brief.ToolSearch, map[string]string{"pattern": "("}); !strings.Contains(bad.Err, "regex parse error") {
		t.Errorf("rg failure = %+v", bad)
	}
}

func TestToolbox_openFileNumbersLinesAndStaysInsideTheWorkspace(t *testing.T) {
	var lines []string
	for i := 1; i <= 300; i++ {
		lines = append(lines, "line")
	}
	tb := toolbox(t, fakes.NewSandbox().WithBaseFiles(map[string]string{"a/b.go": strings.Join(lines, "\n")}))
	r := run(t, tb, brief.ToolOpenFile, map[string]any{"path": "./a/b.go"})
	if !strings.HasPrefix(r.Output, "1\tline\n") || !strings.Contains(r.Output, "…100 more lines") {
		t.Errorf("default window = %q…", r.Output[:40])
	}
	if r := run(t, tb, brief.ToolOpenFile, map[string]any{"path": "a/b.go", "from": 299, "to": 300}); strings.Count(r.Output, "\n") != 2 {
		t.Errorf("window = %q", r.Output)
	}
	for _, p := range []string{"../etc/passwd", "/etc/passwd", "", "."} {
		if r := run(t, tb, brief.ToolOpenFile, map[string]any{"path": p}); r.Err == "" {
			t.Errorf("open_file %q succeeded: %+v", p, r)
		}
	}
	if r := run(t, tb, brief.ToolOpenFile, map[string]any{"path": "missing.go"}); !strings.Contains(r.Err, "not found") {
		t.Errorf("missing file = %+v", r)
	}
}

func TestToolbox_outputIsCappedAndRedacted(t *testing.T) {
	tb := toolbox(t, fakes.NewSandbox().WithBaseFiles(map[string]string{"big.txt": strings.Repeat("x", 5000)}))
	tb.MaxOutput = 100
	r := run(t, tb, brief.ToolOpenFile, map[string]any{"path": "big.txt"})
	if len(r.Output) > 100+len("\n…[truncated]") || !strings.HasSuffix(r.Output, "[truncated]") {
		t.Errorf("output of %d bytes: %q", len(r.Output), r.Output[len(r.Output)-20:])
	}
}

func TestToolbox_symbolsReferencesAndAMissingIndex(t *testing.T) {
	tb := toolbox(t, fakes.NewSandbox())
	if r := run(t, tb, brief.ToolListSymbols, map[string]string{"file": "consumer.go"}); !strings.Contains(r.Output, "Consume\tfunc\tconsumer.go:24") {
		t.Errorf("symbols = %+v", r)
	}
	if r := run(t, tb, brief.ToolFindReferences, map[string]string{"symbol": "Consume"}); !strings.Contains(r.Output, "main.go:9") {
		t.Errorf("references = %+v", r)
	}
	if r := run(t, tb, brief.ToolListSymbols, map[string]string{"file": "none.go"}); r.Output != "no symbols" {
		t.Errorf("no symbols = %+v", r)
	}
	tb.Index = nil
	for _, c := range []struct {
		tool string
		args any
	}{{brief.ToolListSymbols, map[string]string{"file": "a.go"}}, {brief.ToolFindReferences, map[string]string{"symbol": "A"}}} {
		if r := run(t, tb, c.tool, c.args); !strings.Contains(r.Err, "code index is not available") {
			t.Errorf("%s without an index = %+v", c.tool, r)
		}
	}
}

func TestToolbox_openAPIListsAndReadsOperations(t *testing.T) {
	tb := toolbox(t, fakes.NewSandbox().WithBaseFiles(map[string]string{"openapi.yaml": openapiDoc}))
	list := run(t, tb, brief.ToolReadOpenAPI, map[string]string{})
	if !strings.Contains(list.Output, "GET /orders/{id}\tgetOrder\tFetch one order") || !strings.Contains(list.Output, "GET /healthz") {
		t.Fatalf("list = %q", list.Output)
	}
	for _, op := range []string{"getOrder", "get /orders/{id}"} {
		one := run(t, tb, brief.ToolReadOpenAPI, map[string]string{"operation": op})
		if !strings.Contains(one.Output, `"404"`) || !strings.Contains(one.Output, "Fetch one order") {
			t.Errorf("operation %q = %+v", op, one)
		}
	}
	if r := run(t, tb, brief.ToolReadOpenAPI, map[string]string{"operation": "nope"}); !strings.Contains(r.Err, "no operation") {
		t.Errorf("unknown operation = %+v", r)
	}
	if r := run(t, toolbox(t, fakes.NewSandbox()), brief.ToolReadOpenAPI, map[string]string{}); !strings.Contains(r.Err, "no OpenAPI file could be read") {
		t.Errorf("missing file = %+v", r)
	}
	bare := toolbox(t, fakes.NewSandbox())
	bare.OpenAPI = nil
	if r := run(t, bare, brief.ToolReadOpenAPI, map[string]string{}); !strings.Contains(r.Err, "lists no OpenAPI file") {
		t.Errorf("no config = %+v", r)
	}
}

func TestToolbox_schemaDocsAndMemory(t *testing.T) {
	sb := fakes.NewSandbox().
		OnExec("rg --color=never --line-number --no-heading --max-count 3 -A 25", common.ExecOutput{Stdout: "store.go:10:const createTable = `CREATE TABLE IF NOT EXISTS orders (\n"}).
		OnExec("rg --color=never --files", common.ExecOutput{Stdout: "README.md\ndocs/a.md\n"}).
		WithBaseFiles(map[string]string{"README.md": "# go-service", "main.go": "package main"})
	tb := toolbox(t, sb)

	if r := run(t, tb, brief.ToolReadSchema, map[string]string{"name": "orders"}); !strings.Contains(r.Output, "CREATE TABLE IF NOT EXISTS orders") {
		t.Errorf("schema = %+v", r)
	}
	var sawQuoted bool
	for _, c := range sb.CallsTo("Exec") {
		sawQuoted = sawQuoted || strings.Contains(strings.Join(c.Args, " "), `orders\b`)
	}
	if !sawQuoted {
		t.Error("the schema search must anchor the entity name")
	}
	if r := run(t, tb, brief.ToolReadDocs, map[string]string{}); !strings.Contains(r.Output, "README.md") {
		t.Errorf("docs list = %+v", r)
	}
	if r := run(t, tb, brief.ToolReadDocs, map[string]string{"path": "README.md"}); r.Output != "# go-service" {
		t.Errorf("docs read = %+v", r)
	}
	if r := run(t, tb, brief.ToolReadDocs, map[string]string{"path": "main.go"}); !strings.Contains(r.Err, "not a documentation file") {
		t.Errorf("code through read_docs = %+v", r)
	}

	r := run(t, tb, brief.ToolReadMemory, map[string]any{"sections": []string{"test_commands"}})
	if !strings.Contains(r.Output, "[test_commands] `make test`") {
		t.Errorf("memory = %+v", r)
	}
	if got := tb.MemoryBodies(); len(got) != 1 || !strings.Contains(got[0], "make test") {
		t.Errorf("MemoryBodies = %v", got)
	}
	tb.Memory = nil
	if r := run(t, tb, brief.ToolReadMemory, map[string]any{}); !strings.Contains(r.Err, "MEMORY is not available") {
		t.Errorf("no memory = %+v", r)
	}
}

func TestToolbox_unknownToolAndBadArguments(t *testing.T) {
	tb := toolbox(t, fakes.NewSandbox())
	if r := run(t, tb, "rm_rf", nil); !strings.Contains(r.Err, `unknown tool "rm_rf"`) {
		t.Errorf("unknown tool = %+v", r)
	}
	if r, err := tb.Call(context.Background(), brief.ToolCall{Name: brief.ToolSearch, Args: json.RawMessage(`[1]`)}); err != nil || !strings.Contains(r.Err, "arguments are not valid") {
		t.Errorf("bad args = %+v, %v", r, err)
	}
	if r := run(t, tb, brief.ToolSearch, map[string]string{"pattern": " "}); !strings.Contains(r.Err, "pattern is required") {
		t.Errorf("empty pattern = %+v", r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := tb.Call(ctx, brief.ToolCall{Name: brief.ToolSearch}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled call = %v", err)
	}
}

func TestToolbox_specsAdvertiseOnlyReadTools(t *testing.T) {
	for _, s := range brief.Specs() {
		if s.Name == brief.ToolWriteFile || s.Name == brief.ToolEditFile {
			t.Errorf("tool %s is advertised", s.Name)
		}
		if !json.Valid([]byte(s.Args)) || s.Description == "" {
			t.Errorf("spec %s is malformed: %+v", s.Name, s)
		}
	}
}

func TestToolbox_aWriteIsDeniedByTheSandboxAndAcceptedWritesAreAnError(t *testing.T) {
	tb := toolbox(t, fakes.NewSandbox())
	r := run(t, tb, brief.ToolWriteFile, map[string]string{"path": "tests/new_test.go", "content": "package x"})
	if r.Denied == nil || r.Denied.Path != "tests/new_test.go" || r.Denied.Tool != brief.ToolWriteFile {
		t.Fatalf("denial = %+v", r.Denied)
	}
	if r.Err == "" || r.Output != "" {
		t.Errorf("the model must be told, got %+v", r)
	}

	open, err := fakes.NewSandbox().Start(context.Background(), common.SandboxSpec{Image: "x"})
	if err != nil {
		t.Fatal(err)
	}
	loose := &brief.Toolbox{Session: open}
	raw, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "x"})
	if _, err := loose.Call(context.Background(), brief.ToolCall{Name: brief.ToolEditFile, Args: raw}); !errors.Is(err, brief.ErrWriteAccepted) {
		t.Errorf("accepted write = %v, want ErrWriteAccepted", err)
	}
}
