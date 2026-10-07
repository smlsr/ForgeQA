package verdict_test

import (
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

var thresholds = common.Thresholds{
	CoverageChangedPct: 80, MutationScore: 60, AssertionDensityLines: 12, Retries: 2,
	APIBreaking: common.APIBreakingPolicyBlock, FlakeScoreRisk: 0.2,
	Voice: common.VoiceThresholds{WERMax: 0.15, JudgeMin: 4},
}

func failingTest(name string) common.TestResult {
	return common.TestResult{ID: name, Name: name, Status: common.TestStatusFail}
}

// AC-1: the rules alone place every environment, infra and flaky fixture, and
// claim nothing that is product or test_defect.
func TestClassify_AC1_rulesCoverEveryEnvironmentInfraAndFlakyFixture(t *testing.T) {
	deterministic := 0
	for _, fx := range loadFailureFixtures(t) {
		got, ok := verdict.Classify(verdict.Failure{Test: failingTest(fx.Name), Log: fx.Log}, thresholds)
		switch fx.Golden {
		case common.ClassEnvironment, common.ClassInfra, common.ClassFlaky:
			deterministic++
			if !ok || got.Class != fx.Golden {
				t.Errorf("%s: rules gave %q (ok=%v, reason %q), want %q", fx.Name, got.Class, ok, got.Reason, fx.Golden)
			}
			if got.Source != verdict.SourceRule || got.Reason == "" {
				t.Errorf("%s: source %q reason %q, want a named rule", fx.Name, got.Source, got.Reason)
			}
		default:
			if ok {
				t.Errorf("%s: rules claimed %q (%s); product and test_defect belong to the analyst", fx.Name, got.Class, got.Reason)
			}
		}
	}
	if deterministic != 11 {
		t.Fatalf("deterministic fixtures = %d, want 11 (4 environment, 4 flaky, 3 infra)", deterministic)
	}
}

func TestClassify_rulesUseAttemptsAndProbes(t *testing.T) {
	passAfterFail := common.TestResult{ID: "T", Status: common.TestStatusPass, Attempts: []common.Attempt{
		{N: 1, Status: common.TestStatusFail, Error: "boom"}, {N: 2, Status: common.TestStatusPass},
	}}
	tests := []struct {
		name string
		f    verdict.Failure
		want common.Classification
		ok   bool
	}{
		{"fail then pass attempt", verdict.Failure{Test: passAfterFail}, common.ClassFlaky, true},
		{"probe failed", verdict.Failure{Test: failingTest("T"), Log: "expected 1 got 2", EnvProbeFailed: true}, common.ClassEnvironment, true},
		{"infra beats environment", verdict.Failure{Test: failingTest("T"), Log: "connection refused\nexited with code 137"}, common.ClassInfra, true},
		{"score above risk with disagreeing attempts", verdict.Failure{
			Test: common.TestResult{ID: "T", Status: common.TestStatusFail, Attempts: []common.Attempt{
				{N: 1, Status: common.TestStatusFail, Error: "a"}, {N: 2, Status: common.TestStatusFail, Error: "b"}}},
			FlakeScore: 0.5, Log: "assert 1 == 2"}, common.ClassFlaky, true},
		{"score above risk but deterministic failure", verdict.Failure{Test: failingTest("T"), FlakeScore: 0.5, Log: "assert 1 == 2"}, "", false},
		{"score at the risk threshold is not flaky", verdict.Failure{Test: failingTest("T"), Log: "non-deterministic\nflakeScore 0.2"}, "", false},
		{"plain assertion", verdict.Failure{Test: failingTest("T"), Log: "Have: 1 Expected: 2"}, "", false},
	}
	for _, tc := range tests {
		got, ok := verdict.Classify(tc.f, thresholds)
		if ok != tc.ok || got.Class != tc.want {
			t.Errorf("%s: got %q ok=%v, want %q ok=%v (%s)", tc.name, got.Class, ok, tc.want, tc.ok, got.Reason)
		}
	}
}

func TestProblem(t *testing.T) {
	flip := common.TestResult{Status: common.TestStatusPass, Attempts: []common.Attempt{{Status: common.TestStatusFail}, {Status: common.TestStatusPass}}}
	clean := common.TestResult{Status: common.TestStatusPass, Attempts: []common.Attempt{{Status: common.TestStatusPass}}}
	for _, tc := range []struct {
		name string
		t    common.TestResult
		want bool
	}{
		{"fail", failingTest("a"), true},
		{"error", common.TestResult{Status: common.TestStatusError}, true},
		{"flip", flip, true},
		{"clean pass", clean, false},
		{"skipped", common.TestResult{Status: common.TestStatusSkipped}, false},
	} {
		if got := verdict.Problem(tc.t); got != tc.want {
			t.Errorf("%s: Problem = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCounts(t *testing.T) {
	got := verdict.Counts(map[string]verdict.Classified{
		"a": {Class: common.ClassProduct}, "b": {Class: common.ClassFlaky}, "c": {Class: common.ClassFlaky},
	})
	if got["product"] != 1 || got["flaky"] != 2 || len(got) != 2 {
		t.Fatalf("Counts = %v", got)
	}
	if verdict.Counts(nil) != nil {
		t.Fatal("no failures must give no map")
	}
}
