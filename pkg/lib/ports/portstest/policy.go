package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// PolicySuite runs the Policy conformance cases: deny by default and never write under .git.
func PolicySuite(t T, newPolicy func() ports.Policy) {
	t.Helper()
	run(t, "unknown_kind_is_denied", func(t T) {
		d, err := newPolicy().Evaluate(ctx(), common.PolicyInput{Kind: "teleport"})
		fatalIf(t, err, "Evaluate")
		if d.Allow {
			t.Errorf("an unknown kind was allowed")
		}
	})
	run(t, "empty_input_is_denied", func(t T) {
		d, err := newPolicy().Evaluate(ctx(), common.PolicyInput{})
		fatalIf(t, err, "Evaluate")
		if d.Allow {
			t.Errorf("empty input was allowed")
		}
	})
	run(t, "write_under_dot_git_is_always_denied", func(t T) {
		d, err := newPolicy().Evaluate(ctx(), common.PolicyInput{Kind: "write", Path: ".git/config", RealPath: ".git/config"})
		fatalIf(t, err, "Evaluate")
		if d.Allow || len(d.Reasons) == 0 {
			t.Errorf("write to .git/config: allow=%v reasons=%v, want a denial with a reason", d.Allow, d.Reasons)
		}
	})
	run(t, "denial_carries_a_reason", func(t T) {
		d, err := newPolicy().Evaluate(ctx(), common.PolicyInput{Kind: "delete", Path: "tests/a_test.go", RealPath: "tests/a_test.go"})
		fatalIf(t, err, "Evaluate")
		if d.Allow {
			t.Errorf("deleting a test file was allowed")
		}
		if len(d.Reasons) == 0 {
			t.Errorf("a denial has no reason")
		}
	})
}
