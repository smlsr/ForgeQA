package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ManualQueueSuite runs the ManualQueue conformance cases, which include
// acceptance query Q6: a FAIL verdict never enters the manual queue.
func ManualQueueSuite(t T, newQueue func() ports.ManualQueue) {
	t.Helper()
	verdict := func(runID string, o common.Overall) common.Verdict {
		return common.Verdict{RunID: runID, ProjectID: "01PROJ", TicketRef: "ABC-1", Pass: 1, Overall: o}
	}
	run(t, "a_fail_verdict_never_enters_the_queue", func(t T) {
		_, err := newQueue().Enqueue(ctx(), verdict("01RUNFAIL", common.OverallFail))
		wantErr(t, err, ports.ErrNotQueueable, "Enqueue(FAIL)")
	})
	run(t, "pass_and_risk_verdicts_are_queued_with_an_id", func(t T) {
		q := newQueue()
		for _, o := range []common.Overall{common.OverallPass, common.OverallRisk} {
			id, err := q.Enqueue(ctx(), verdict("01RUN"+string(o), o))
			fatalIf(t, err, "Enqueue("+string(o)+")")
			if id == "" {
				t.Errorf("Enqueue(%s) returned no id", o)
			}
		}
	})
	run(t, "verdicts_that_are_not_final_are_not_queueable", func(t T) {
		q := newQueue()
		for _, o := range []common.Overall{common.OverallRunning, common.OverallKickedBack} {
			_, err := q.Enqueue(ctx(), verdict("01RUN"+string(o), o))
			wantErr(t, err, ports.ErrNotQueueable, "Enqueue("+string(o)+")")
		}
	})
}
