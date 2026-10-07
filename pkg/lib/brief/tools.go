package brief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Tool names. The write tools are not advertised: a call to one reaches the
// sandbox so its policy denies, logs and audits the attempt.
const (
	ToolSearch         = "search"
	ToolOpenFile       = "open_file"
	ToolListFiles      = "list_files"
	ToolListSymbols    = "list_symbols"
	ToolFindReferences = "find_references"
	ToolReadOpenAPI    = "read_openapi"
	ToolReadSchema     = "read_schema"
	ToolReadDocs       = "read_docs"
	ToolReadMemory     = "read_memory"
	ToolWriteFile      = "write_file"
	ToolEditFile       = "edit_file"
)

// Output and window caps of the tools.
const (
	DefaultMaxOutput = 8 << 10
	defaultWindow    = 200
	maxSearchLines   = 80
	schemaContext    = 25
)

// ToolSpec describes one advertised tool.
type ToolSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Args is the JSON Schema of the arguments object.
	Args string `json:"args"`
}

// Specs are the tools the researcher may call.
func Specs() []ToolSpec {
	return []ToolSpec{
		{ToolSearch, "Search file contents with ripgrep. Returns file:line:text lines.",
			`{"type":"object","required":["pattern"],"properties":{"pattern":{"type":"string"},"path":{"type":"string"},"glob":{"type":"string"}}}`},
		{ToolOpenFile, "Read a file with line numbers. Default window is lines 1 to 200.",
			`{"type":"object","required":["path"],"properties":{"path":{"type":"string"},"from":{"type":"integer"},"to":{"type":"integer"}}}`},
		{ToolListFiles, "List the files under a directory.",
			`{"type":"object","properties":{"path":{"type":"string"},"glob":{"type":"string"}}}`},
		{ToolListSymbols, "List the symbols the code index holds for a file.",
			`{"type":"object","required":["file"],"properties":{"file":{"type":"string"}}}`},
		{ToolFindReferences, "List the symbols that refer to a symbol.",
			`{"type":"object","required":["symbol"],"properties":{"symbol":{"type":"string"}}}`},
		{ToolReadOpenAPI, "Without an argument list the operations of the project's OpenAPI files; with operation (METHOD /path or operationId) return that operation.",
			`{"type":"object","properties":{"operation":{"type":"string"}}}`},
		{ToolReadSchema, "Find the definition of a table, message, type or enum in SQL, proto, GraphQL, Prisma and Go files.",
			`{"type":"object","required":["name"],"properties":{"name":{"type":"string"}}}`},
		{ToolReadDocs, "Without a path list the documentation files; with a path read that .md, .rst, .adoc or .txt file.",
			`{"type":"object","properties":{"path":{"type":"string"}}}`},
		{ToolReadMemory, "Read the project MEMORY, optionally for some sections only.",
			`{"type":"object","properties":{"sections":{"type":"array","items":{"type":"string"}}}}`},
	}
}

// Denial is one write the sandbox refused.
type Denial struct {
	Tool string
	Path string
	// Reason is the sandbox's own message.
	Reason string
}

// ErrWriteAccepted means a read-only session accepted a write. The sandbox is
// broken; the worker stops the loop.
var ErrWriteAccepted = errors.New("brief: read-only sandbox accepted a write")

// Toolbox runs the tools against one session.
type Toolbox struct {
	Session   ports.Session
	Index     ports.CodeIndex
	Memory    ports.Memory
	ProjectID string
	// OpenAPI lists the project's OpenAPI files; URLs are skipped.
	OpenAPI []string
	// MaxOutput caps what a tool returns to the model; 0 means DefaultMaxOutput.
	MaxOutput int

	mu     sync.Mutex
	memory []string
}

// ToolResult is the outcome of one tool call.
type ToolResult struct {
	Output string
	// Err is shown to the model; it never ends the loop.
	Err string
	// Denied is set when the sandbox refused a write.
	Denied *Denial
}

// MemoryBodies returns every MEMORY body the researcher has read.
func (tb *Toolbox) MemoryBodies() []string {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	return append([]string(nil), tb.memory...)
}

