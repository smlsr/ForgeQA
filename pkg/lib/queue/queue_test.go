package queue

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

func TestWorkState_AC4_UnknownStateListsTheStateMachineValues(t *testing.T) {
	_, err := ParseState("teleporting")
	var invalid *InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v, want *InvalidError", err)
	}
	if invalid.Code != "invalid_state" || invalid.Field != "state" {
		t.Errorf("error = %+v", invalid)
	}
	want := []string{"queued", "running", "awaiting_clarification", "awaiting_plan_approval", "awaiting_steps_accept", "done", "kicked-back", "waiting-author", "failed"}
	if !slices.Equal(invalid.Valid, want) {
		t.Errorf("valid = %v, want %v", invalid.Valid, want)
	}
	for _, s := range want {
		if !strings.Contains(invalid.Error(), s) {
			t.Errorf("message %q does not name %s", invalid.Error(), s)
		}
	}
	for _, near := range []string{"Running", "kicked_back", " running", "running "} {
		if _, err := ParseState(near); err == nil {
			t.Errorf("state %q accepted", near)
		}
	}
}

func TestWorkState_AC5_EveryStateParsesAndEmptyMeansNoFilter(t *testing.T) {
	for _, s := range States() {
		got, err := ParseState(string(s))
		if err != nil || got != s {
			t.Errorf("ParseState(%s) = %q, %v", s, got, err)
		}
	}
	if got, err := ParseState(""); err != nil || got != "" {
		t.Errorf("empty state = %q, %v", got, err)
	}
	if got, err := ParsePhase(""); err != nil || got != "" {
		t.Errorf("empty phase = %q, %v", got, err)
	}
	if got, err := ParsePhase("B"); err != nil || got != common.PhaseB {
		t.Errorf("phase B = %q, %v", got, err)
	}
	_, err := ParsePhase("Z")
	var invalid *InvalidError
	if !errors.As(err, &invalid) || invalid.Code != "invalid_phase" || !slices.Equal(invalid.Valid, []string{"A", "B", "C"}) {
		t.Errorf("phase Z: %v", err)
	}
}

func TestWorkState_AC5_LiveAndFinishedCoverTheStateMachineOnce(t *testing.T) {
	seen := map[common.WorkState]int{}
	for _, s := range append(Live(), Finished()...) {
		seen[s]++
	}
	for _, s := range States() {
		if seen[s] != 1 {
			t.Errorf("state %s is in %d of Live and Finished, want exactly one", s, seen[s])
		}
	}
	if len(seen) != len(States()) {
		t.Errorf("Live and Finished name %d states, the state machine has %d", len(seen), len(States()))
	}
	for _, s := range Finished() {
		if !workqueue.Final(s) {
			t.Errorf("%s is counted over a window but the state machine can still move it", s)
		}
	}
}

func TestWorkState_AC5_InFlightIsWhatTheWorkerHolds(t *testing.T) {
	for _, s := range States() {
		held := s == common.WorkStateRunning || Awaiting(s)
		if InFlight(s) != held {
			t.Errorf("InFlight(%s) = %v, want %v", s, InFlight(s), held)
		}
		if workqueue.Final(s) && InFlight(s) {
			t.Errorf("%s is final but in flight", s)
		}
	}
	if !Awaiting(common.WorkStateAwaitingStepsAccept) || Awaiting(common.WorkStateWaitingAuthor) {
		t.Error("Awaiting must match awaiting_* only, not waiting-author")
	}
	for _, s := range []common.WorkState{common.WorkStateAwaitingClarification, common.WorkStateAwaitingPlanApproval, common.WorkStateAwaitingStepsAccept} {
		if !workqueue.Allowed(common.WorkStateRunning, s) || !workqueue.Allowed(s, common.WorkStateRunning) {
			t.Errorf("%s must be reachable from and return to running", s)
		}
	}
}

func TestWorkCursor_RoundTripsAndRejectsGarbage(t *testing.T) {
	p := Position{UpdatedAt: time.Date(2026, 10, 7, 9, 0, 0, 123456000, time.UTC), ID: "w|1"}
	got, err := DecodeCursor(EncodeCursor(p))
	if err != nil || !got.UpdatedAt.Equal(p.UpdatedAt) || got.ID != p.ID {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	for _, bad := range []string{"", "!!", "bm9wZQ", "MjAyNi0xMC0wN3xv"} {
		if _, err := DecodeCursor(bad); !errors.Is(err, ErrCursor) {
			t.Errorf("cursor %q: %v", bad, err)
		}
	}
}
