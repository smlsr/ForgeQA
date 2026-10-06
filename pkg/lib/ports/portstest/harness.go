package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// HarnessSuite runs the Harness conformance cases.
func HarnessSuite(t T, newHarness func() ports.Harness) {
	t.Helper()
	task := common.HarnessTask{
		TicketMarkdown: "# ABC-1",
		AllowedPaths:   []string{"tests/**"},
		Files:          map[string]string{"tests/retry_test.go": "package tests"},
	}
	run(t, "run_returns_the_result_and_the_files_exist_in_the_session", func(t T) {
		s := scratchSession(t)
		res, err := newHarness().Run(ctx(), s, task)
		fatalIf(t, err, "Run")
		if res.Summary == "" {
			t.Errorf("the result has no summary")
		}
		if !contains(res.FilesChanged, "tests/retry_test.go") {
			t.Errorf("FilesChanged = %v, want tests/retry_test.go", res.FilesChanged)
		}
		if _, err := s.ReadFile(ctx(), "tests/retry_test.go"); err != nil {
			t.Errorf("the authored file is missing from the session: %v", err)
		}
	})
	run(t, "the_agent_leaves_a_result_json_in_the_session", func(t T) {
		s := scratchSession(t)
		_, err := newHarness().Run(ctx(), s, task)
		fatalIf(t, err, "Run")
		if _, err := s.ReadFile(ctx(), "RESULT.json"); err != nil {
			t.Errorf("RESULT.json is missing: %v", err)
		}
	})
}
