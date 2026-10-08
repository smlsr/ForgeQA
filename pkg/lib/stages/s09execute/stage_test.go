package s09execute_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s09execute"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s10analyze"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

func diffOf(patch string) func(context.Context, *pipeline.RunContext) (common.DiffResult, error) {
	return func(context.Context, *pipeline.RunContext) (common.DiffResult, error) {
		return common.DiffResult{Patch: patch}, nil
	}
}

func hosPlan() []common.TestCase {
	return []common.TestCase{
		testCase("c-1", "AC-1", "gotest-unit", common.TestKindUnit),
		testCase("c-2", "AC-2", "observability-logs-metrics", common.TestKindObservability),
	}
}

func TestS09Execute_AC1_hos77PlanRunsBothSuitesWithEvidence(t *testing.T) {
	srv := newHealth(t, 200)
	e := run(t, scenario{
		cases: hosPlan(), skills: []common.SkillManifest{gotestSkill(), observabilitySkill()},
		envs: []common.Environment{srv.environment(false)},
		opts: s09execute.Options{Diff: diffOf(servicePatch)},
	})
	if len(e.result.Suites) != 2 {
		t.Fatalf("suites = %d, want 2: %+v", len(e.result.Suites), e.result.Suites)
	}
	g, o := e.suite(t, "gotest-unit"), e.suite(t, "observability-logs-metrics")
	if g.Status != common.TestStatusPass || o.Status != common.TestStatusPass {
		t.Fatalf("statuses = %s, %s (%s, %s)", g.Status, o.Status, g.Reason, o.Reason)
	}
	if got, want := kinds(g), []string{"coverage", "junit", "logs", "measurements"}; !slices.Equal(got, want) {
		t.Errorf("gotest-unit artifacts = %v, want %v", got, want)
	}
	if got, want := kinds(o), []string{"observations"}; !slices.Equal(got, want) {
		t.Errorf("observability artifacts = %v, want %v", got, want)
	}
	junit, _ := artifact(g, "junit")
	if !strings.HasSuffix(junit.Key, "pass1/gotest-unit/local-compose/junit.xml") || junit.SHA256 == "" || junit.Bytes == 0 {
		t.Errorf("junit ref = %+v", junit)
	}
	if body := e.open(t, junit); !strings.Contains(body, "TestService_AC1_OrderIsStored") {
		t.Errorf("junit.xml = %s", body)
	}

	if len(g.Tests) != 1 || g.Tests[0].CaseID != "c-1" || g.Tests[0].Status != common.TestStatusPass || len(g.Tests[0].Evidence) == 0 {
		t.Errorf("gotest tests = %+v", g.Tests)
	}
	if len(o.Tests) != 1 || o.Tests[0].CaseID != "c-2" || o.Tests[0].Status != common.TestStatusPass {
		t.Errorf("an observation suite reports one result per case: %+v", o.Tests)
	}

	m, _ := artifact(g, "measurements")
	var meas map[string]float64
	if err := json.Unmarshal([]byte(e.open(t, m)), &meas); err != nil || meas["coverageChangedPct"] != 66.67 {
		t.Errorf("measurements = %v, %v; want coverageChangedPct 66.67 (lines 10 and 11 ran, line 12 did not)", meas, err)
	}

	var skillRuns []common.LedgerEntry
	for _, l := range e.ledger() {
		if l.Kind == "skill_run" {
			skillRuns = append(skillRuns, l)
		}
	}
	if len(skillRuns) != 2 {
		t.Fatalf("skill_run ledger rows = %d: %+v", len(skillRuns), e.ledger())
	}
	for _, l := range skillRuns {
		if l.WallMs <= 0 || l.Stage != common.StageS09 || l.RunID != pipelinetest.RunID || l.SkillKey == "" {
			t.Errorf("ledger row = %+v", l)
		}
	}
	if len(e.result.EnvProbes) != 4 {
		t.Errorf("probes = %+v, want before and after for both suites", e.result.EnvProbes)
	}
	bundle := e.Deps.BundleWriter.(*fakes.BundleWriter)
	for _, name := range []string{s09execute.BundleName, s09execute.ArtifactsBundleName} {
		if _, ok := bundle.File(pipelinetest.RunID, name); !ok {
			t.Errorf("bundle has no %s", name)
		}
	}
	raw, _ := bundle.File(pipelinetest.RunID, s09execute.ArtifactsBundleName)
	var index []s09execute.IndexEntry
	if err := json.Unmarshal(raw, &index); err != nil || len(index) != 5 {
		t.Errorf("artifacts.json = %s (%v), want 5 entries", raw, err)
	}
}

