package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Applicability decides per ticket which kinds of test apply. Nothing is
// mandatory and voice is opt-in; every decision records its reason.
type Applicability interface {
	// Decide returns one decision per considered test kind, each with a reason.
	Decide(ctx context.Context, run common.Run, impact common.ImpactSet, ticket common.Ticket, cfg common.ProjectConfig) ([]common.ApplicabilityDecision, error)
}
