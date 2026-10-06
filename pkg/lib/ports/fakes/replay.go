package fakes

import (
	"context"
	"fmt"
	"html"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Replay renders one golden HTML page per call: the call ids, then a table of
// artifacts sorted by name.
type Replay struct{ base }

var _ ports.Replay = (*Replay)(nil)

// NewReplay returns the renderer.
func NewReplay() *Replay { return &Replay{} }

// Render implements ports.Replay.
func (f *Replay) Render(_ context.Context, r common.TwowayRunResult) (string, error) {
	unlock, err := f.begin("Render", r.TransactionID)
	if err != nil {
		return "", err
	}
	defer unlock()
	if r.TransactionID == "" {
		return "", fmt.Errorf("%w: the call has no transaction id", ports.ErrInvalid)
	}
	esc := html.EscapeString
	var sb strings.Builder
	fmt.Fprintf(&sb, "<!doctype html><title>Call %s</title><h1>Call %s</h1>\n", esc(r.TransactionID), esc(r.TransactionID))
	fmt.Fprintf(&sb, "<p>server %s, client %s</p>\n<table>\n", esc(r.ServerCID), esc(r.ClientCID))
	names := make([]string, 0, len(r.Artifacts))
	for n := range r.Artifacts {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(&sb, "<tr><td>%s</td><td>%s</td></tr>\n", esc(n), esc(r.Artifacts[n]))
	}
	sb.WriteString("</table>\n")
	return sb.String(), nil
}