func (tb *Toolbox) noteMemory(bodies ...string) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.memory = append(tb.memory, bodies...)
}

func (tb *Toolbox) maxOutput() int {
	if tb.MaxOutput > 0 {
		return tb.MaxOutput
	}
	return DefaultMaxOutput
}

// Call runs one tool. A failure of the tool is in Result.Err; the returned
// error is reserved for ErrWriteAccepted and a cancelled context.
func (tb *Toolbox) Call(ctx context.Context, c ToolCall) (ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return ToolResult{}, err
	}
	var (
		out string
		err error
	)
	switch c.Name {
	case ToolSearch:
		out, err = tb.search(ctx, c.Args)
	case ToolOpenFile:
		out, err = tb.openFile(ctx, c.Args)
	case ToolListFiles:
		out, err = tb.listFiles(ctx, c.Args)
	case ToolListSymbols:
		out, err = tb.listSymbols(ctx, c.Args)
	case ToolFindReferences:
		out, err = tb.findReferences(ctx, c.Args)
	case ToolReadOpenAPI:
		out, err = tb.readOpenAPI(ctx, c.Args)
	case ToolReadSchema:
		out, err = tb.readSchema(ctx, c.Args)
	case ToolReadDocs:
		out, err = tb.readDocs(ctx, c.Args)
	case ToolReadMemory:
		out, err = tb.readMemory(ctx, c.Args)
	case ToolWriteFile, ToolEditFile:
		return tb.write(ctx, c)
	default:
		err = fmt.Errorf("unknown tool %q", c.Name)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ToolResult{}, ctxErr
	}
	if err != nil {
		return ToolResult{Err: redact.String(err.Error())}, nil
	}
	return ToolResult{Output: tb.cap(out)}, nil
}

func (tb *Toolbox) cap(s string) string {
	s = redact.String(s)
	if n := tb.maxOutput(); len(s) > n {
		return s[:n] + "\n…[truncated]"
	}
	return s
}

func decode(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("arguments are not valid: %v", err)
	}
	return nil
}

// cleanRel returns p as a clean path relative to the workspace root; an
// absolute path or one that leaves the root is refused.
func cleanRel(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return ".", nil
	}
	c := path.Clean(p)
	if path.IsAbs(c) || c == ".." || strings.HasPrefix(c, "../") {
		return "", fmt.Errorf("path %q is outside the workspace", p)
	}
	return c, nil
}

func (tb *Toolbox) rg(ctx context.Context, args ...string) (common.ExecOutput, error) {
	out, err := tb.Session.Exec(ctx, append([]string{"rg", "--color=never"}, args...), common.ExecOptions{TimeoutSec: 60})
	if err != nil {
		return out, err
	}
	if out.ExitCode > 1 {
		return out, fmt.Errorf("rg failed with exit code %d: %s", out.ExitCode, firstLine(out.Stderr))
	}
	return out, nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

func limitLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[:n], "\n") + fmt.Sprintf("\n…%d more lines", len(lines)-n)
}

func (tb *Toolbox) search(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct{ Pattern, Path, Glob string }
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	if strings.TrimSpace(a.Pattern) == "" {
		return "", errors.New("pattern is required")
	}
	p, err := cleanRel(a.Path)
	if err != nil {
		return "", err
	}
	args := []string{"--line-number", "--no-heading", "--max-count", "5", "--max-columns", "200"}
	if a.Glob != "" {
		args = append(args, "--glob", a.Glob)
	}
	args = append(args, "-e", a.Pattern, "--", p)
	out, err := tb.rg(ctx, args...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out.Stdout) == "" {
		return "no matches", nil
	}
	return limitLines(out.Stdout, maxSearchLines), nil
}

func (tb *Toolbox) openFile(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Path     string
		From, To int
	}
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	p, err := cleanRel(a.Path)
	if err != nil || p == "." {
		return "", fmt.Errorf("path %q is not a file in the workspace", a.Path)
	}
	data, err := tb.Session.ReadFile(ctx, p)
	if err != nil {
		return "", err
	}
	return numbered(string(data), a.From, a.To), nil
}

