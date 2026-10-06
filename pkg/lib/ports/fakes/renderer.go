package fakes

import (
	"context"
	"fmt"
	"html"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Rendering kinds the fake supports.
const (
	RenderJiraComment = "jira_comment"
	RenderPRComment   = "pr_comment"
	RenderMarkdown    = "markdown"
	RenderHTML        = "html"
)

// Renderer renders fixed golden templates from the bundle index and verdict.
type Renderer struct{ base }

var _ ports.Renderer = (*Renderer)(nil)

// NewRenderer returns the renderer.
func NewRenderer() *Renderer { return &Renderer{} }

// Kinds lists every kind the fake renders, for RendererSuite.
func (f *Renderer) Kinds() []string {
	return []string{RenderJiraComment, RenderPRComment, RenderMarkdown, RenderHTML}
}

// Render implements ports.Renderer.
func (f *Renderer) Render(_ context.Context, b common.RunBundle, kind string) (string, error) {
	unlock, err := f.begin("Render", b.Index.RunID, kind)
	if err != nil {
		return "", err
	}
	defer unlock()
	line := fmt.Sprintf("%s pass %d: %s", b.Index.TicketRef, b.Index.Pass, b.Index.Overall)
	switch kind {
	case RenderJiraComment:
		return "*FORGE-QA* " + line + "\n", nil
	case RenderPRComment:
		return "**FORGE-QA** " + line + "\n", nil
	case RenderMarkdown:
		var sb strings.Builder
		fmt.Fprintf(&sb, "# %s\n\nRun %s\n", line, b.Index.RunID)
		if b.Verdict != nil {
			fmt.Fprintf(&sb, "\nOverall: %s\n", b.Verdict.Overall)
		}
		return sb.String(), nil
	case RenderHTML:
		return "<!doctype html><title>" + html.EscapeString(line) + "</title><h1>" + html.EscapeString(line) + "</h1>\n", nil
	}
	return "", fmt.Errorf("%w: unknown rendering kind %q", ports.ErrInvalid, kind)
}
