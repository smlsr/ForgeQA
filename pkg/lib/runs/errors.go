package runs

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNotFound means the run, or the project of a start, is not visible to the caller.
	ErrNotFound = errors.New("runs: not found")
	// ErrProjectRequired means a start had no project.
	ErrProjectRequired = errors.New("runs: project required")
	// ErrProjectArchived means the project accepts no new runs.
	ErrProjectArchived = errors.New("runs: project archived")
	// ErrTicketNotFound means the ticket is neither a local ticket nor known to the tracker.
	ErrTicketNotFound = errors.New("runs: ticket not found")
	// ErrStepsNotAccepted means phase C needs an accepted test step set and the
	// latest one is not accepted.
	ErrStepsNotAccepted = errors.New("runs: steps not accepted")
	// ErrNotAwaiting means a resume was asked of a run that is not awaiting.
	ErrNotAwaiting = errors.New("runs: run is not awaiting")
	// ErrNotCancellable means the run has already finished with a result.
	ErrNotCancellable = errors.New("runs: run already finished")
	// ErrIdempotencyConflict means the idempotency key was used for a different request.
	ErrIdempotencyConflict = errors.New("runs: idempotency key reused with a different request")
	// ErrInvalid is wrapped by InvalidError.
	ErrInvalid = errors.New("runs: invalid request")
	// ErrBadCursor means a list cursor is not one this service issued.
	ErrBadCursor = errors.New("runs: bad cursor")
)

// InvalidError is a request that fails validation. It never carries a value
// the caller sent, only the name of the field and the rule.
type InvalidError struct{ Message string }

// Error returns the message.
func (e *InvalidError) Error() string { return e.Message }

// Is reports true for ErrInvalid.
func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

func invalid(format string, args ...any) error {
	return &InvalidError{Message: fmt.Sprintf(format, args...)}
}

// LockedError means another run holds the lock of the ticket.
type LockedError struct {
	// Holder is the id of the run that holds the lock.
	Holder string
	// ExpiresAt is when the lock lapses if the holder does not finish.
	ExpiresAt time.Time
}

// Error says who holds the lock.
func (e *LockedError) Error() string { return "runs: ticket locked by " + e.Holder }
