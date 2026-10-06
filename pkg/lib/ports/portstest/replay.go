package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ReplaySuite runs the Replay conformance cases.
func ReplaySuite(t T, newReplay func() ports.Replay) {
	t.Helper()
	run(t, "the_page_names_the_call_and_is_deterministic", func(t T) {
		call := common.TwowayRunResult{TransactionID: "tx-1", ServerCID: "srv-9", ClientCID: "cli-9"}
		r := newReplay()
		a, err := r.Render(ctx(), call)
		fatalIf(t, err, "Render #1")
		b, err := r.Render(ctx(), call)
		fatalIf(t, err, "Render #2")
		if a != b || !containsText(a, "tx-1") {
			t.Errorf("the replay page is not deterministic or does not name the transaction")
		}
	})
	run(t, "a_call_without_a_transaction_id_is_invalid", func(t T) {
		_, err := newReplay().Render(ctx(), common.TwowayRunResult{})
		wantErr(t, err, ports.ErrInvalid, "Render(no transaction)")
	})
}
