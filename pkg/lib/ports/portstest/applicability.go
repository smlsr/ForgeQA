package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ApplicabilitySuite runs the Applicability conformance cases, which include
// acceptance query Q8: a ticket that touches no UI and no voice surface never
// makes a browser or SIP test applicable.
func ApplicabilitySuite(t T, newApplicability func() ports.Applicability) {
	t.Helper()
	decide := func(t T, impact common.ImpactSet) []common.ApplicabilityDecision {
		t.Helper()
		got, err := newApplicability().Decide(ctx(), sampleRun(), impact, sampleTicket(), common.ProjectConfig{})
		fatalIf(t, err, "Decide")
		return got
	}
	run(t, "every_decision_records_its_reason", func(t T) {
		got := decide(t, common.ImpactSet{Files: []string{"pkg/log/log.go"}})
		if len(got) == 0 {
			t.Fatalf("Decide returned no decisions")
		}
		for _, d := range got {
			if d.Reason == "" {
				t.Errorf("decision for %s has no reason", d.Kind)
			}
		}
	})
	run(t, "a_logger_only_change_loads_no_browser_and_no_sip", func(t T) {
		for _, d := range decide(t, common.ImpactSet{Files: []string{"pkg/log/log.go"}}) {
			if d.Applicable && (d.Kind == common.TestKindUi || d.Kind == common.TestKindVoice || d.Kind == common.TestKindVisual) {
				t.Errorf("%s is applicable to a logger-only change", d.Kind)
			}
		}
	})
	run(t, "voice_is_opt_in", func(t T) {
		for _, d := range decide(t, common.ImpactSet{Files: []string{"pkg/log/log.go"}, APIOperations: []common.APIOperationChange{{Method: "GET", Path: "/v1/runs"}}}) {
			if d.Kind == common.TestKindVoice && d.Applicable {
				t.Errorf("voice applies without a voice surface in the impact set")
			}
		}
	})
}
