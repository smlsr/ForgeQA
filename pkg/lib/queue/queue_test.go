package queue_test

import (
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/queue"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

func TestWork_AC4_ParseStateRejectsAnUnknownStateAndListsTheValidOnes(t *testing.T) {
	_, err := queue.ParseState("teleporting")
	var bad *queue.InvalidStateError
	if !errors.As(err, &bad) {
		t.Fatalf("err = %v, want *InvalidStateError", err)
	}
	if bad.Got != "teleporting" || len(bad.Valid) != len(common.WorkState("").Values()) {
		t.Errorf("error = %+v", bad)
	}
	for _, s := range common.WorkState("").Values() {
		if !strings.Contains(err.Error(), string(s)) {
			t.Errorf("%q does not list %s", err, s)
		}
	}
	for _, raw := range []string{"", "Running", "kicked_back", " running"} {
		if _, err := queue.ParseState(raw); err == nil {
			t.Errorf("ParseState(%q) accepted", raw)
		}
	}
}

func TestWork_AC5_ParseStateAcceptsEveryDeclaredState(t *testing.T) {
	for _, s := range common.WorkState("").Values() {
		got, err := queue.ParseState(string(s))
		if err != nil || got != s {
			t.Errorf("ParseState(%q) = %q, %v", s, got, err)
		}
	}
}

// The groupings the dashboard counts must follow the state machine: an item is
// in flight exactly when it has started and can still move, and awaiting states
// are the ones a run parks in and leaves again.
func TestWork_AC5_GroupingsFollowTheSharedStateMachine(t *testing.T) {
	for _, s := range common.WorkState("").Values() {
		started := s != common.WorkStateQueued
		if got, want := queue.InFlight(s), started && !workqueue.Final(s); got != want {
			t.Errorf("InFlight(%s) = %v, want %v", s, got, want)
		}
		if queue.Awaiting(s) {
			if !workqueue.Allowed(s, common.WorkStateRunning) {
				t.Errorf("%s is awaiting but cannot resume to running", s)
			}
			if !workqueue.Allowed(common.WorkStateRunning, s) {
				t.Errorf("running cannot park in %s", s)
			}
		}
	}
	for _, reason := range []string{"clarification", "plan_approval", "costly_skill", "steps_accept", "anything"} {
		if state := workqueue.AwaitingState(reason); !queue.Awaiting(state) {
			t.Errorf("AwaitingState(%q) = %s is not an awaiting state", reason, state)
		}
	}
	if queue.InFlight(common.WorkStateQueued) || queue.InFlight(common.WorkStateDone) || !queue.InFlight(common.WorkStateRunning) {
		t.Error("queued and done are not in flight, running is")
	}
}
