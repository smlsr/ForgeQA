package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
)

// Defaults of the keys the service reads through Settings.
const (
	// DefaultTTL is approvals.ttlHours (72) as a duration.
	DefaultTTL = 72 * time.Hour
	// DefaultReworkMode is pipeline.reworkMode.
	DefaultReworkMode = common.RunModeStepsRework
)

var (
	// ErrReasonRequired means a decision that needs a reason came without one.
	ErrReasonRequired = errors.New("approvals: a reason is required")
	// ErrPublish means a decision is stored but its bus event was not sent. The
	// returned value still carries the stored approval.
	ErrPublish = errors.New("approvals: event not published")
)

// Record is an approval as the store keeps it: the common.Approval row plus
// what a handler needs to apply the decision.
type Record struct {
	common.Approval
	// Payload is the subject-specific detail given to Request.
	Payload json.RawMessage
	// ExpiresAt is when a pending approval is swept to expired.
	ExpiresAt time.Time
}

// Decision is what a Handler receives: the approval as decided and the detail
// it was requested with.
type Decision struct {
	common.Approval
	// Payload is the detail given to Request.
	Payload json.RawMessage
	// Approve is true for an approval and false for a rejection.
	Approve bool
	// Actor is the person who decided.
	Actor string
	// Reason is the reason given with the decision; it may be empty.
	Reason string
}

// Handler applies the effect of a decision of one kind. It runs once per
// approval, after the decision is stored and before approval.decided is
// published. Returning an error puts the approval back to pending.
type Handler func(ctx context.Context, d Decision) error

// Filter selects approvals of one project. Empty fields match everything.
type Filter struct {
	Kind  common.ApprovalKind
	State common.ApprovalState
	RunID string
}

// Store keeps approvals. Every call that names an id is by id alone: the
// caller compares Record.ProjectID with its own project.
type Store interface {
	// Insert stores a new approval.
	Insert(ctx context.Context, rec Record) error
	// Get returns one approval, or ports.ErrNotFound.
	Get(ctx context.Context, id string) (Record, error)
	// List returns the approvals of a project that match f, newest first.
	List(ctx context.Context, projectID string, f Filter) ([]Record, error)
	// Resolve moves a pending approval to state exactly once and returns it. An
	// approval that is not pending returns ports.ErrAlreadyDecided.
	Resolve(ctx context.Context, id string, state common.ApprovalState, actor, reason string, at time.Time) (Record, error)
	// Reopen puts a resolved approval back to pending, for a decision whose
	// handler failed.
	Reopen(ctx context.Context, id string) error
	// ExpirePending moves every pending approval whose ExpiresAt is not after
	// now to expired and returns them.
	ExpirePending(ctx context.Context, now time.Time) ([]Record, error)
}

// Settings are the per-project keys of the service.
type Settings struct {
	// TTL is approvals.ttlHours: how long an approval may stay pending.
	TTL time.Duration
	// ReworkMode is pipeline.reworkMode: steps_rework or replan.
	ReworkMode common.RunMode
}

// SettingsFunc reads Settings for a project. A zero field means its default.
type SettingsFunc func(ctx context.Context, projectID string) (Settings, error)

func resolveSettings(ctx context.Context, f SettingsFunc, projectID string) (Settings, error) {
	var s Settings
	if f != nil {
		var err error
		if s, err = f(ctx, projectID); err != nil {
			return Settings{}, err
		}
	}
	if s.TTL <= 0 {
		s.TTL = DefaultTTL
	}
	if s.ReworkMode != common.RunModeReplan {
		s.ReworkMode = DefaultReworkMode
	}
	return s, nil
}

// RolesFor returns the roles that may decide an approval of kind: approver for
// plan, steps, risk and costly skill; project_admin for strategy proposal,
// memory and route request. Every set includes the roles above it.
func RolesFor(kind common.ApprovalKind) []common.Role {
	switch kind {
	case common.ApprovalKindStrategyProposal, common.ApprovalKindMemory, common.ApprovalKindRouteRequest:
		return auth.RolesProjectAdmin
	default:
		return auth.RolesApprove
	}
}

// MayDecide reports whether a caller holding roles may decide an approval of kind.
func MayDecide(kind common.ApprovalKind, roles []common.Role) bool {
	allowed := RolesFor(kind)
	for _, have := range roles {
		for _, want := range allowed {
			if have == want {
				return true
			}
		}
	}
	return false
}
