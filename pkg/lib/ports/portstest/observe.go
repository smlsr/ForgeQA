package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ObserveSuite runs the Observe conformance cases.
func ObserveSuite(t T, newObserve func() ports.Observe) {
	t.Helper()
	run(t, "one_observation_per_assertion_in_order", func(t T) {
		in := []common.ObserveAssertion{
			{CaseID: "TC-1", Kind: "log", Source: "datadog", Query: "service:qa-api status:error"},
			{CaseID: "TC-2", Kind: "metric", Source: "datadog", Query: "avg:qa.runs{*}"},
		}
		got, err := newObserve().Verify(ctx(), in)
		fatalIf(t, err, "Verify")
		if len(got) != 2 {
			t.Fatalf("Verify returned %d observations for 2 assertions", len(got))
		}
		for i := range in {
			if got[i].CaseID != in[i].CaseID || got[i].Kind != in[i].Kind || got[i].Source != in[i].Source || got[i].Query != in[i].Query {
				t.Errorf("observation %d = %+v, want the assertion echoed", i, got[i])
			}
		}
	})
	run(t, "no_assertions_give_no_observations", func(t T) {
		got, err := newObserve().Verify(ctx(), nil)
		fatalIf(t, err, "Verify")
		if len(got) != 0 {
			t.Errorf("Verify(nil) = %d observations", len(got))
		}
	})
}
