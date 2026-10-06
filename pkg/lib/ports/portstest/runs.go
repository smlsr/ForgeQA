package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// RunsSuite runs the Runs conformance cases.
func RunsSuite(t T, newRuns func() ports.Runs) {
	t.Helper()
	const project = "01PROJ"
	req := common.RunRequest{TicketRef: "ABC-1", Trigger: common.TriggerManual, Mode: common.RunModeFresh, Caller: common.CallerServer, IdempotencyKey: "key-1"}
	run(t, "start_numbers_the_first_pass_and_records_the_project_and_ticket", func(t T) {
		r, err := newRuns().Start(ctx(), project, req)
		fatalIf(t, err, "Start")
		if r.ID == "" || r.Pass != 1 || r.ProjectID != project || r.TicketRef != "ABC-1" {
			t.Errorf("Start = %+v", r)
		}
	})
	run(t, "a_second_start_on_a_locked_ticket_is_refused", func(t T) {
		rs := newRuns()
		_, err := rs.Start(ctx(), project, req)
		fatalIf(t, err, "Start #1")
		other := req
		other.IdempotencyKey = "key-2"
		_, err = rs.Start(ctx(), project, other)
		wantErr(t, err, ports.ErrLocked, "Start #2")
	})
	run(t, "idempotency_same_key_and_body_return_the_same_run", func(t T) {
		rs := newRuns()
		a, err := rs.Start(ctx(), project, req)
		fatalIf(t, err, "Start #1")
		b, err := rs.Start(ctx(), project, req)
		fatalIf(t, err, "Start #2")
		if a.ID != b.ID {
			t.Errorf("idempotency: the same key and body produced runs %q and %q", a.ID, b.ID)
		}
	})
	run(t, "idempotency_same_key_with_a_different_body_conflicts", func(t T) {
		rs := newRuns()
		_, err := rs.Start(ctx(), project, req)
		fatalIf(t, err, "Start #1")
		changed := req
		changed.Mode = common.RunModeRetest
		_, err = rs.Start(ctx(), project, changed)
		wantErr(t, err, ports.ErrConflict, "Start(changed body)")
	})
	run(t, "history_lists_the_runs_of_a_ticket", func(t T) {
		rs := newRuns()
		r, err := rs.Start(ctx(), project, req)
		fatalIf(t, err, "Start")
		h, err := rs.History(ctx(), project, "ABC-1")
		fatalIf(t, err, "History")
		if len(h) != 1 || h[0].ID != r.ID {
			t.Errorf("History = %+v, want the one run %s", h, r.ID)
		}
		none, err := rs.History(ctx(), project, "ZZZ-9")
		fatalIf(t, err, "History(other)")
		if len(none) != 0 {
			t.Errorf("History(other ticket) = %d runs", len(none))
		}
	})
	run(t, "resume_of_an_unknown_run_is_not_found_and_of_a_running_run_conflicts", func(t T) {
		rs := newRuns()
		_, err := rs.Resume(ctx(), "01NONE", common.StageS07)
		wantErr(t, err, ports.ErrNotFound, "Resume(unknown)")
		r, err := rs.Start(ctx(), project, req)
		fatalIf(t, err, "Start")
		_, err = rs.Resume(ctx(), r.ID, common.StageS07)
		wantErr(t, err, ports.ErrConflict, "Resume(not awaiting)")
	})
}
