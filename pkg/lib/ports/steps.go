package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Steps owns the English test steps: generation, revisions and acceptance.
type Steps interface {
	// Generate writes the steps for plan as revision 1 in review.
	Generate(ctx context.Context, run common.Run, plan common.TestPlan, brief common.CodeBrief) (common.TestStepSet, error)
	// Diff lists the steps added, removed or changed from a to b.
	Diff(ctx context.Context, a, b common.TestStepSet) (common.StepsDiff, error)
	// Validate returns the problems that stop a step set from being accepted.
	Validate(ctx context.Context, set common.TestStepSet) ([]string, error)
	// Accept marks a revision accepted by actor and supersedes the previously accepted one.
	Accept(ctx context.Context, id, actor string) (common.TestStepSet, error)
	// AcceptedFor returns the accepted revision of a ticket, or ErrNotFound.
	AcceptedFor(ctx context.Context, ticketRef string) (common.TestStepSet, error)
}
