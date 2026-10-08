package s09execute_test

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s09execute"
)

func vitestSkill() common.SkillManifest {
	return common.SkillManifest{
		Key: "vitest-unit", Version: "1.0.0", Maturity: common.MaturityApproved, Title: "Vitest",
		Proves:        []common.TestKind{common.TestKindUnit},
		Applicability: common.SkillApplicability{CostClass: common.CostClassLow},
		Execution:     common.SkillExecution{Runner: common.RunnerVitest, Image: "ghcr.io/forge-qa/skill-node:1", Command: "npx vitest run", TimeoutMinutes: 10},
		EvidenceRules: common.EvidenceRules{Required: []string{"junit"}, Optional: []string{"coverage"}},
	}
}

const vitestFail = `<testsuites><testsuite name="web"><testcase classname="web/a.test.ts" name="AC-1 renders the list"><failure message="expected 3 rows"/></testcase></testsuite></testsuites>`
const vitestPass = `<testsuites><testsuite name="web"><testcase classname="web/a.test.ts" name="AC-1 renders the list"/></testsuite></testsuites>`

func outFile(argv []string) string {
	for _, a := range argv {
		if v, ok := strings.CutPrefix(a, "--outputFile="); ok {
			return v
		}
	}
	return ""
}

func TestS09Execute_AC3_aJUnitFileRunnerRetriesThroughItsReportFile(t *testing.T) {
	srv := newHealth(t, 200)
	cases := []common.TestCase{{ID: "c-1", ACIDs: []string{"AC-1"}, Kind: common.TestKindUnit, SkillKey: "vitest-unit", Environment: "local-compose", Path: "web/a.test.ts"}}
	e := run(t, scenario{
		cases: cases, skills: []common.SkillManifest{vitestSkill()}, envs: []common.Environment{srv.environment(false)},
		opts: s09execute.Options{Diff: diffOf("diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -0,0 +1,2 @@\n+x\n+y\n")},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			out := outFile(argv)
			if strings.Contains(out, "retry-2") {
				s.put(out, vitestPass)
				return common.ExecOutput{DurationMs: 10}, nil
			}
			s.put(out, vitestFail)
			s.put(".qa/out/coverage/lcov.info", "SF:src/a.ts\nDA:1,1\nDA:2,0\nend_of_record\n")
			return common.ExecOutput{ExitCode: 1, DurationMs: 10}, nil
		},
	})
	su := e.suite(t, "vitest-unit")
	if len(su.Tests) != 1 || len(su.Tests[0].Attempts) != 2 || su.Tests[0].Status != common.TestStatusPass || !su.Tests[0].Retried || su.Tests[0].CaseID != "c-1" {
		t.Fatalf("tests = %+v", su.Tests)
	}
	m, ok := artifact(su, "measurements")
	if !ok {
		t.Fatalf("artifacts = %v, want measurements from the lcov report", kinds(su))
	}
	var meas map[string]float64
	_ = json.Unmarshal([]byte(e.open(t, m)), &meas)
	if meas["coverageChangedPct"] != 50 {
		t.Errorf("measurements = %v", meas)
	}
	var iso []string
	for _, c := range sb.calls() {
		if strings.Contains(strings.Join(c.Argv, " "), "retry-2") {
			iso = c.Argv
		}
	}
	if got := strings.Join(iso, " "); got != "npx vitest run --reporter=junit --outputFile=.qa/out/retry-2/junit.xml -t AC-1 renders the list web/a.test.ts" {
		t.Errorf("isolated command = %q", got)
	}
}

func TestS09Execute_AC3_withoutThresholdsATestIsRetriedTwice(t *testing.T) {
	srv := newHealth(t, 200)
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			return common.ExecOutput{ExitCode: 1, Stdout: goEvents(pkgName, goTest{name: "TestService_AC1_x", status: "fail"})}, nil
		},
	})
	if n := len(e.suite(t, "gotest-unit").Tests[0].Attempts); n != s09execute.DefaultRetries+1 {
		t.Errorf("attempts = %d, want %d", n, s09execute.DefaultRetries+1)
	}
}

