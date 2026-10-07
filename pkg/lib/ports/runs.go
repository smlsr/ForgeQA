package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Runs starts, resumes and lists pipeline runs.
type Runs interface {
	// Start creates a run. It numbers the pass per ticket, takes the per-ticket
	// lock (ErrLocked when held) and honours req.IdempotencyKey: the same key and
	// body return the same run, a different body returns ErrConflict.
	Start(ctx context.Context, projectID string, req common.RunRequest) (common.Run, error)
	// Resume continues an awaiting run from fromStage. A run that is not awaiting
	// returns ErrConflict; an unknown id returns ErrNotFound.
	Resume(ctx context.Context, id string, fromStage common.StageID) (common.Run, error)
	// History lists the runs of a ticket, oldest first.
	History(ctx context.Context, projectID, ticketRef string) ([]common.Run, error)
}
