package queue

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Codes of an InvalidError, the error codes of the 422 body.
const (
	CodeInvalidState = "invalid_state"
	CodeInvalidPhase = "invalid_phase"
)

// InvalidError is a filter value outside its enum. Valid lists what is allowed.
type InvalidError struct {
	// Code is CodeInvalidState or CodeInvalidPhase.
	Code string
	// Field is the query parameter, "state" or "phase".
	Field string
	// Valid are the accepted values in declaration order.
	Valid []string
}

// Error returns the message of the 422 body.
func (e *InvalidError) Error() string {
	return fmt.Sprintf("%s must be one of: %s", e.Field, strings.Join(e.Valid, ", "))
}

// States returns every work state, in the order of the state machine.
func States() []common.WorkState { return common.WorkState("").Values() }

// ParseState validates a ?state value against common.WorkState, the type the
// state machine of pkg/lib/workqueue uses. The empty string is "no filter".
func ParseState(s string) (common.WorkState, error) {
	if s == "" {
		return "", nil
	}
	state := common.WorkState(s)
	if !state.Valid() {
		return "", &InvalidError{Code: CodeInvalidState, Field: "state", Valid: names(States())}
	}
	return state, nil
}

// ParsePhase validates a ?phase value against common.Phase. The empty string
// is "no filter".
func ParsePhase(s string) (common.Phase, error) {
	if s == "" {
		return "", nil
	}
	phase := common.Phase(s)
	if !phase.Valid() {
		return "", &InvalidError{Code: CodeInvalidPhase, Field: "phase", Valid: names(common.Phase("").Values())}
	}
	return phase, nil
}

func names[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

// Live are the states of work that is still on the board: not finished, or
// waiting for the ticket author, which the state machine treats as final but
// which stays listed until the author acts. They stay few, so the dashboard
// counts them in full.
func Live() []common.WorkState {
	return []common.WorkState{
		common.WorkStateQueued, common.WorkStateRunning,
		common.WorkStateAwaitingClarification, common.WorkStateAwaitingPlanApproval, common.WorkStateAwaitingStepsAccept,
		common.WorkStateWaitingAuthor,
	}
}

// Finished are the states that only accumulate, so the dashboard counts them
// over a time window.
func Finished() []common.WorkState {
	return []common.WorkState{common.WorkStateDone, common.WorkStateKickedBack, common.WorkStateFailed}
}

// InFlight reports whether an agent holds the item now: it is running or
// parked on a clarification or an approval.
func InFlight(s common.WorkState) bool {
	switch s {
	case common.WorkStateRunning, common.WorkStateAwaitingClarification,
		common.WorkStateAwaitingPlanApproval, common.WorkStateAwaitingStepsAccept:
		return true
	}
	return false
}

// Awaiting reports whether the item is parked on a person.
func Awaiting(s common.WorkState) bool { return strings.HasPrefix(string(s), "awaiting_") }

// Position is where a list page ended. Items sort by UpdatedAt then ID, newest first.
type Position struct {
	UpdatedAt time.Time
	ID        string
}

// ErrCursor is returned for a cursor that is not one EncodeCursor made.
var ErrCursor = errors.New("queue: malformed cursor")

// EncodeCursor returns the opaque cursor of a position.
func EncodeCursor(p Position) string {
	raw := p.UpdatedAt.UTC().Format(time.RFC3339Nano) + "|" + p.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursor reads a cursor made by EncodeCursor.
func DecodeCursor(s string) (Position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Position{}, ErrCursor
	}
	at, id, found := strings.Cut(string(raw), "|")
	if !found || id == "" {
		return Position{}, ErrCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return Position{}, ErrCursor
	}
	return Position{UpdatedAt: t, ID: id}, nil
}