func TestS09Execute_AC3_aRetryThatReportsNothingIsAnErrorAttempt(t *testing.T) {
	srv := newHealth(t, 200)
	one := 1
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)}, retries: &one,
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			if argv[2] == "-json" {
				return common.ExecOutput{ExitCode: 1, Stderr: "no such package"}, nil
			}
			return common.ExecOutput{ExitCode: 1, Stdout: goEvents(pkgName, goTest{name: "TestService_AC1_x", status: "fail"})}, nil
		},
	})
	tr := e.suite(t, "gotest-unit").Tests[0]
	if len(tr.Attempts) != 2 || tr.Attempts[1].Status != common.TestStatusError || tr.Status != common.TestStatusError || tr.Retried {
		t.Errorf("test = %+v", tr)
	}
}

func TestS09Execute_AC7_failuresOfTheSandboxAndTheRunnerAreSuiteStatuses(t *testing.T) {
	srv := newHealth(t, 200)
	t.Run("unknown runner", func(t *testing.T) {
		sk := gotestSkill()
		sk.Execution.Runner = "none"
		e := run(t, scenario{cases: hosPlan()[:1], skills: []common.SkillManifest{sk}, envs: []common.Environment{srv.environment(false)}})
		if su := e.suite(t, "gotest-unit"); su.Status != common.TestStatusError || !strings.HasPrefix(su.Reason, s09execute.ReasonRunnerUnsupported) {
			t.Errorf("suite = %+v", su)
		}
	})
	t.Run("exec error", func(t *testing.T) {
		e := run(t, scenario{cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)},
			handler: func(*session, []string, common.ExecOptions) (common.ExecOutput, error) {
				return common.ExecOutput{}, errors.New("policy denied: exec go")
			}})
		su := e.suite(t, "gotest-unit")
		if su.Status != common.TestStatusError || !strings.HasPrefix(su.Reason, s09execute.ReasonRunnerFailed) || su.ClassificationHint != s09execute.HintInfra {
			t.Errorf("suite = %+v", su)
		}
	})
}

func TestS09Execute_AC7_aSandboxThatCannotStartIsAnInfraError(t *testing.T) {
	srv := newHealth(t, 200)
	failStart = errors.New("docker engine is not reachable")
	t.Cleanup(func() { failStart = nil })
	e := run(t, scenario{cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)}})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusError || !strings.HasPrefix(su.Reason, s09execute.ReasonSandboxFailed) || su.ClassificationHint != s09execute.HintInfra {
		t.Errorf("suite = %+v", su)
	}
}

func TestS09Execute_AC7_scannerRunnersReportOneResultPerCaseFromTheExitCode(t *testing.T) {
	srv := newHealth(t, 200)
	zap := common.SkillManifest{
		Key: "zap-baseline", Version: "1.0.0", Maturity: common.MaturityApproved, Title: "ZAP",
		Proves:        []common.TestKind{common.TestKindSecurity},
		Applicability: common.SkillApplicability{CostClass: common.CostClassMedium},
		Execution:     common.SkillExecution{Runner: common.RunnerZap, Image: "ghcr.io/forge-qa/skill-zap:1", TimeoutMinutes: 10},
		EvidenceRules: common.EvidenceRules{Required: []string{"report"}},
	}
	cases := []common.TestCase{{ID: "c-z", ACIDs: []string{"AC-5"}, Kind: common.TestKindSecurity, SkillKey: "zap-baseline", Environment: "local-compose"}}
	e := run(t, scenario{
		cases: cases, skills: []common.SkillManifest{zap}, envs: []common.Environment{srv.environment(false)},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			s.put(".qa/out/zap.json", `{"site":[{"alerts":[{"riskcode":"3"},{"riskcode":"1"}]}]}`)
			s.put(".qa/out/zap.html", "<html></html>")
			return common.ExecOutput{ExitCode: 2, Stderr: "WARN-NEW: 1", DurationMs: 5}, nil
		},
	})
	su := e.suite(t, "zap-baseline")
	if su.Status != common.TestStatusFail || len(su.Tests) != 1 || su.Tests[0].CaseID != "c-z" || su.Tests[0].Status != common.TestStatusFail {
		t.Fatalf("suite = %+v", su)
	}
	m, ok := artifact(su, "measurements")
	if !ok {
		t.Fatalf("artifacts = %v", kinds(su))
	}
	var meas map[string]float64
	_ = json.Unmarshal([]byte(e.open(t, m)), &meas)
	if meas["zapHigh"] != 1 {
		t.Errorf("measurements = %v, want zapHigh 1", meas)
	}
	if !strings.Contains(su.Tests[0].Attempts[0].Error, "WARN-NEW") {
		t.Errorf("error = %q", su.Tests[0].Attempts[0].Error)
	}
}

