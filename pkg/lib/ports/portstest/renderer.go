package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// RendererSuite runs the Renderer conformance cases. kinds are renderings the
// implementation supports; each must be deterministic and non-empty.
func RendererSuite(t T, newRenderer func() ports.Renderer, kinds ...string) {
	t.Helper()
	bundle := common.RunBundle{
		Index:   common.Bundle{RunID: "01RUN", TicketRef: "ABC-1", Pass: 1, Overall: common.OverallPass},
		Verdict: &common.Verdict{RunID: "01RUN", TicketRef: "ABC-1", Pass: 1, Overall: common.OverallPass},
	}
	run(t, "an_unknown_kind_is_invalid", func(t T) {
		_, err := newRenderer().Render(ctx(), bundle, "no-such-kind")
		wantErr(t, err, ports.ErrInvalid, "Render(unknown kind)")
	})
	run(t, "an_empty_kind_is_invalid", func(t T) {
		_, err := newRenderer().Render(ctx(), bundle, "")
		wantErr(t, err, ports.ErrInvalid, "Render(\"\")")
	})
	for _, kind := range kinds {
		kind := kind
		run(t, "kind_"+kind+"_is_deterministic_and_names_the_ticket", func(t T) {
			r := newRenderer()
			a, err := r.Render(ctx(), bundle, kind)
			fatalIf(t, err, "Render #1")
			b, err := r.Render(ctx(), bundle, kind)
			fatalIf(t, err, "Render #2")
			if a == "" || a != b {
				t.Errorf("Render(%s) is empty or differs between calls", kind)
			}
			if !containsText(a, "ABC-1") {
				t.Errorf("Render(%s) does not name the ticket", kind)
			}
		})
	}
}
