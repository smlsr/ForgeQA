package workqueue_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

var ctx = context.Background()

func TestWorkqueue_AC1_StateMachineAllowsExactlyTheDocumentedMoves(t *testing.T) {
	const (
		q   = common.WorkStateQueued
		run = common.WorkStateRunning
		aC  = common.WorkStateAwaitingClarification
		aP  = common.WorkStateAwaitingPlanApproval
		aS  = common.WorkStateAwaitingStepsAccept
		don = common.WorkStateDone
		kb  = common.WorkStateKickedBack
		wa  = common.WorkStateWaitingAuthor
		fl  = common.WorkStateFailed
	)
	allowed := map[[2]workqueue.State]bool{
		{q, run}: true, {q, fl}: true,
		{run, aC}: true, {run, aP}: true, {run, aS}: true, {run, don}: true, {run, kb}: true, {run, wa}: true, {run, fl}: true,
		{aC, run}: true, {aP, run}: true, {aS, run}: true,
		{aC, don}: true, {aP, don}: true, {aS, don}: true,
		{aC, fl}: true, {aP, fl}: true, {aS, fl}: true,
	}
	for _, from := range common.WorkState("").Values() {
		for _, to := range common.WorkState("").Values() {
			if got, want := workqueue.Allowed(from, to), allowed[[2]workqueue.State{from, to}]; got != want {
				t.Errorf("Allowed(%s, %s) = %v, want %v", from, to, got, want)
			}
		}
	}
	for _, s := range []workqueue.State{don, kb, wa, fl} {
		if !workqueue.Final(s) {
			t.Errorf("%s must be final", s)
		}
	}
	for _, s := range []workqueue.State{q, run, aC, aP, aS} {
		if workqueue.Final(s) {
			t.Errorf("%s must not be final", s)
		}
	}
}

func TestWorkqueue_AC1_IllegalTransitionIsRejectedAndChangesNothing(t *testing.T) {
	q := workqueue.New(workqueue.NewMemStore(), nil)
	if _, err := q.Ensure(ctx, "p", "r1", "T-1", "A"); err != nil {
		t.Fatal(err)
	}
	_, err := q.Transition(ctx, "p", "r1", common.WorkStateDone)
	if !errors.Is(err, workqueue.ErrIllegalTransition) {
		t.Fatalf("queued -> done = %v, want ErrIllegalTransition", err)
	}
	it, _ := q.Get(ctx, "p", "r1")
	if it.State != common.WorkStateQueued {
		t.Errorf("state = %s after a rejected move, want queued", it.State)
	}
	if _, err := q.Transition(ctx, "p", "r1", "bogus"); !errors.Is(err, workqueue.ErrIllegalTransition) {
		t.Errorf("unknown state error = %v", err)
	}
	if _, err := q.Transition(ctx, "p", "nope", common.WorkStateRunning); !errors.Is(err, workqueue.ErrNotFound) {
		t.Errorf("unknown run error = %v, want ErrNotFound", err)
	}
}

func TestWorkqueue_AC1_FullLifecycleWithAwaitingAndResume(t *testing.T) {
	q := workqueue.New(workqueue.NewMemStore(), nil)
	it, err := q.Ensure(ctx, "p", "r1", "T-1", "")
	if err != nil || it.State != common.WorkStateQueued {
		t.Fatalf("Ensure = %+v, %v", it, err)
	}
	again, _ := q.Ensure(ctx, "p", "r1", "T-1", "")
	if again.ID != it.ID {
		t.Error("Ensure created a second item for the same run")
	}
	steps := []struct {
		to   workqueue.State
		opts []workqueue.Option
	}{
		{common.WorkStateRunning, nil},
		{common.WorkStateAwaitingPlanApproval, []workqueue.Option{workqueue.WithStage(common.StageS06), workqueue.WithReason("plan_approval")}},
		{common.WorkStateRunning, nil},
		{common.WorkStateDone, nil},
	}
	for _, s := range steps {
		got, err := q.Transition(ctx, "p", "r1", s.to, s.opts...)
		if err != nil || got.State != s.to {
			t.Fatalf("-> %s: %+v, %v", s.to, got, err)
		}
	}
	if _, err := q.Transition(ctx, "p", "r1", common.WorkStateRunning); !errors.Is(err, workqueue.ErrIllegalTransition) {
		t.Errorf("done -> running = %v, want ErrIllegalTransition", err)
	}
}

func TestWorkqueue_AC1_TouchSetsStageWithoutMovingAndRefusesFinalItems(t *testing.T) {
	q := workqueue.New(workqueue.NewMemStore(), nil)
	_, _ = q.Ensure(ctx, "p", "r1", "T-1", "")
	_, _ = q.Transition(ctx, "p", "r1", common.WorkStateRunning)
	it, err := q.Touch(ctx, "p", "r1", workqueue.WithStage(common.StageS04))
	if err != nil || it.State != common.WorkStateRunning || it.Stage != "S04" {
		t.Fatalf("Touch = %+v, %v", it, err)
	}
	_, _ = q.Transition(ctx, "p", "r1", common.WorkStateFailed, workqueue.WithReason("boom"))
	if _, err := q.Touch(ctx, "p", "r1", workqueue.WithStage(common.StageS05)); !errors.Is(err, workqueue.ErrIllegalTransition) {
		t.Errorf("Touch of a failed item = %v", err)
	}
	it, _ = q.Get(ctx, "p", "r1")
	if it.Reason != "boom" {
		t.Errorf("reason = %q, want boom", it.Reason)
	}
}

func TestWorkqueue_AC1_AwaitingStateMapsReasons(t *testing.T) {
	for reason, want := range map[string]workqueue.State{
		"plan_approval": common.WorkStateAwaitingPlanApproval, "costly_skill": common.WorkStateAwaitingPlanApproval,
		"steps_accept": common.WorkStateAwaitingStepsAccept, "clarification": common.WorkStateAwaitingClarification,
		"anything else": common.WorkStateAwaitingClarification,
	} {
		if got := workqueue.AwaitingState(reason); got != want {
			t.Errorf("AwaitingState(%q) = %s, want %s", reason, got, want)
		}
	}
}

func TestWorkqueue_AC1_ConcurrentMovesHaveOneWinner(t *testing.T) {
	q := workqueue.New(workqueue.NewMemStore(), nil)
	_, _ = q.Ensure(ctx, "p", "r1", "T-1", "")
	_, _ = q.Transition(ctx, "p", "r1", common.WorkStateRunning)
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := q.Transition(ctx, "p", "r1", common.WorkStateDone)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		switch {
		case err == nil:
			wins++
		case !errors.Is(err, workqueue.ErrIllegalTransition):
			t.Errorf("loser error = %v, want ErrIllegalTransition", err)
		}
	}
	if wins != 1 {
		t.Fatalf("%d goroutines moved the item to done, want exactly 1", wins)
	}
}
