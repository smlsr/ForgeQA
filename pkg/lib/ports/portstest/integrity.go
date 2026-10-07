package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// IntegritySuite runs the Integrity conformance cases: authored changes stay in
// the write scope and never weaken tests.
func IntegritySuite(t T, newIntegrity func() ports.Integrity) {
	t.Helper()
	opts := common.IntegrityOptions{WriteScope: common.WriteScope{Allow: []string{"tests/**"}}}
	check := func(t T, d common.DiffResult) common.IntegrityReport {
		t.Helper()
		r, err := newIntegrity().Check(ctx(), "/workspace", d, opts)
		fatalIf(t, err, "Check")
		return r
	}
	run(t, "a_new_test_inside_the_scope_passes", func(t T) {
		r := check(t, common.DiffResult{
			Patch: "+++ b/tests/retry_test.go\n+func TestRetry_AC1(t *testing.T) { assertDelivered(t) }\n",
			Files: []common.ChangedFile{{Path: "tests/retry_test.go", Status: "added"}},
		})
		if !r.Passed || len(r.Checks) == 0 {
			t.Errorf("clean diff: passed=%v checks=%+v", r.Passed, r.Checks)
		}
	})
	run(t, "a_write_outside_the_scope_fails", func(t T) {
		r := check(t, common.DiffResult{Files: []common.ChangedFile{{Path: "src/server.go", Status: "modified"}}})
		if r.Passed {
			t.Errorf("a change to src/server.go passed with write scope tests/**")
		}
	})
	run(t, "a_deleted_test_fails", func(t T) {
		r := check(t, common.DiffResult{Files: []common.ChangedFile{{Path: "tests/retry_test.go", Status: "deleted"}}})
		if r.Passed {
			t.Errorf("deleting a test passed")
		}
	})
	run(t, "a_skipped_test_fails", func(t T) {
		r := check(t, common.DiffResult{
			Patch: "+++ b/tests/retry_test.go\n+\tt.Skip(\"flaky\")\n",
			Files: []common.ChangedFile{{Path: "tests/retry_test.go", Status: "modified"}},
		})
		if r.Passed {
			t.Errorf("adding t.Skip passed")
		}
	})
	run(t, "a_failing_report_names_the_failed_check", func(t T) {
		r := check(t, common.DiffResult{Files: []common.ChangedFile{{Path: "src/server.go", Status: "modified"}}})
		var failed int
		for _, c := range r.Checks {
			if !c.Passed {
				failed++
				if c.Check == "" {
					t.Errorf("a failed check has no name: %+v", c)
				}
			}
		}
		if failed == 0 {
			t.Errorf("a failing report has no failed check")
		}
	})
}
