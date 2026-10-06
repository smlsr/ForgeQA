package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func samplePlan() common.TestPlan {
	return common.TestPlan{Cases: []common.TestCase{sampleCase()}}
}

// StepsSuite runs the Steps conformance cases.
func StepsSuite(t T, newSteps func() ports.Steps) {
	t.Helper()
	generate := func(t T, s ports.Steps) common.TestStepSet {
		t.Helper()
		set, err := s.Generate(ctx(), sampleRun(), samplePlan(), common.CodeBrief{})
		fatalIf(t, err, "Generate")
		return set
	}
	run(t, "generate_makes_revision_one_in_review_with_a_step_per_case_step", func(t T) {
		set := generate(t, newSteps())
		if set.ID == "" || set.Revision != 1 || set.Status != common.StepSetStatusInReview || set.TicketRef != "ABC-1" || len(set.Steps) != 2 {
			t.Errorf("Generate = id %q rev %d status %q ticket %q steps %d", set.ID, set.Revision, set.Status, set.TicketRef, len(set.Steps))
		}
	})
	run(t, "validate_flags_a_step_without_an_expected_result", func(t T) {
		s := newSteps()
		set := generate(t, s)
		good, err := s.Validate(ctx(), set)
		fatalIf(t, err, "Validate")
		if len(good) != 0 {
			t.Errorf("a generated set has problems: %v", good)
		}
		set.Steps[0].Expected = ""
		bad, err := s.Validate(ctx(), set)
		fatalIf(t, err, "Validate bad")
		if len(bad) == 0 {
			t.Errorf("a step without an expected result passed validation")
		}
	})
	run(t, "diff_lists_a_changed_step", func(t T) {
		s := newSteps()
		a := generate(t, s)
		b := a
		b.Steps = append([]common.Step(nil), a.Steps...)
		b.Steps[0].Action = "post a different event"
		d, err := s.Diff(ctx(), a, b)
		fatalIf(t, err, "Diff")
		if len(d.Changes) != 1 || d.Changes[0].Change != "changed" || d.Changes[0].StepID != a.Steps[0].ID {
			t.Errorf("Diff = %+v, want one changed step %s", d.Changes, a.Steps[0].ID)
		}
		same, err := s.Diff(ctx(), a, a)
		fatalIf(t, err, "Diff same")
		if len(same.Changes) != 0 {
			t.Errorf("Diff of a set with itself = %+v", same.Changes)
		}
	})
	run(t, "accept_records_the_actor_and_accepted_for_returns_it", func(t T) {
		s := newSteps()
		set := generate(t, s)
		_, err := s.AcceptedFor(ctx(), "ABC-1")
		wantErr(t, err, ports.ErrNotFound, "AcceptedFor before Accept")
		acc, err := s.Accept(ctx(), set.ID, "alice")
		fatalIf(t, err, "Accept")
		if acc.Status != common.StepSetStatusAccepted || acc.AcceptedBy != "alice" {
			t.Errorf("Accept = status %q by %q", acc.Status, acc.AcceptedBy)
		}
		got, err := s.AcceptedFor(ctx(), "ABC-1")
		fatalIf(t, err, "AcceptedFor")
		if got.ID != set.ID {
			t.Errorf("AcceptedFor = %q, want %q", got.ID, set.ID)
		}
	})
	run(t, "accept_an_unknown_set_is_not_found", func(t T) {
		_, err := newSteps().Accept(ctx(), "01NONE", "alice")
		wantErr(t, err, ports.ErrNotFound, "Accept(unknown)")
	})
}
