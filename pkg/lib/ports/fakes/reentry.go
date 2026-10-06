package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Reentry maps a developer push (a ref with a commit) to a retest from S09 and
// anything else to a fresh manual run.
type Reentry struct{ base }

var _ ports.Reentry = (*Reentry)(nil)

// NewReentry returns the rule table.
func NewReentry() *Reentry { return &Reentry{} }

// Resolve implements ports.Reentry.
func (f *Reentry) Resolve(_ context.Context, projectID, ticketRef string, ref common.RunRef) (common.RunRequest, error) {
	unlock, err := f.begin("Resolve", projectID, ticketRef)
	if err != nil {
		return common.RunRequest{}, err
	}
	defer unlock()
	if ticketRef == "" {
		return common.RunRequest{}, fmt.Errorf("%w: ticketRef is required", ports.ErrInvalid)
	}
	req := common.RunRequest{TicketRef: ticketRef, Trigger: common.TriggerManual, Mode: common.RunModeFresh, Caller: common.CallerServer}
	if ref != (common.RunRef{}) {
		req.Ref = &ref
	}
	if ref.Commit != "" {
		req.Trigger, req.Mode, req.FromStage = common.TriggerWebhook, common.RunModeRetest, common.StageS09
	}
	return req, nil
}