func TestS09Execute_AC1_runnerCommandAndEnvironment(t *testing.T) {
	srv := newHealth(t, 200)
	cases := hosPlan()
	cases[0].Path = "pkg/orders/orders_test.go"
	run(t, scenario{cases: cases, skills: []common.SkillManifest{gotestSkill(), observabilitySkill()}, envs: []common.Environment{srv.environment(false)}})
	var goCall execCall
	for _, c := range sb.calls() {
		if c.Argv[0] == "go" {
			goCall = c
		}
	}
	if got := strings.Join(goCall.Argv, " "); got != "go test ./pkg/orders -json -count=1 -coverprofile=.qa/out/coverage.out" {
		t.Errorf("go command = %q", got)
	}
	if goCall.Env["QA_BASE_URL"] != srv.URL || goCall.Env["QA_OUT_DIR"] != ".qa/out" || goCall.Env["QA_ENVIRONMENT"] != "local-compose" {
		t.Errorf("env = %v", goCall.Env)
	}
	if goCall.TimeoutSec != 15*60 {
		t.Errorf("timeout = %d, want the skill's 15 minutes", goCall.TimeoutSec)
	}
	spec := sb.lastSpec()
	if spec.Image != "ghcr.io/forge-qa/skill-go:1" || !slices.Contains(spec.EgressAllow, "127.0.0.1") || !slices.Contains(spec.WriteScope.Allow, ".qa/out/**") {
		t.Errorf("sandbox spec = %+v", spec)
	}
}

func TestS09Execute_AC1_s10ReadsTheStageOutput(t *testing.T) {
	srv := newHealth(t, 200)
	store := verdict.NewMemStore()
	s10, err := s10analyze.New(s10analyze.Options{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	e := run(t, scenario{
		cases: hosPlan(), skills: []common.SkillManifest{gotestSkill(), observabilitySkill()},
		envs:  []common.Environment{srv.environment(false)},
		opts:  s09execute.Options{Diff: diffOf(servicePatch)},
		after: []pipeline.Stage{s10},
	})
	row, ok := e.Row(common.StageS10)
	if !ok || row.Status != common.StageStatusOk {
		t.Fatalf("S10 row = %+v, %v", row, ok)
	}
	var v common.Verdict
	if err := json.Unmarshal(row.Output, &v); err != nil {
		t.Fatal(err)
	}
	var gate common.Gate
	for _, g := range v.Gates {
		if g.Name == "coverageChangedPct" {
			gate = g
		}
	}
	if gate.Value != 66.67 || gate.Passed {
		t.Errorf("coverage gate = %+v; S10 must read the S09 measurements artifact", gate)
	}
	for _, a := range v.PerAC {
		if a.Status != common.AcStatusPass {
			t.Errorf("%s = %s, want pass for a green suite with its evidence", a.ACID, a.Status)
		}
	}
	var out common.ExecutionResult
	row9, _ := e.Row(common.StageS09)
	if err := json.Unmarshal(row9.Output, &out); err != nil || len(out.Suites) != 2 {
		t.Errorf("S09 output as the schema type = %+v, %v", out, err)
	}
	if got := e.result.Execution(); len(got.Suites) != 2 || len(got.Suites[0].Tests) != 1 {
		t.Errorf("Execution() = %+v", got)
	}
}

func TestS09Execute_AC2_missingRequiredJUnitIsEvidenceMissing(t *testing.T) {
	srv := newHealth(t, 200)
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			return common.ExecOutput{ExitCode: 1, Stderr: "go: command crashed", DurationMs: 50}, nil
		},
	})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusError || !strings.HasPrefix(su.Reason, s09execute.ReasonEvidenceMissing) || !strings.Contains(su.Reason, "junit") {
		t.Fatalf("suite = %s %q, want error evidence_missing: junit", su.Status, su.Reason)
	}
	for _, tr := range su.Tests {
		if tr.Status == common.TestStatusPass {
			t.Errorf("test %s passed without evidence", tr.ID)
		}
	}
}

