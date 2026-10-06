package fakes

import (
	"context"
	"fmt"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Renderer renders three golden kinds: markdown, jira_comment and pr_comment.
type Renderer struct{ base }

var _ ports.Renderer = (*Renderer)(nil)

// NewRenderer returns a renderer.
func NewRenderer() *Renderer { return &Renderer{} }

// Kinds returns the renderings the fake supports, sorted.
func (f *Renderer) Kinds() []string {
	k := []string{"jira_comment", "markdown", "pr_comment"}
	sort.Strings(k)
	return k
}

// Render implements ports.Renderer.
func (f *Renderer) Render(_ context.Context, b common.RunBundle, kind string) (string, error) {
	unlock, err := f.begin("Render", b.Index.RunID, kind)
	if err != nil {
		return "", err
	}
	defer unlock()
	idx := b.Index
	switch kind {
	case "markdown":
		return fmt.Sprintf("# QA %s pass %d: %s\n\n- run: %s\n- files: %d\n", idx.TicketRef, idx.Pass, idx.Overall, idx.RunID, len(idx.Files)), nil
	case "jira_comment":
		return fmt.Sprintf("QA verdict for %s (pass %d): %s", idx.TicketRef, idx.Pass, idx.Overall), nil
	case "pr_comment":
		return fmt.Sprintf("**QA %s** pass %d: `%s` (run %s)", idx.TicketRef, idx.Pass, idx.Overall, idx.RunID), nil
	}
	return "", fmt.Errorf("%w: unknown rendering %q", ports.ErrInvalid, kind)
}