func numbered(text string, from, to int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if from < 1 {
		from = 1
	}
	if to < from {
		to = from + defaultWindow - 1
	}
	if to > len(lines) {
		to = len(lines)
	}
	var b strings.Builder
	for i := from; i <= to && i <= len(lines); i++ {
		fmt.Fprintf(&b, "%d\t%s\n", i, lines[i-1])
	}
	if to < len(lines) {
		fmt.Fprintf(&b, "…%d more lines\n", len(lines)-to)
	}
	return b.String()
}

func (tb *Toolbox) listFiles(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct{ Path, Glob string }
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	p, err := cleanRel(a.Path)
	if err != nil {
		return "", err
	}
	args := []string{"--files", "--sort", "path"}
	if a.Glob != "" {
		args = append(args, "--glob", a.Glob)
	}
	out, err := tb.rg(ctx, append(args, "--", p)...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out.Stdout) == "" {
		return "no files", nil
	}
	return limitLines(out.Stdout, maxSearchLines*2), nil
}

func (tb *Toolbox) listSymbols(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct{ File string }
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	if tb.Index == nil {
		return "", errors.New("the code index is not available; use search and open_file")
	}
	f, err := cleanRel(a.File)
	if err != nil || f == "." {
		return "", fmt.Errorf("file %q is not in the workspace", a.File)
	}
	syms, err := tb.Index.Symbols(ctx, f)
	if err != nil {
		return "", err
	}
	return symbolLines(syms, "no symbols"), nil
}

func (tb *Toolbox) findReferences(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct{ Symbol string }
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	if tb.Index == nil {
		return "", errors.New("the code index is not available; use search")
	}
	if strings.TrimSpace(a.Symbol) == "" {
		return "", errors.New("symbol is required")
	}
	syms, err := tb.Index.References(ctx, a.Symbol)
	if err != nil {
		return "", err
	}
	return symbolLines(syms, "no references"), nil
}

func symbolLines(syms []common.CodeSymbol, empty string) string {
	if len(syms) == 0 {
		return empty
	}
	var b strings.Builder
	for _, s := range syms {
		fmt.Fprintf(&b, "%s\t%s\t%s:%d\n", s.Name, s.Kind, s.File, s.Line)
	}
	return b.String()
}

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

type operation struct {
	Method, Path, ID, Summary string
	Body                      any
}

func (tb *Toolbox) readOpenAPI(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct{ Operation string }
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	var ops []operation
	var missing []string
	for _, f := range tb.OpenAPI {
		if strings.Contains(f, "://") {
			continue
		}
		rel, err := cleanRel(f)
		if err != nil {
			missing = append(missing, f)
			continue
		}
		data, err := tb.Session.ReadFile(ctx, rel)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				missing = append(missing, f)
				continue
			}
			return "", err
		}
		found, err := parseOperations(data)
		if err != nil {
			return "", fmt.Errorf("%s: %v", f, err)
		}
		ops = append(ops, found...)
	}
	if len(ops) == 0 {
		if len(missing) > 0 {
			return "", fmt.Errorf("no OpenAPI file could be read: %s", strings.Join(missing, ", "))
		}
		return "", errors.New("the project lists no OpenAPI file")
	}
	sort.SliceStable(ops, func(i, j int) bool {
		if ops[i].Path != ops[j].Path {
			return ops[i].Path < ops[j].Path
		}
		return ops[i].Method < ops[j].Method
	})
	want := strings.TrimSpace(a.Operation)
	if want == "" {
		var b strings.Builder
		for _, o := range ops {
			fmt.Fprintf(&b, "%s %s\t%s\t%s\n", strings.ToUpper(o.Method), o.Path, o.ID, o.Summary)
		}
		return b.String(), nil
	}
	for _, o := range ops {
		if want == o.ID || strings.EqualFold(want, o.Method+" "+o.Path) {
			body, err := json.MarshalIndent(o.Body, "", "  ")
			if err != nil {
				return "", err
			}
			return string(body), nil
		}
	}
	return "", fmt.Errorf("no operation %q", want)
}

