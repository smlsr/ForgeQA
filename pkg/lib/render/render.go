package render

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"text/template"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	rendertpl "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/render"
)

// Output kinds. KindVerdictJSON is the verdict marshalled as JSON; the others
// come from the template of the same name.
const (
	KindJiraComment  = "jira_comment"
	KindPRComment    = "pr_comment"
	KindCheckSummary = "check_summary"
	KindSlack        = "slack"
	KindVerdictJSON  = "verdict_json"
)

// Kinds returns every kind the engine renders.
func Kinds() []string {
	return []string{KindJiraComment, KindPRComment, KindCheckSummary, KindSlack, KindVerdictJSON}
}

var templateFiles = map[string]string{
	KindJiraComment:  "jira_comment.md.tmpl",
	KindPRComment:    "pr_comment.md.tmpl",
	KindCheckSummary: "check_summary.tmpl",
	KindSlack:        "slack.tmpl",
}

// Input is everything a rendering is made from. Every field comes from the
// bundle of the run or from the bundles of its earlier passes.
type Input struct {
	// Bundle holds the verdict, the ticket and the stage outputs.
	Bundle common.RunBundle
	// Run is run.json of the bundle. It supplies the commit.
	Run *common.Run
	// Previous holds the verdicts of earlier passes of the same ticket (the
	// pass history table). Their order does not matter.
	Previous []common.Verdict
	// WouldWrite adds the notice of a run that writes nothing to a tracker.
	WouldWrite bool
	// BaseURL is the console base URL; evidence and run links deep-link into it.
	BaseURL string
	// EvidenceURLs maps an evidence key to a signed URL. A key without an entry
	// gets a console deep link, or is shown as plain text without a BaseURL.
	EvidenceURLs map[string]string
}

// Engine renders the outputs of a run. It implements ports.Renderer and is
// safe for concurrent use.
type Engine struct {
	templates map[string]*template.Template
}

var _ ports.Renderer = (*Engine)(nil)

// New parses the embedded templates.
func New() (*Engine, error) { return NewFromFS(rendertpl.FS) }

// NewFromFS parses the four templates from fsys.
func NewFromFS(fsys fs.FS) (*Engine, error) {
	e := &Engine{templates: map[string]*template.Template{}}
	for kind, file := range templateFiles {
		raw, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, fmt.Errorf("render: read template %s: %w", file, err)
		}
		t, err := template.New(file).Option("missingkey=error").Parse(string(raw))
		if err != nil {
			return nil, fmt.Errorf("render: parse template %s: %w", file, err)
		}
		e.templates[kind] = t
	}
	return e, nil
}

// Render implements ports.Renderer. The same bundle and kind always give the
// same text. An unknown kind or a bundle without a verdict returns ports.ErrInvalid.
func (e *Engine) Render(ctx context.Context, bundle common.RunBundle, kind string) (string, error) {
	return e.RenderInput(ctx, Input{Bundle: bundle}, kind)
}

// RenderInput renders kind from in.
func (e *Engine) RenderInput(_ context.Context, in Input, kind string) (string, error) {
	if kind != KindVerdictJSON {
		if _, ok := e.templates[kind]; !ok {
			return "", fmt.Errorf("%w: unknown render kind %q", ports.ErrInvalid, kind)
		}
	}
	v, err := newView(in)
	if err != nil {
		return "", err
	}
	if kind == KindVerdictJSON {
		b, err := json.MarshalIndent(in.Bundle.Verdict, "", "  ")
		if err != nil {
			return "", fmt.Errorf("render: marshal verdict: %w", err)
		}
		return string(b) + "\n", nil
	}
	var buf bytes.Buffer
	if err := e.templates[kind].Execute(&buf, v); err != nil {
		return "", fmt.Errorf("render: %s: %w", kind, err)
	}
	return tidy(redact.String(buf.String())), nil
}

// tidy trims trailing spaces and collapses three or more newlines to two, so
// optional sections leave no gaps and the goldens stay stable.
func tidy(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	out := strings.Join(lines, "\n")
	for strings.Contains(out, "\n\n\n") {
		out = strings.ReplaceAll(out, "\n\n\n", "\n\n")
	}
	return strings.TrimSpace(out) + "\n"
}
