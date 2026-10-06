package ports

import "errors"

// Sentinel errors shared by every port. Implementations wrap them with %w so
// callers match with errors.Is.
var (
	// ErrNotFound means the named issue, run, object, asset or id does not exist.
	ErrNotFound = errors.New("ports: not found")
	// ErrInvalid means an argument failed validation before any work was done.
	ErrInvalid = errors.New("ports: invalid argument")
	// ErrConflict means the request contradicts the stored state, for example an
	// idempotency key reused with a different body.
	ErrConflict = errors.New("ports: conflict")
	// ErrLocked means another run holds the per-ticket lock.
	ErrLocked = errors.New("ports: ticket locked by another run")
	// ErrAwaiting means the call cannot finish until a person answers or decides;
	// the returned value still carries the pending record.
	ErrAwaiting = errors.New("ports: awaiting a person")
	// ErrPolicyDenied means the policy engine refused the operation.
	ErrPolicyDenied = errors.New("ports: denied by policy")
	// ErrBudgetExceeded means the run spent its USD budget.
	ErrBudgetExceeded = errors.New("ports: run budget exceeded")
	// ErrNotQueueable means a verdict may not enter the manual queue (FAIL never does).
	ErrNotQueueable = errors.New("ports: verdict is not queueable")
	// ErrAlreadyDecided means an approval already has a decision.
	ErrAlreadyDecided = errors.New("ports: already decided")
	// ErrNothingToCommit means a commit was requested with nothing staged.
	ErrNothingToCommit = errors.New("ports: nothing to commit")
	// ErrClosed means a session or recording was used after it finished.
	ErrClosed = errors.New("ports: closed")
	// ErrInvalidState means a stateful call arrived in the wrong order.
	ErrInvalidState = errors.New("ports: invalid state")
	// ErrInvalidJSON means a model answer failed its JSON schema after one retry.
	ErrInvalidJSON = errors.New("ports: model returned invalid json")
	// ErrNoRoute means no voice route satisfies the requested features.
	ErrNoRoute = errors.New("ports: no route")
)
