package render

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"strings"
	"text/template"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	rendertemplates "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/render"
)

// The kinds Render accepts. The first three are stored in qa_output_renders.
const (
	KindJiraComment  = "jira_comment"
	KindPRComment    = "pr_comment"
	KindVerdictJSON  = "verdict_json"
	KindCheckSummary = "check_summary"
	KindSlack        = "slack"
)

// CheckName is the name of the pull request check and build status.
const CheckName = "forge-qa"

// Kinds returns every kind the engine renders.
func Kinds() []string {
	return []string{KindJiraComment, KindPRComment, KindVerdictJSON, KindCheckSummary, KindSlack}
}

// templateFiles maps a text kind to its template in templates/render.
var templateFiles = map[string]string{
	KindJiraComment:  "jira_comment.md.tmpl",
	KindPRComment:    "pr_comment.md.tmpl",
	KindCheckSummary: "check_summary.tmpl",
	KindSlack:        "slack.tmpl",
}

// Linker turns an evidence key into a URL a reader can open without
// credentials, for example a signed object-store URL.
type Linker interface {
	// EvidenceURL returns the URL of the object under key. An error makes the
	// engine fall back to a console deep link for that key.
	EvidenceURL(ctx context.Context, key string) (string, error)
}

// Options configure an Engine.
type Options struct {
	// ConsoleURL is the base URL of the console, for example
	// https://qa.example.com. Links are relative paths when it is empty.
	ConsoleURL string
	// Links signs evidence URLs. Nil means every evidence link is a console deep link.
	Links Linker
}

// PassRecord is one row of the pass history table.
type PassRecord struct {
	Pass          int
	RunID         string
	Overall       common.Overall
	ACsPassed     int
	ACsTotal      int
	Commit        string
	CostUsdMicros int64
}

// PassFromVerdict builds the history row of a verdict.
func PassFromVerdict(v common.Verdict, commit string) PassRecord {
	rec := PassRecord{Pass: v.Pass, RunID: v.RunID, Overall: v.Overall, ACsTotal: len(v.PerAC), Commit: commit, CostUsdMicros: v.CostUsdMicros}
	for _, ac := range v.PerAC {
		if ac.Status == common.AcStatusPass {
			rec.ACsPassed++
		}
	}
	return rec
}

// Input is everything one rendering reads. Bundle.Verdict is required.
type Input struct {
	// Bundle carries the verdict, the ticket and the stage outputs.
	Bundle common.RunBundle
	// Run is the run row: it supplies the commit and the pull request link.
	Run *common.Run
	// History holds the earlier passes of the ticket, oldest first. The
	// current pass is added by the engine.
	History []PassRecord
	// Clarifications are the clarification questions still open.
	Clarifications []string
	// Elapsed is the run's wall time. It is shown only when the stages of the
	// bundle carry no start and end times.
	Elapsed time.Duration
	// Ticketless marks a run with no tracker ticket: the output carries the
	// "would write" notice.
	Ticketless bool
}

// Engine renders run bundles. It is safe for concurrent use.
type Engine struct {
	opts      Options
	templates map[string]*template.Template
}

var _ ports.Renderer = (*Engine)(nil)

// New parses the embedded templates.
func New(opts Options) (*Engine, error) {
	return newFromFS(rendertemplates.FS, opts)
}

func newFromFS(fsys fs.FS, opts Options) (*Engine, error) {
	opts.ConsoleURL = strings.TrimRight(opts.ConsoleURL, "/")
	e := &Engine{opts: opts, templates: map[string]*template.Template{}}
	for kind, name := range templateFiles {
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("render: read template %s: %w", name, err)
		}
		t, err := template.New(name).Funcs(template.FuncMap{"slack": slackEscape}).Option("missingkey=error").Parse(string(src))
		if err != nil {
			return nil, fmt.Errorf("render: parse template %s: %w", name, err)
		}
		e.templates[kind] = t
	}
	return e, nil
}

// Render implements ports.Renderer for a bundle alone: no history, no open
// clarifications, a linked run. An unknown kind returns ports.ErrInvalid.
func (e *Engine) Render(ctx context.Context, bundle common.RunBundle, kind string) (string, error) {
	return e.RenderInput(ctx, Input{Bundle: bundle}, kind)
}

// RenderInput renders kind from in. An unknown kind or an input without a
// verdict returns ports.ErrInvalid.
func (e *Engine) RenderInput(ctx context.Context, in Input, kind string) (string, error) {
	if kind == KindVerdictJSON {
		return renderVerdictJSON(in)
	}
	t, ok := e.templates[kind]
	if !ok {
		return "", fmt.Errorf("%w: render kind %q", ports.ErrInvalid, kind)
	}
	v, err := e.buildView(ctx, in)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, v); err != nil {
		return "", fmt.Errorf("render: execute %s: %w", kind, err)
	}
	return buf.String(), nil
}

func renderVerdictJSON(in Input) (string, error) {
	if in.Bundle.Verdict == nil {
		return "", fmt.Errorf("%w: bundle has no verdict", ports.ErrInvalid)
	}
	b, err := json.MarshalIndent(in.Bundle.Verdict, "", "  ")
	if err != nil {
		return "", fmt.Errorf("render: encode verdict: %w", err)
	}
	return string(b) + "\n", nil
}

// ConsoleRunURL is the console page of a run under base.
func ConsoleRunURL(base, runID string) string {
	return strings.TrimRight(base, "/") + "/qa/runs/" + url.PathEscape(runID)
}