func TestS09Execute_AC2_aPassingTestWithoutItsOtherRequiredEvidenceIsNotProof(t *testing.T) {
	srv := newHealth(t, 200)
	sk := gotestSkill()
	sk.EvidenceRules.Required = []string{"junit", "coverage"}
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{sk}, envs: []common.Environment{srv.environment(false)},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			return common.ExecOutput{Stdout: goEvents(pkgName, goTest{name: "TestService_AC1_OrderIsStored", status: "pass"})}, nil
		},
	})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusError || !strings.Contains(su.Reason, "coverage") {
		t.Fatalf("suite = %s %q, want error naming coverage", su.Status, su.Reason)
	}
	if len(su.Tests) != 1 || su.Tests[0].Status == common.TestStatusPass || su.Tests[0].Attempts[0].Status == common.TestStatusPass {
		t.Errorf("tests = %+v: a passing test whose suite lacks required evidence must not stay passed", su.Tests)
	}
	if _, ok := artifact(su, "junit"); !ok {
		t.Error("the evidence that did exist is still kept")
	}
}

func TestS09Execute_AC2_aBrokenBuildIsNeverAGreenRun(t *testing.T) {
	srv := newHealth(t, 200)
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			out := `{"Action":"output","Package":"` + pkgName + `","Output":"FAIL\tbuild failed\n"}` + "\n" + `{"Action":"fail","Package":"` + pkgName + `"}` + "\n"
			return common.ExecOutput{ExitCode: 2, Stdout: out}, nil
		},
	})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusError || len(su.Tests) != 1 || su.Tests[0].Status != common.TestStatusError {
		t.Errorf("suite = %+v", su)
	}
}

func TestS09Execute_AC3_flakyTestPassesOnRetryAndIsMarkedRetried(t *testing.T) {
	srv := newHealth(t, 200)
	two := 2
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)}, retries: &two,
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			if argv[2] == "-json" {
				return common.ExecOutput{Stdout: goEvents(pkgName, goTest{name: "TestFlaky_AC1_ConsumerBatchOrder", status: "pass"}), DurationMs: 100}, nil
			}
			return common.ExecOutput{ExitCode: 1, DurationMs: 100, Stdout: goEvents(pkgName,
				goTest{name: "TestFlaky_AC1_ConsumerBatchOrder", status: "fail", out: "    flaky_test.go:7: batch order changed\n"})}, nil
		},
	})
	su := e.suite(t, "gotest-unit")
	if len(su.Tests) != 1 {
		t.Fatalf("tests = %+v", su.Tests)
	}
	tr := su.Tests[0]
	if len(tr.Attempts) != 2 || tr.Attempts[0].Status != common.TestStatusFail || tr.Attempts[1].Status != common.TestStatusPass {
		t.Fatalf("attempts = %+v, want fail then pass", tr.Attempts)
	}
	if tr.Status != common.TestStatusPass || !tr.Retried || su.Status != common.TestStatusPass {
		t.Errorf("test = %s retried=%v, suite %s", tr.Status, tr.Retried, su.Status)
	}
	if !strings.Contains(tr.Attempts[0].Error, "batch order changed") {
		t.Errorf("attempt 1 error = %q", tr.Attempts[0].Error)
	}
	var iso []string
	for _, c := range sb.calls() {
		if c.Argv[2] == "-json" {
			iso = c.Argv
		}
	}
	if got := strings.Join(iso, " "); got != "go test -json -count=1 -run ^TestFlaky_AC1_ConsumerBatchOrder$ "+pkgName {
		t.Errorf("isolated command = %q", got)
	}
}

