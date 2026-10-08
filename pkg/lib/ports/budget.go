package ports

import "context"

// Budget guards a run's USD spend.
type Budget interface {
	// Check returns ErrBudgetExceeded once the run has spent its budget. An empty
	// runID returns ErrInvalid.
	Check(ctx context.Context, runID string) error
}
