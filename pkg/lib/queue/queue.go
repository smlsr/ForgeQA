// Package queue holds what the read side of the agent work queue needs from the
// shared state machine: parsing a state filter against common.WorkState, and
// the two groupings the dashboard counts (awaiting and in flight). It never
// moves an item; transitions belong to pkg/lib/workqueue, whose rules the tests
// of this package pin these groupings to.
package queue

import (
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// InvalidStateError is returned for a state that common.WorkState does not declare.
type InvalidStateError struct {
	// Got is the rejected value.
	Got string
	// Valid lists every declared state, in declaration order.
	Valid []common.WorkState
}

// Error lists the valid states.
func (e *InvalidStateError) Error() string {
	names := make([]string, len(e.Valid))
	for i, s := range e.Valid {
		names[i] = string(s)
	}
	return "state must be one of: " + strings.Join(names, ", ")
}

// ParseState converts raw to a WorkState. An unknown value returns an
// *InvalidStateError listing the valid states.
func ParseState(raw string) (common.WorkState, error) {
	state := common.WorkState(raw)
	if !state.Valid() {
		return "", &InvalidStateError{Got: raw, Valid: state.Values()}
	}
	return state, nil
}

// Awaiting reports whether a run in state is parked for an answer.
func Awaiting(state common.WorkState) bool {
	return strings.HasPrefix(string(state), "awaiting_")
}

// InFlight reports whether a run in state is being worked or is parked: running
// or awaiting_*. A queued run has not started and a final state has ended.
func InFlight(state common.WorkState) bool {
	return state == common.WorkStateRunning || Awaiting(state)
}
