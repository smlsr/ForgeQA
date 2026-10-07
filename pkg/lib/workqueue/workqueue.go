// Package workqueue is the state machine behind qa_work_queue, the agent work
// queue (distinct from qa_manual_queue). One item exists per run:
//
//	queued -> running -> awaiting_clarification | awaiting_plan_approval | awaiting_steps_accept
//	awaiting_* -> running
//	running | awaiting_* -> done | kicked-back | waiting-author | failed
//
// done, kicked-back, waiting-author and failed are final. The pipeline runner
// moves an item through Queue; an illegal move returns ErrIllegalTransition and
// changes nothing.
package workqueue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

var (
	// ErrIllegalTransition is returned for a move the state machine does not allow.
	ErrIllegalTransition = errors.New("workqueue: illegal transition")
	// ErrNotFound is returned when a run has no work item.
	ErrNotFound = errors.New("workqueue: not found")
	// ErrConflict is returned when another writer changed the item between the
	// read and the write, and the retries ran out.
	ErrConflict = errors.New("workqueue: concurrent update")
)

// State is a qa_work_queue.state value.
type State = common.WorkState

var transitions = map[State][]State{
	common.WorkStateQueued: {common.WorkStateRunning, common.WorkStateFailed},
	common.WorkStateRunning: {
		common.WorkStateAwaitingClarification, common.WorkStateAwaitingPlanApproval, common.WorkStateAwaitingStepsAccept,
		common.WorkStateDone, common.WorkStateKickedBack, common.WorkStateWaitingAuthor, common.WorkStateFailed,
	},
	common.WorkStateAwaitingClarification: awaitingExits,
	common.WorkStateAwaitingPlanApproval:  awaitingExits,
	common.WorkStateAwaitingStepsAccept:   awaitingExits,
}

var awaitingExits = []State{common.WorkStateRunning, common.WorkStateDone, common.WorkStateFailed}

// Allowed reports whether an item may move from one state to another.
func Allowed(from, to State) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Final reports whether no move leaves state.
func Final(state State) bool { return len(transitions[state]) == 0 }

// AwaitingState maps the reason a run parks (run.awaiting) to the awaiting
// state of its item. An approval of a plan or of a costly skill is
// awaiting_plan_approval, accepting the steps is awaiting_steps_accept and
// everything else, a clarification included, is awaiting_clarification.
func AwaitingState(reason string) State {
	switch reason {
	case "plan_approval", "costly_skill":
		return common.WorkStateAwaitingPlanApproval
	case "steps_accept":
		return common.WorkStateAwaitingStepsAccept
	default:
		return common.WorkStateAwaitingClarification
	}
}

// Item is one qa_work_queue row.
type Item struct {
	ID        string
	ProjectID string
	RunID     string
	TicketRef string
	State     State
	Reason    string
	Phase     string
	Stage     string
	UpdatedAt time.Time
}

// Store persists items. Update is a compare-and-set on the previous state so two
// workers cannot both win the same move.
type Store interface {
	// Get returns the item of a run, or ErrNotFound.
	Get(ctx context.Context, projectID, runID string) (Item, error)
	// Insert stores a new item.
	Insert(ctx context.Context, item Item) error
	// Update writes next when the stored state is still from. It returns false
	// when the state had changed.
	Update(ctx context.Context, from State, next Item) (bool, error)
}

// Queue applies the state machine to a Store.
type Queue struct {
	store Store
	clock clock.Clock
}

// New returns a Queue over store. A nil clock is the wall clock.
func New(store Store, clk clock.Clock) *Queue {
	if clk == nil {
		clk = clock.Real{}
	}
	return &Queue{store: store, clock: clk}
}

// Option adjusts one transition.
type Option func(*Item)

// WithReason records why the item moved.
func WithReason(reason string) Option { return func(i *Item) { i.Reason = reason } }

// WithStage records the stage the item is at.
func WithStage(stage common.StageID) Option { return func(i *Item) { i.Stage = string(stage) } }

// Ensure returns the item of a run and creates it in state queued when the API
// did not. phase may be empty.
func (q *Queue) Ensure(ctx context.Context, projectID, runID, ticketRef, phase string) (Item, error) {
	item, err := q.store.Get(ctx, projectID, runID)
	if err == nil {
		return item, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Item{}, err
	}
	item = Item{
		ID: ids.New(), ProjectID: projectID, RunID: runID, TicketRef: ticketRef,
		State: common.WorkStateQueued, Phase: phase, UpdatedAt: q.clock.Now().UTC(),
	}
	if err := q.store.Insert(ctx, item); err != nil {
		return Item{}, err
	}
	return item, nil
}

// Get returns the item of a run.
func (q *Queue) Get(ctx context.Context, projectID, runID string) (Item, error) {
	return q.store.Get(ctx, projectID, runID)
}

const maxAttempts = 3

// Transition moves the item of a run to state to. It returns the updated item,
// ErrNotFound for an unknown run and ErrIllegalTransition when the machine does
// not allow the move; in both cases nothing is written.
func (q *Queue) Transition(ctx context.Context, projectID, runID string, to State, opts ...Option) (Item, error) {
	if !to.Valid() {
		return Item{}, fmt.Errorf("%w: unknown state %q", ErrIllegalTransition, to)
	}
	for range maxAttempts {
		cur, err := q.store.Get(ctx, projectID, runID)
		if err != nil {
			return Item{}, err
		}
		if !Allowed(cur.State, to) {
			return Item{}, fmt.Errorf("%w: %s -> %s (run %s)", ErrIllegalTransition, cur.State, to, runID)
		}
		next := cur
		next.State = to
		next.Reason = ""
		next.UpdatedAt = q.clock.Now().UTC()
		for _, o := range opts {
			o(&next)
		}
		ok, err := q.store.Update(ctx, cur.State, next)
		if err != nil {
			return Item{}, err
		}
		if ok {
			return next, nil
		}
	}
	return Item{}, fmt.Errorf("%w: run %s", ErrConflict, runID)
}

// Touch records the stage, reason or phase of an item without moving it. It
// returns ErrIllegalTransition for an item in a final state.
func (q *Queue) Touch(ctx context.Context, projectID, runID string, opts ...Option) (Item, error) {
	for range maxAttempts {
		cur, err := q.store.Get(ctx, projectID, runID)
		if err != nil {
			return Item{}, err
		}
		if Final(cur.State) {
			return Item{}, fmt.Errorf("%w: run %s is %s", ErrIllegalTransition, runID, cur.State)
		}
		next := cur
		next.UpdatedAt = q.clock.Now().UTC()
		for _, o := range opts {
			o(&next)
		}
		ok, err := q.store.Update(ctx, cur.State, next)
		if err != nil {
			return Item{}, err
		}
		if ok {
			return next, nil
		}
	}
	return Item{}, fmt.Errorf("%w: run %s", ErrConflict, runID)
}