func TestS09Execute_AC3_aTestThatKeepsFailingStopsAtTheRetryLimit(t *testing.T) {
	srv := newHealth(t, 200)
	for _, tc := range []struct {
		retries  int
		attempts int
	}{{0, 1}, {1, 2}, {2, 3}} {
		r := tc.retries
		e := run(t, scenario{
			cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)}, retries: &r,
			handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
				return common.ExecOutput{ExitCode: 1, Stdout: goEvents(pkgName, goTest{name: "TestService_AC1_OrderIsStored", status: "fail", out: "want 1080\n"})}, nil
			},
		})
		su := e.suite(t, "gotest-unit")
		tr := su.Tests[0]
		if len(tr.Attempts) != tc.attempts || tr.Status != common.TestStatusFail || tr.Retried || su.Status != common.TestStatusFail {
			t.Errorf("retries=%d: attempts %d, test %s retried %v, suite %s", tc.retries, len(tr.Attempts), tr.Status, tr.Retried, su.Status)
		}
	}
}

func TestS09Execute_AC4_unhealthyEnvironmentIsAnErrorNotAFailure(t *testing.T) {
	srv := newHealth(t, 503)
	e := run(t, scenario{cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)}})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusError || su.ClassificationHint != s09execute.HintEnvironment || su.Reason != s09execute.ReasonEnvironmentDown {
		t.Fatalf("suite = %s hint %q reason %q", su.Status, su.ClassificationHint, su.Reason)
	}
	if len(su.Tests) != 0 || len(sb.calls()) != 0 || sb.started() != 0 {
		t.Errorf("no test may run: tests %d, execs %d, sessions %d", len(su.Tests), len(sb.calls()), sb.started())
	}
	if len(e.result.EnvProbes) != 1 || e.result.EnvProbes[0].Phase != "before" || e.result.EnvProbes[0].OK || !strings.Contains(e.result.EnvProbes[0].Detail, "503") {
		t.Errorf("probes = %+v, want a single failed before-probe and no after-probe", e.result.EnvProbes)
	}
	if srv.hits.Load() != 1 {
		t.Errorf("health endpoint hit %d times, want 1", srv.hits.Load())
	}
}

func TestS09Execute_AC4_commandHealthcheckFailureAlsoSkipsTheRun(t *testing.T) {
	envs := []common.Environment{{Name: "local-compose", Healthcheck: "pg_isready -h db"}}
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: envs,
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			return common.ExecOutput{ExitCode: 2}, nil
		},
	})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusError || su.ClassificationHint != s09execute.HintEnvironment {
		t.Fatalf("suite = %+v", su)
	}
	calls := sb.calls()
	if len(calls) != 1 || calls[0].Argv[0] != "pg_isready" || len(e.result.EnvProbes) != 1 {
		t.Errorf("calls %v, probes %+v: only the health command may run", calls, e.result.EnvProbes)
	}
}

func TestS09Execute_AC4_failedSeedIsAnEnvironmentError(t *testing.T) {
	envs := []common.Environment{{Name: "local-compose", SeedCommand: "make seed"}}
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: envs,
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			if argv[0] == "make" {
				return common.ExecOutput{ExitCode: 1}, nil
			}
			return defaultHandler(s, argv, common.ExecOptions{})
		},
	})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusError || su.ClassificationHint != s09execute.HintEnvironment || !strings.HasPrefix(su.Reason, s09execute.ReasonSeedFailed) || len(su.Tests) != 0 {
		t.Errorf("suite = %+v", su)
	}
}

