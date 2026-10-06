package fakes

import (
	"context"
	"fmt"
	"html"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Replay renders a fixed HTML page naming the call's ids.
type Replay struct{ base }

var _ ports.Replay = (*Replay)(nil)

// NewReplay returns a renderer.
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
	return fmt.Sprintf("<!doctype html>\n<title>Replay %[1]s</title>\n<h1>Call %[1]s</h1>\n<p>server %s, client %s</p>\n",
		html.EscapeString(r.TransactionID), html.EscapeString(r.ServerCID), html.EscapeString(r.ClientCID)), nil
}
