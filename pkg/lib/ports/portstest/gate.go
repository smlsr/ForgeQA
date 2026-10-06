package portstest

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"

// GateSuite runs the Gate conformance cases.
func GateSuite(t T, newGate func() ports.Gate) {
	t.Helper()
	run(t, "a_complete_ticket_passes", func(t T) {
		r, err := newGate().Structural(ctx(), sampleTicket(), "default")
		fatalIf(t, err, "Structural")
		if !r.Passed || len(r.Missing) != 0 {
			t.Errorf("complete ticket: passed=%v missing=%+v", r.Passed, r.Missing)
		}
	})
	run(t, "a_ticket_without_acceptance_criteria_fails_and_says_what_is_missing", func(t T) {
		tk := sampleTicket()
		tk.AcceptanceCriteria = nil
		r, err := newGate().Structural(ctx(), tk, "default")
		fatalIf(t, err, "Structural")
		if r.Passed || len(r.Missing) == 0 {
			t.Errorf("ticket without ACs: passed=%v missing=%+v", r.Passed, r.Missing)
		}
	})
	run(t, "score_stays_between_zero_and_one", func(t T) {
		r, err := newGate().Structural(ctx(), sampleTicket(), "default")
		fatalIf(t, err, "Structural")
		if r.Score < 0 || r.Score > 1 {
			t.Errorf("Score = %v", r.Score)
		}
	})
}