func TestS09Execute_AC5_perfCaseOnAnEnvironmentThatForbidsLoadIsSkippedWithARisk(t *testing.T) {
	srv := newHealth(t, 200)
	cases := []common.TestCase{testCase("c-p", "AC-9", "k6-perf", common.TestKindPerf)}
	e := run(t, scenario{cases: cases, skills: []common.SkillManifest{k6Skill()}, envs: []common.Environment{srv.environment(false)}})
	su := e.suite(t, "k6-perf")
	if su.Status != common.TestStatusSkipped || su.Reason != s09execute.ReasonLoadNotAllowed {
		t.Fatalf("suite = %s %q", su.Status, su.Reason)
	}
	if sb.started() != 0 || srv.hits.Load() != 0 {
		t.Errorf("a load case must not start a sandbox or touch the environment (sessions %d, health hits %d)", sb.started(), srv.hits.Load())
	}
	if len(e.result.Risks) != 1 {
		t.Fatalf("risks = %+v", e.result.Risks)
	}
	r := e.result.Risks[0]
	if r.ACID != "AC-9" || r.CaseID != "c-p" || r.Reason != s09execute.ReasonLoadNotAllowed || !strings.Contains(r.Note, "RISK") || !strings.Contains(r.Note, "local-compose") {
		t.Errorf("risk = %+v", r)
	}
}

func TestS09Execute_AC5_perfCaseRunsWhenTheEnvironmentAllowsLoad(t *testing.T) {
	srv := newHealth(t, 200)
	cases := []common.TestCase{testCase("c-p", "AC-9", "k6-perf", common.TestKindPerf)}
	e := run(t, scenario{
		cases: cases, skills: []common.SkillManifest{k6Skill()}, envs: []common.Environment{srv.environment(true)},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			s.put(".qa/out/k6-summary.json", `{"metrics":{}}`)
			return common.ExecOutput{DurationMs: 10}, nil
		},
	})
	su := e.suite(t, "k6-perf")
	if su.Status != common.TestStatusPass || len(e.result.Risks) != 0 {
		t.Fatalf("suite = %s %q, risks %+v", su.Status, su.Reason, e.result.Risks)
	}
	if _, ok := artifact(su, "report"); !ok {
		t.Errorf("artifacts = %v, want the k6 summary kept as report", kinds(su))
	}
}

func TestS09Execute_AC6_budgetStopSkipsTheRemainingSuites(t *testing.T) {
	srv := newHealth(t, 200)
	e := run(t, scenario{
		cases: hosPlan(), skills: []common.SkillManifest{gotestSkill(), observabilitySkill()}, envs: []common.Environment{srv.environment(false)},
		opts: s09execute.Options{CostMicrosPerSecond: 1_000_000},
		prepare: func(h *pipelinetest.Harness) {
			h.Deps.Budget.(*fakes.Budget).WithLedger(h.Deps.LedgerSink.(*fakes.LedgerSink)).SetLimit(pipelinetest.RunID, 1_000_000)
		},
	})
	if e.status != common.StageStatusOk || !e.result.BudgetStopped {
		t.Fatalf("stage %s budgetStopped %v", e.status, e.result.BudgetStopped)
	}
	g, o := e.suite(t, "gotest-unit"), e.suite(t, "observability-logs-metrics")
	if g.Status != common.TestStatusPass {
		t.Errorf("the first suite ran: %s %q", g.Status, g.Reason)
	}
	if o.Status != common.TestStatusSkipped || o.Reason != s09execute.ReasonBudget || len(o.Tests) != 0 {
		t.Errorf("remaining suite = %s %q with %d tests", o.Status, o.Reason, len(o.Tests))
	}
	if e.result.CostUsdMicros != 1_200_000 {
		t.Errorf("cost = %d, want the 1.2 s of the suite that ran", e.result.CostUsdMicros)
	}
	if sb.started() != 1 {
		t.Errorf("sandboxes started = %d, want 1", sb.started())
	}
}

func TestS09Execute_AC6_noBudgetLimitRunsEverything(t *testing.T) {
	srv := newHealth(t, 200)
	e := run(t, scenario{cases: hosPlan(), skills: []common.SkillManifest{gotestSkill(), observabilitySkill()}, envs: []common.Environment{srv.environment(false)}})
	if e.result.BudgetStopped {
		t.Error("budgetStopped without a budget limit")
	}
}

