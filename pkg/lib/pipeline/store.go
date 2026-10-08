package pipeline

import (
	"context"
	"errors"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ErrRunNotFound is returned by a Store for a run id it does not hold.
var ErrRunNotFound = errors.New("pipeline: run not found")

// RunUpdate changes a qa_runs row. A nil or empty field is left alone.
type RunUpdate struct {
	Status        common.RunStatus
	CostUSDMicros *int64
	EndedAt       *time.Time
}

// Store is the part of the database the runner needs. The qa_work_queue item is
// kept by pkg/lib/workqueue. Every call names the project, so an implementation
// scopes the work to its tenant.
type Store interface {
	// LoadRun reads a qa_runs row. An unknown id returns ErrRunNotFound.
	LoadRun(ctx context.Context, projectID, runID string) (common.Run, error)
	// UpdateRun writes the fields set in u.
	UpdateRun(ctx context.Context, projectID, runID string, u RunUpdate) error
	// LoadTicket returns the normalized ticket the project holds locally for
	// ticketRef, or nil when it holds none.
	LoadTicket(ctx context.Context, projectID, ticketRef string) (*common.Ticket, error)
	// StageResults returns the qa_stage_results rows of a run.
	StageResults(ctx context.Context, projectID, runID string) ([]common.StageResult, error)
	// SaveStageResult writes the row of (run, stage), replacing an earlier row
	// of the same pair: a stage has exactly one row per run.
	SaveStageResult(ctx context.Context, projectID string, res common.StageResult) error
	// ReleaseLock deletes the per-ticket lock (qa_locks) of the project.
	ReleaseLock(ctx context.Context, projectID, ticketRef string) error
}
