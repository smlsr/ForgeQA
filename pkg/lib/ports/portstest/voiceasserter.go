package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// VoiceAsserterSuite runs the VoiceAsserter conformance cases.
func VoiceAsserterSuite(t T, newAsserter func() ports.VoiceAsserter) {
	t.Helper()
	call := common.TwowayRunResult{TransactionID: "tx-1", Artifacts: map[string]string{"TRANSCRIPT": "out/tx-1_transcript.json"}}
	scenario := common.VoiceScenario{ID: "01SCN", Name: "greeting"}
	run(t, "wer_is_a_non_negative_rate", func(t T) {
		got, err := newAsserter().Assert(ctx(), call, scenario)
		fatalIf(t, err, "Assert")
		if got.WER < 0 {
			t.Errorf("WER = %v", got.WER)
		}
	})
	run(t, "a_call_without_a_transaction_id_is_invalid", func(t T) {
		_, err := newAsserter().Assert(ctx(), common.TwowayRunResult{}, scenario)
		wantErr(t, err, ports.ErrInvalid, "Assert(no transaction)")
	})
}