func TestS09Execute_AC7_environmentAndSkillProblemsAreSuiteStatuses(t *testing.T) {
	srv := newHealth(t, 200)
	redisSkill := gotestSkill()
	redisSkill.Key = "redis-inject"
	redisSkill.Requires.Env = []string{"redis"}
	cases := []common.TestCase{
		testCase("c-1", "AC-1", "redis-inject", common.TestKindIntegration),
		testCase("c-2", "AC-2", "no-such-skill", common.TestKindUnit),
		{ID: "c-3", ACIDs: []string{"AC-3"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Environment: "staging"},
		{ID: "c-4", ACIDs: []string{"AC-4"}, Kind: common.TestKindManual, SkillKey: "manual"},
	}
	e := run(t, scenario{cases: cases, skills: []common.SkillManifest{redisSkill, gotestSkill()}, envs: []common.Environment{srv.environment(false)}})
	if len(e.result.Suites) != 3 {
		t.Fatalf("suites = %+v: a manual case is not S09's", e.result.Suites)
	}
	if su := e.suite(t, "redis-inject"); su.Status != common.TestStatusError || !strings.HasPrefix(su.Reason, s09execute.ReasonCapabilityMissing) || su.ClassificationHint != s09execute.HintEnvironment {
		t.Errorf("redis suite = %+v", su)
	}
	if su := e.suite(t, "no-such-skill"); su.Reason != s09execute.ReasonSkillNotFound {
		t.Errorf("unknown skill suite = %+v", su)
	}
	if su := e.suite(t, "gotest-unit"); su.Reason != s09execute.ReasonEnvironmentUnknown || su.ClassificationHint != s09execute.HintEnvironment {
		t.Errorf("unknown environment suite = %+v", su)
	}
	if sb.started() != 0 {
		t.Errorf("sessions = %d, want none", sb.started())
	}
}

func TestS09Execute_AC7_casesGroupBySkillAndEnvironment(t *testing.T) {
	srv := newHealth(t, 200)
	cases := []common.TestCase{
		testCase("c-1", "AC-1", "gotest-unit", common.TestKindUnit),
		testCase("c-2", "AC-2", "gotest-unit", common.TestKindUnit),
		{ID: "c-3", ACIDs: []string{"AC-3"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Environment: "ci"},
	}
	envs := []common.Environment{srv.environment(false), {Name: "ci", BaseURL: srv.URL}}
	e := run(t, scenario{
		cases: cases, skills: []common.SkillManifest{gotestSkill()}, envs: envs,
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			return common.ExecOutput{Stdout: goEvents(pkgName,
				goTest{name: "TestA_AC1_x", status: "pass"}, goTest{name: "TestB_AC2_y", status: "pass"}, goTest{name: "TestC_AC3_z", status: "pass"})}, nil
		},
	})
	if len(e.result.Suites) != 2 {
		t.Fatalf("suites = %+v", e.result.Suites)
	}
	first, second := e.result.Suites[0], e.result.Suites[1]
	if first.Environment != "local-compose" || !slices.Equal(first.CaseIDs, []string{"c-1", "c-2"}) || second.Environment != "ci" || !slices.Equal(second.CaseIDs, []string{"c-3"}) {
		t.Errorf("groups = %+v / %+v", first, second)
	}
	if sb.started() != 2 {
		t.Errorf("sandboxes = %d, want one per group", sb.started())
	}
}

func TestS09Execute_AC7_regressionCasesUseTheSamePath(t *testing.T) {
	srv := newHealth(t, 200)
	extra := []common.TestCase{testCase("c-reg", "AC-7", "gotest-unit", common.TestKindUnit)}
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)},
		opts: s09execute.Options{Regression: func(context.Context, *pipeline.RunContext) ([]common.TestCase, error) { return extra, nil }},
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			return common.ExecOutput{Stdout: goEvents(pkgName, goTest{name: "TestService_AC1_x", status: "pass"}, goTest{name: "TestReg_AC7_y", status: "pass"})}, nil
		},
	})
	su := e.suite(t, "gotest-unit")
	if !slices.Equal(su.CaseIDs, []string{"c-1", "c-reg"}) || len(su.Tests) != 2 || su.Tests[1].CaseID != "c-reg" {
		t.Errorf("suite = %+v", su)
	}
}

