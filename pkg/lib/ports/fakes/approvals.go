package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Approvals keeps approvals in memory and runs the handler registered for a
// kind when it is decided.
type Approvals struct {
	base
	items    map[string]*common.Approval
	handlers map[common.ApprovalKind]func(common.Approval)
}

var _ ports.Approvals = (*Approvals)(nil)

// NewApprovals returns an empty inbox.
func NewApprovals() *Approvals {
	return &Approvals{items: map[string]*common.Approval{}, handlers: map[common.ApprovalKind]func(common.Approval){}}
}

// OnDecide registers the handler Decide calls for kind. The handler runs while
// the fake is locked and must not call back into it.
func (f *Approvals) OnDecide(kind common.ApprovalKind, h func(common.Approval)) *Approvals {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handlers[kind] = h
	return f
}

// Request implements ports.Approvals.
func (f *Approvals) Request(_ context.Context, req common.ApprovalRequest) (common.Approval, error) {
	unlock, err := f.begin("Request", req.ProjectID, string(req.Kind))
	if err != nil {
		return common.Approval{}, err
	}
	defer unlock()
	ts := f.now()
	a := common.Approval{
		ID: f.id(), ProjectID: req.ProjectID, RunID: req.RunID, Kind: req.Kind, Subject: req.Subject,
		State: common.ApprovalPending, RequestedBy: req.RequestedBy, CreatedAt: &ts,
	}
	f.items[a.ID] = &a
	return a, nil
}

// Await implements ports.Approvals.
func (f *Approvals) Await(_ context.Context, id string) (common.Approval, error) {
	unlock, err := f.begin("Await", id)
	if err != nil {
		return common.Approval{}, err
	}
	defer unlock()
	a, ok := f.items[id]
	if !ok {
		return common.Approval{}, fmt.Errorf("%w: approval %s", ports.ErrNotFound, id)
	}
	if a.State == common.ApprovalPending {
		return *a, ports.ErrAwaiting
	}
	return *a, nil
}

// Decide implements ports.Approvals.
func (f *Approvals) Decide(_ context.Context, id string, d common.ApprovalDecision) (common.Approval, error) {
	unlock, err := f.begin("Decide", id, d.Actor)
	if err != nil {
		return common.Approval{}, err
	}
	defer unlock()
	a, ok := f.items[id]
	if !ok {
		return common.Approval{}, fmt.Errorf("%w: approval %s", ports.ErrNotFound, id)
	}
	if a.State != common.ApprovalPending {
		return *a, fmt.Errorf("%w: approval %s is %s", ports.ErrAlreadyDecided, id, a.State)
	}
	ts := f.now()
	a.State = common.ApprovalRejected
	if d.Approve {
		a.State = common.ApprovalApproved
	}
	a.DecidedBy, a.Reason, a.DecidedAt = d.Actor, d.Reason, &ts
	if h := f.handlers[a.Kind]; h != nil {
		h(*a)
	}
	return *a, nil
}
