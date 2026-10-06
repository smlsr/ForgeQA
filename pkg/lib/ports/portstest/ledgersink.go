package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// LedgerSinkSuite runs the LedgerSink conformance cases.
func LedgerSinkSuite(t T, newSink func() ports.LedgerSink) {
	t.Helper()
	run(t, "append_accepts_a_model_call_entry", func(t T) {
		fatalIf(t, newSink().Append(ctx(), common.LedgerEntry{ProjectID: "01P", RunID: "01R", Kind: "model_call", Model: "qa-planner", TokensIn: 10, TokensOut: 5, CostUsdMicros: 42}), "Append")
	})
	run(t, "entry_without_a_kind_is_invalid", func(t T) {
		wantErr(t, newSink().Append(ctx(), common.LedgerEntry{ProjectID: "01P", RunID: "01R"}), ports.ErrInvalid, "Append(no kind)")
	})
	run(t, "entry_without_a_project_is_invalid", func(t T) {
		wantErr(t, newSink().Append(ctx(), common.LedgerEntry{RunID: "01R", Kind: "model_call"}), ports.ErrInvalid, "Append(no project)")
	})
}