func TestS09Execute_AC7_secretsGoToFilesNeverToEnvOrOutput(t *testing.T) {
	srv := newHealth(t, 200)
	const secret = "plain-value-for-the-leak-check"
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()},
		envs: []common.Environment{func() common.Environment {
			x := srv.environment(false)
			x.SecretRefs = []string{"store:db-login"}
			return x
		}()},
		prepare: func(h *pipelinetest.Harness) {
			h.Deps.Secrets.(*fakes.SecretResolver).Set("store:db-login", secret)
		},
		handler: func(s *session, argv []string, o common.ExecOptions) (common.ExecOutput, error) {
			got, err := s.ReadFile(context.Background(), ".qa/secrets/store_db_login")
			if err != nil || string(got) != secret {
				return common.ExecOutput{ExitCode: 9, Stderr: "secret file missing"}, nil
			}
			return defaultHandler(s, argv, o)
		},
	})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusPass {
		t.Fatalf("the suite could not read its secret file: %s %q", su.Status, su.Reason)
	}
	for _, c := range sb.calls() {
		for k, v := range c.Env {
			if strings.Contains(v, secret) || strings.Contains(k, secret) {
				t.Errorf("secret value reached the environment variable %s", k)
			}
		}
		if c.Env["QA_CRED_DIR"] != ".qa/secrets" {
			t.Errorf("QA_CRED_DIR = %q", c.Env["QA_CRED_DIR"])
		}
	}
	row, _ := e.Row(common.StageS09)
	if strings.Contains(string(row.Output), secret) {
		t.Error("the stage output holds the secret")
	}
}

func TestS09Execute_AC7_aMissingSecretIsAnEnvironmentError(t *testing.T) {
	srv := newHealth(t, 200)
	env := srv.environment(false)
	env.SecretRefs = []string{"store:absent"}
	e := run(t, scenario{cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{env}})
	su := e.suite(t, "gotest-unit")
	if su.Status != common.TestStatusError || !strings.HasPrefix(su.Reason, s09execute.ReasonSecretMissing) || su.ClassificationHint != s09execute.HintEnvironment || sb.started() != 0 {
		t.Errorf("suite = %+v, sessions %d", su, sb.started())
	}
}

func TestS09Execute_AC7_failingTestsKeepTheirMessagesRedacted(t *testing.T) {
	srv := newHealth(t, 200)
	zero := 0
	e := run(t, scenario{
		cases: hosPlan()[:1], skills: []common.SkillManifest{gotestSkill()}, envs: []common.Environment{srv.environment(false)}, retries: &zero,
		handler: func(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
			return common.ExecOutput{ExitCode: 1, Stdout: goEvents(pkgName,
				goTest{name: "TestService_AC1_x", status: "fail", out: "Authorization: Bearer abcdefghijklmnopqrstuvwxyz0123456789\n"})}, nil
		},
	})
	msg := e.suite(t, "gotest-unit").Tests[0].Attempts[0].Error
	if strings.Contains(msg, "abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Errorf("attempt error leaks a bearer token: %q", msg)
	}
}

func TestS09Execute_AC7_emptyPlanIsAnEmptyValidResult(t *testing.T) {
	sb.reset(nil)
	h := pipelinetest.RunWith(t, pipelinetest.Options{}, ticket(hosPlan()), s09execute.New(s09execute.Options{}))
	row, ok := h.Row(common.StageS09)
	if !ok || row.Status != common.StageStatusOk || sb.started() != 0 {
		t.Errorf("S09 on an empty plan = %+v, %v, sessions %d", row, ok, sb.started())
	}
}

var _ ports.Sandbox = (*scripted)(nil)
