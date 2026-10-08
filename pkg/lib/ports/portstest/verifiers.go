package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// VerifiersSuite runs the Verifiers conformance cases.
func VerifiersSuite(t T, newVerifiers func() ports.Verifiers) {
	t.Helper()
	run(t, "load_of_a_missing_manifest_is_not_found", func(t T) {
		_, err := newVerifiers().Load(ctx(), "tests/tools/none/verifier.json")
		wantErr(t, err, ports.ErrNotFound, "Load(missing)")
	})
	run(t, "run_without_a_name_is_invalid", func(t T) {
		_, err := newVerifiers().Run(ctx(), scratchSession(t), common.VerifierManifest{Command: "true"}, nil)
		wantErr(t, err, ports.ErrInvalid, "Run(no name)")
	})
	run(t, "run_returns_a_suite_result", func(t T) {
		r, err := newVerifiers().Run(ctx(), scratchSession(t), common.VerifierManifest{Name: "ledger-check", Command: "true", Approved: true}, map[string]string{"input": "x"})
		fatalIf(t, err, "Run")
		if r.Status == "" {
			t.Errorf("the suite result has no status")
		}
	})
}
