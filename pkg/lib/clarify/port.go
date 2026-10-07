package clarify

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Port returns the engine as ports.Clarify, the interface the stages consume.
// Request returns the stored request and ErrAwaiting when the run must park;
// it returns a nil error when MEMORY answered every question or assume mode
// recorded assumptions. Stages that need the memory hits or the RISK notes call
// Engine.Ask instead.
func (e *Engine) Port() ports.Clarify { return port{e} }

type port struct{ e *Engine }

var _ ports.Clarify = port{}

// Request implements ports.Clarify.
func (p port) Request(ctx context.Context, run common.Run, stage common.StageID, questions []common.ClarificationQuestion) (common.ClarificationRequest, error) {
	out, err := p.e.Ask(ctx, run, stage, questions)
	return out.Request, err
}

// Answer implements ports.Clarify.
func (p port) Answer(ctx context.Context, id string, n int, text, actor string) (common.ClarificationRequest, error) {
	return p.e.Answer(ctx, id, n, text, actor)
}
