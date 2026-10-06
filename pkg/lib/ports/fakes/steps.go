package fakes

import (
	"context"
	"fmt"
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Steps keeps step-set revisions in memory.
type Steps struct {
	base
	sets  map[string]*common.TestStepSet
	order []string
}

var _ ports.Steps = (*Steps)(nil)

// NewSteps returns an empty store.
func NewSteps() *Steps { return &Steps{sets: map[string]*common.TestStepSet{}} }

func cloneSet(s common.TestStepSet) common.TestStepSet {
	s.Steps = slices.Clone(s.Steps)
	return s
}

// Generate implements ports.Steps. Each step of each case becomes one step; the
// expected result of step i is the case's expected[i], or its last one.
func (f *Steps) Generate(_ context.Context, run common.Run, plan common.TestPlan, _ common.CodeBrief) (common.TestStepSet, error) {
	unlock, err := f.begin("Generate", run.ID, run.TicketRef)
	if err != nil {
		return common.TestStepSet{}, err
	}
	defer unlock()
	rev := 1
	for _, id := range f.order {
		if f.sets[id].TicketRef == run.TicketRef {
			rev++
		}
	}
	set := common.TestStepSet{
		ID: f.id(), RunID: run.ID, TicketRef: run.TicketRef, Revision: rev,
		Status: common.StepSetStatusInReview, Source: common.StepSourceAi,
	}
	for _, c := range plan.Cases {
		for i, action := range c.Steps {
			step := common.Step{
				ID:            fmt.Sprintf("%s.%d", c.ID, i+1),
				Order:         len(set.Steps) + 1,
				Preconditions: slices.Clone(c.Preconditions),
				Action:        action,
				Data:          c.Data,
				Environment:   c.Environment,
				Kind:          common.StepKindAutomated,
			}
			if len(c.ACIDs) > 0 {
				step.ACID = c.ACIDs[0]
			}
			if c.Kind == common.TestKindManual {
				step.Kind = common.StepKindManual
			}
			if n := len(c.Expected); n > 0 {
				step.Expected = c.Expected[min(i, n-1)]
			}
			set.Steps = append(set.Steps, step)
		}
	}
	f.sets[set.ID] = &set
	f.order = append(f.order, set.ID)
	return cloneSet(set), nil
}

// Diff implements ports.Steps.
func (f *Steps) Diff(_ context.Context, a, b common.TestStepSet) (common.StepsDiff, error) {
	unlock, err := f.begin("Diff", a.ID, b.ID)
	if err != nil {
		return common.StepsDiff{}, err
	}
	defer unlock()
	inA := map[string]common.Step{}
	for _, s := range a.Steps {
		inA[s.ID] = s
	}
	inB := map[string]common.Step{}
	for _, s := range b.Steps {
		inB[s.ID] = s
	}
	var d common.StepsDiff
	for _, s := range a.Steps {
		other, ok := inB[s.ID]
		switch {
		case !ok:
			d.Changes = append(d.Changes, common.StepChange{StepID: s.ID, Change: "removed"})
		case !sameStep(s, other):
			d.Changes = append(d.Changes, common.StepChange{StepID: s.ID, Change: "changed"})
		}
	}
	for _, s := range b.Steps {
		if _, ok := inA[s.ID]; !ok {
			d.Changes = append(d.Changes, common.StepChange{StepID: s.ID, Change: "added"})
		}
	}
	return d, nil
}

func sameStep(a, b common.Step) bool {
	return a.Action == b.Action && a.Expected == b.Expected && a.Data == b.Data &&
		a.Environment == b.Environment && a.Kind == b.Kind && slices.Equal(a.Preconditions, b.Preconditions)
}

// Validate implements ports.Steps.
func (f *Steps) Validate(_ context.Context, set common.TestStepSet) ([]string, error) {
	unlock, err := f.begin("Validate", set.ID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var problems []string
	if len(set.Steps) == 0 {
		problems = append(problems, "the set has no steps")
	}
	for _, s := range set.Steps {
		if s.Action == "" {
			problems = append(problems, fmt.Sprintf("step %s has no action", s.ID))
		}
		if s.Expected == "" {
			problems = append(problems, fmt.Sprintf("step %s has no expected result", s.ID))
		}
	}
	return problems, nil
}

// Accept implements ports.Steps.
func (f *Steps) Accept(_ context.Context, id, actor string) (common.TestStepSet, error) {
	unlock, err := f.begin("Accept", id, actor)
	if err != nil {
		return common.TestStepSet{}, err
	}
	defer unlock()
	set, ok := f.sets[id]
	if !ok {
		return common.TestStepSet{}, fmt.Errorf("%w: step set %s", ports.ErrNotFound, id)
	}
	for _, other := range f.sets {
		if other.TicketRef == set.TicketRef && other.Status == common.StepSetStatusAccepted {
			other.Status = common.StepSetStatusSuperseded
		}
	}
	ts := f.now()
	set.Status = common.StepSetStatusAccepted
	set.AcceptedBy = actor
	set.AcceptedAt = &ts
	return cloneSet(*set), nil
}

// AcceptedFor implements ports.Steps.
func (f *Steps) AcceptedFor(_ context.Context, ticketRef string) (common.TestStepSet, error) {
	unlock, err := f.begin("AcceptedFor", ticketRef)
	if err != nil {
		return common.TestStepSet{}, err
	}
	defer unlock()
	for _, id := range f.order {
		if s := f.sets[id]; s.TicketRef == ticketRef && s.Status == common.StepSetStatusAccepted {
			return cloneSet(*s), nil
		}
	}
	return common.TestStepSet{}, fmt.Errorf("%w: no accepted steps for %s", ports.ErrNotFound, ticketRef)
}
