package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Reentry applies a rule table: a ref with a commit is a developer fix
// (retest from S09, webhook trigger); anything else is a fresh run. Set
// overrides the answer for one ticket.
type Reentry struct {
	base
	overrides map[string]common.RunRequest
}

var _ ports.Reentry = (*Reentry)(nil)

// NewReentry returns a resolver with the default rule table.
func NewReentry() *Reentry { return &Reentry{overrides: map[string]common.RunRequest{}} }

// Set makes Resolve return req for ticketRef.
func (f *Reentry) Set(ticketRef string, req common.RunRequest) *Reentry {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.overrides[ticketRef] = req
	return f
}

// Resolve implements ports.Reentry.
func (f *Reentry) Resolve(_ context.Context, projectID, ticketRef string, ref common.RunRef) (common.RunRequest, error) {
	unlock, err := f.begin("Resolve", projectID, ticketRef)
	if err != nil {
		return common.RunRequest{}, err
	}
	defer unlock()
	if ticketRef == "" {
		return common.RunRequest{}, fmt.Errorf("%w: ticket ref is required", ports.ErrInvalid)
	}
	if o, ok := f.overrides[ticketRef]; ok {
		return o, nil
	}
	req := common.RunRequest{TicketRef: ticketRef, Trigger: common.TriggerManual, Mode: common.RunModeFresh, Ref: &ref, Caller: common.CallerServer}
	if ref.Commit != "" {
		req.Trigger, req.Mode, req.FromStage = common.TriggerWebhook, common.RunModeRetest, common.StageS09
	}
	return req, nil
}