func TestS09Execute_AC7_aBrokenReportMakesTheSuiteAnError(t *testing.T) {
	srv := newHealth(t, 200)
	zap := common.SkillManifest{
		Key: "zap-baseline", Version: "1.0.0", Maturity: common.MaturityApproved, Title: "ZAP",
		Proves:        []common.TestKind{common.TestKindSecurity},
		Execution:     common.SkillExecution{Runner: common.RunnerZap, TimeoutMinutes: 10},
		EvidenceRules: common.EvidenceRules{Required: []string{"report"}},
	}
	cases := []common.TestCase{{ID: "c-z", ACIDs: []string{"AC-5"}, Kind: common.TestKindSecurity, SkillKey: "zap-baseline", Environment: "local-compose"}}
	e := run(t, scenario{
		cases: cases, skills: []common.SkillManifest{zap}, envs: []common.Environment{srv.environment(false)},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			s.put(".qa/out/zap.json", `{"site": [`)
			return common.ExecOutput{}, nil
		},
	})
	if su := e.suite(t, "zap-baseline"); su.Status != common.TestStatusError || !strings.HasPrefix(su.Reason, s09execute.ReasonMeasurementsInvalid) {
		t.Errorf("suite = %+v", su)
	}
}

func TestS09Execute_AC7_suitesRunConcurrentlyWithinTheirLimits(t *testing.T) {
	srv := newHealth(t, 200)
	envs := []common.Environment{srv.environment(false), {Name: "ci", BaseURL: srv.URL}}
	var cur, peak atomic.Int32
	var mu sync.Mutex
	perSkill := map[string]int32{}
	peakPerSkill := map[string]int32{}
	h := func(s *session, argv []string, o common.ExecOptions) (common.ExecOutput, error) {
		n := cur.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		mu.Lock()
		perSkill[argv[0]]++
		if perSkill[argv[0]] > peakPerSkill[argv[0]] {
			peakPerSkill[argv[0]] = perSkill[argv[0]]
		}
		mu.Unlock()
		time.Sleep(40 * time.Millisecond)
		mu.Lock()
		perSkill[argv[0]]--
		mu.Unlock()
		cur.Add(-1)
		return defaultHandler(s, argv, o)
	}
	cases := []common.TestCase{
		testCase("c-1", "AC-1", "gotest-unit", common.TestKindUnit),
		testCase("c-2", "AC-2", "observability-logs-metrics", common.TestKindObservability),
		{ID: "c-3", ACIDs: []string{"AC-3"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Environment: "ci"},
	}
	e := run(t, scenario{cases: cases, skills: []common.SkillManifest{gotestSkill(), observabilitySkill()}, envs: envs, handler: h, opts: s09execute.Options{Concurrency: 3}})
	if peak.Load() < 2 {
		t.Errorf("peak concurrency = %d, want suites of different skills to overlap", peak.Load())
	}
	if peakPerSkill["go"] > 1 {
		t.Errorf("gotest-unit has parallelism 1 but %d suites overlapped", peakPerSkill["go"])
	}
	if len(e.result.Suites) != 3 || e.result.Suites[0].SkillKey != "gotest-unit" || e.result.Suites[1].SkillKey != "observability-logs-metrics" || e.result.Suites[2].Environment != "ci" {
		t.Errorf("results must keep matrix order: %+v", e.result.Suites)
	}
}

func TestS09Execute_AC7_afterProbeRunsAfterTheTestsAndIsRecorded(t *testing.T) {
	srv := newHealth(t, 200)
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)},
		handler: func(s *session, argv []string, o common.ExecOptions) (common.ExecOutput, error) {
			srv.code.Store(500)
			return defaultHandler(s, argv, o)
		},
	})
	p := e.result.EnvProbes
	if len(p) != 2 || p[0].Phase != "before" || !p[0].OK || p[1].Phase != "after" || p[1].OK {
		t.Errorf("probes = %+v, want a healthy before and a failed after", p)
	}
	if su := e.suite(t, "gotest-unit"); su.Status != common.TestStatusPass {
		t.Errorf("the tests ran before the environment died: %s", su.Status)
	}
}
