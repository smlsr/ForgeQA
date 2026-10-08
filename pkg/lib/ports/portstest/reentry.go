package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ReentrySuite runs the Reentry conformance cases.
func ReentrySuite(t T, newReentry func() ports.Reentry) {
	t.Helper()
	run(t, "the_request_names_the_ticket_a_valid_mode_and_the_ref", func(t T) {
		ref := common.RunRef{Branch: "feature/x", Commit: "abc123"}
		got, err := newReentry().Resolve(ctx(), "01PROJ", "ABC-1", ref)
		fatalIf(t, err, "Resolve")
		if got.TicketRef != "ABC-1" || !got.Mode.Valid() || got.Ref == nil || got.Ref.Commit != "abc123" {
			t.Errorf("Resolve = %+v", got)
		}
	})
	run(t, "an_empty_ticket_is_invalid", func(t T) {
		_, err := newReentry().Resolve(ctx(), "01PROJ", "", common.RunRef{})
		wantErr(t, err, ports.ErrInvalid, "Resolve(no ticket)")
	})
}
