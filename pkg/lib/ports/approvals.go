package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Approvals is the generic approval inbox: plan, steps, risk, costly skill,
// strategy proposal, memory and route request.
type Approvals interface {
	// Request opens a pending approval.
	Request(ctx context.Context, req common.ApprovalRequest) (common.Approval, error)
	// Await returns the decided approval, or the pending one with ErrAwaiting.
	Await(ctx context.Context, id string) (common.Approval, error)
	// Decide records the decision and runs the handler registered for the kind. A
	// second decision returns ErrAlreadyDecided; an unknown id returns ErrNotFound.
	Decide(ctx context.Context, id string, decision common.ApprovalDecision) (common.Approval, error)
}