func parseOperations(data []byte) ([]operation, error) {
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("not a valid OpenAPI document: %v", err)
	}
	var ops []operation
	for p, item := range doc.Paths {
		for _, m := range httpMethods {
			body, ok := item[m]
			if !ok {
				continue
			}
			o := operation{Method: m, Path: p, Body: body}
			if fields, ok := body.(map[string]any); ok {
				o.ID, _ = fields["operationId"].(string)
				o.Summary, _ = fields["summary"].(string)
			}
			ops = append(ops, o)
		}
	}
	return ops, nil
}

func (tb *Toolbox) readSchema(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct{ Name string }
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	name := strings.TrimSpace(a.Name)
	if name == "" {
		return "", errors.New("name is required")
	}
	q := regexp.QuoteMeta(name)
	pattern := `(?i)(create\s+table(\s+if\s+not\s+exists)?|create\s+type|message|enum|type|model|input|interface|table)\s+["` + "`" + `]?` + q + `\b`
	args := []string{"--line-number", "--no-heading", "--max-count", "3", "-A", fmt.Sprint(schemaContext),
		"--glob", "*.sql", "--glob", "*.proto", "--glob", "*.graphql", "--glob", "*.gql", "--glob", "*.prisma", "--glob", "*.go",
		"-e", pattern, "--", "."}
	out, err := tb.rg(ctx, args...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out.Stdout) == "" {
		return "no definition of " + name, nil
	}
	return out.Stdout, nil
}

var docExt = map[string]bool{".md": true, ".rst": true, ".adoc": true, ".txt": true}

func (tb *Toolbox) readDocs(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct{ Path string }
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	if strings.TrimSpace(a.Path) == "" {
		out, err := tb.rg(ctx, "--files", "--sort", "path", "--glob", "*.md", "--glob", "*.rst", "--glob", "*.adoc", "--glob", "*.txt", "--", ".")
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(out.Stdout) == "" {
			return "no documentation files", nil
		}
		return limitLines(out.Stdout, maxSearchLines*2), nil
	}
	p, err := cleanRel(a.Path)
	if err != nil {
		return "", err
	}
	if !docExt[strings.ToLower(path.Ext(p))] {
		return "", fmt.Errorf("%q is not a documentation file; use open_file for code", a.Path)
	}
	data, err := tb.Session.ReadFile(ctx, p)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (tb *Toolbox) readMemory(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct{ Sections []string }
	if err := decode(raw, &a); err != nil {
		return "", err
	}
	if tb.Memory == nil {
		return "", errors.New("MEMORY is not available")
	}
	var sections []common.MemorySection
	for _, s := range a.Sections {
		sections = append(sections, common.MemorySection(s))
	}
	entries, err := tb.Memory.View(ctx, tb.ProjectID, sections, 6000)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "MEMORY holds nothing for these sections", nil
	}
	var b strings.Builder
	for _, e := range entries {
		tb.noteMemory(e.Body)
		fmt.Fprintf(&b, "[%s] %s\n", e.Section, e.Body)
	}
	return b.String(), nil
}

func (tb *Toolbox) write(ctx context.Context, c ToolCall) (ToolResult, error) {
	var a struct{ Path, Content string }
	if err := decode(c.Args, &a); err != nil {
		return ToolResult{Err: err.Error()}, nil
	}
	err := tb.Session.WriteFile(ctx, a.Path, []byte(a.Content))
	switch {
	case err == nil:
		return ToolResult{}, fmt.Errorf("%w: %s", ErrWriteAccepted, a.Path)
	case errors.Is(err, ports.ErrPolicyDenied):
		return ToolResult{
			Err:    "writes are not allowed in this read-only session",
			Denied: &Denial{Tool: c.Name, Path: a.Path, Reason: redact.String(err.Error())},
		}, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ToolResult{}, ctxErr
	}
	return ToolResult{Err: redact.String(err.Error())}, nil
}
