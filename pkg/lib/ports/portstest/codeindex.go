package portstest

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"

// CodeIndexSuite runs the CodeIndex conformance cases.
func CodeIndexSuite(t T, newIndex func() ports.CodeIndex) {
	t.Helper()
	run(t, "a_negative_depth_is_invalid", func(t T) {
		_, err := newIndex().Impact(ctx(), []string{"pkg/log/log.go"}, -1)
		wantErr(t, err, ports.ErrInvalid, "Impact(depth -1)")
	})
	run(t, "an_unknown_seed_has_no_impact_and_no_error", func(t T) {
		got, err := newIndex().Impact(ctx(), []string{"no/such/file.go"}, 2)
		fatalIf(t, err, "Impact")
		if len(got.Files) != 0 && len(got.Symbols) != 0 {
			t.Errorf("Impact of an unknown seed = %+v", got)
		}
	})
	run(t, "references_of_an_unknown_symbol_are_empty", func(t T) {
		got, err := newIndex().References(ctx(), "NoSuchSymbol")
		fatalIf(t, err, "References")
		if len(got) != 0 {
			t.Errorf("References = %v", got)
		}
	})
	run(t, "symbols_of_a_ref_do_not_fail", func(t T) {
		_, err := newIndex().Symbols(ctx(), "main")
		fatalIf(t, err, "Symbols")
	})
}
