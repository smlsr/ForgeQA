package s10analyze_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s10analyze"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

const junitKey = "qa/tenant/p-hos/FQA-1/pass1/junit.xml"

type fn struct {
	id  common.StageID
	run func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error)
}

func (f fn) ID() common.StageID { return f.id }
func (f fn) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	return f.run(ctx, rc)
}

// emit returns a stage that writes a fixed output.
func emit(id common.StageID, v any) fn {
	return fn{id: id, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Output: v}, nil
	}}
}

func ticket(acs ...string) common.Ticket {
	t := common.Ticket{Key: "FQA-1", Source: common.TicketSourceJira, Summary: "A ticket", IssueType: "Story"}
	for _, id := range acs {
		t.AcceptanceCriteria = append(t.AcceptanceCriteria, common.AcceptanceCriterion{ID: id, Kind: common.AcKindHappy, Text: "Given x when y then " + id + " holds"})
	}
	return t
}

func s06(clar *common.ClarificationRequest, acs ...string) common.PlanOutput {
	p := common.PlanOutput{Clarification: clar, Plan: common.TestPlan{Estimates: common.PlanEstimates{Cases: len(acs)}}}
	p.Steps = common.TestStepSet{Revision: 1, Status: "in_review", Source: "ai"}
	for i, id := range acs {
		p.Plan.Cases = append(p.Plan.Cases, common.TestCase{ID: "c-" + id, ACIDs: []string{id}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Environment: "local-compose"})
		p.Steps.Steps = append(p.Steps.Steps, common.Step{ID: "s" + id, ACID: id, Order: i + 1, Action: "do", Expected: "done", Kind: common.StepKindManual})
	}
	return p
}

func testFor(acID string, status common.TestStatus, attempts ...common.Attempt) common.TestResult {
	return common.TestResult{ID: "t-" + acID, CaseID: "c-" + acID, Name: "Test_" + acID, Status: status, Attempts: attempts, Evidence: []string{junitKey}}
}

func att(n int, s common.TestStatus, e string) common.Attempt {
	return common.Attempt{N: n, Status: s, Error: e}
}

func suite(tests ...common.TestResult) common.SuiteResult {
	return common.SuiteResult{
		SkillKey: "gotest-unit", Status: common.TestStatusPass, Tests: tests,
		Artifacts: []common.ArtifactRef{{Kind: "junit", Key: junitKey}},
	}
}

// env is one pipeline run with the S10 stage and scripted upstream stages.
type env struct {
	*pipelinetest.Harness
	store  *verdict.MemStore
	bundle *fakes.BundleWriter
}

type scenario struct {
	acs     []string
	suites  []common.SuiteResult
	opts    s10analyze.Options
	prepare func(h *pipelinetest.Harness)
	// build returns the suites once the harness exists, for suites that carry saved evidence.
	build    func(h *pipelinetest.Harness) []common.SuiteResult
	pass     int
	authored common.AuthoringResult
	labels   []string
	probes   []common.EnvProbe
	previous *verdict.Previous
	// clarification is the S06 clarification request, if any.
	clarification *common.ClarificationRequest
}

func run(t *testing.T, sc scenario) *env {
	t.Helper()
	store := verdict.NewMemStore()
	if sc.previous != nil {
		store.AddPrevious(pipelinetest.ProjectID, "FQA-1", sc.previous)
	}
	sc.opts.Store = store
	stage, err := s10analyze.New(sc.opts)
	if err != nil {
		t.Fatal(err)
	}
	tk := ticket(sc.acs...)
	tk.Labels = sc.labels
	e := &env{store: store}
	o := pipelinetest.Options{Pass: max(sc.pass, 1), Prepare: func(h *pipelinetest.Harness) {
		e.bundle = h.Deps.BundleWriter.(*fakes.BundleWriter)
		if sc.prepare != nil {
			sc.prepare(h)
		}
		if sc.build != nil {
			sc.suites = sc.build(h)
		}
	}}
	s09 := fn{id: common.StageS09, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Output: common.ExecutionResult{Suites: sc.suites, EnvProbes: sc.probes, CostUsdMicros: 4000}}, nil
	}}
	e.Harness = pipelinetest.RunWith(t, o, tk, emit(common.StageS06, s06(sc.clarification, sc.acs...)), emit(common.StageS08, sc.authored), s09, stage)
	return e
}

func (e *env) verdict(t *testing.T) common.Verdict {
	t.Helper()
	row, ok := e.Row(common.StageS10)
	if !ok || row.Status != common.StageStatusOk {
		t.Fatalf("S10 row = %+v (found %v), rows: %v", row, ok, e.StageIDs())
	}
	var v common.Verdict
	if err := json.Unmarshal(row.Output, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func acStatus(t *testing.T, v common.Verdict, id string) common.AcStatus {
	t.Helper()
	for _, a := range v.PerAC {
		if a.ACID == id {
			return a.Status
		}
	}
	t.Fatalf("no %s in %+v", id, v.PerAC)
	return ""
}

func TestS10Analyze_AC2_flakyOnlyFailureIsRiskAndPersisted(t *testing.T) {
	e := run(t, scenario{
		acs:    []string{"AC-1", "AC-2"},
		suites: []common.SuiteResult{suite(testFor("AC-1", common.TestStatusPass), testFor("AC-2", common.TestStatusPass, att(1, common.TestStatusFail, "unexpected EOF"), att(2, common.TestStatusPass, "")))},
	})
	v := e.verdict(t)
	if v.Overall != common.OverallRisk || acStatus(t, v, "AC-2") != common.AcStatusRisk || acStatus(t, v, "AC-1") != common.AcStatusPass {
		t.Fatalf("verdict = %+v", v)
	}
	if v.Classification["flaky"] != 1 {
		t.Errorf("classification = %v", v.Classification)
	}
	var note string
	for _, a := range v.PerAC {
		if a.ACID == "AC-2" {
			note = a.Reasons[len(a.Reasons)-1]
		}
	}
	if !strings.HasPrefix(note, "note: ") || !strings.Contains(note, "junit.xml") {
		t.Errorf("AC-2 note = %q, want one citing junit.xml", note)
	}
	if overall := e.CurrentRun().Status; overall != common.RunStatusRisk {
		t.Errorf("run status = %s, want risk", overall)
	}

	stored, ok := e.store.Verdict(pipelinetest.RunID)
	if !ok || stored.Overall != common.OverallRisk {
		t.Fatalf("qa_verdicts row = %+v %v", stored, ok)
	}
	rows := e.store.Rows(pipelinetest.RunID)
	if len(rows) != 2 || rows[0].ACID != "AC-1" || rows[0].Status != common.TestStatusPass || rows[1].Status != common.TestStatusPass {
		t.Errorf("qa_run_cases updates = %+v", rows)
	}
	raw, ok := e.bundle.File(pipelinetest.RunID, "10-verdict.json")
	if !ok {
		t.Fatal("bundle has no 10-verdict.json")
	}
	row, _ := e.Row(common.StageS10)
	if !jsonEqual(t, raw, row.Output) {
		t.Errorf("10-verdict.json differs from the S10 output:\n%s\n%s", raw, row.Output)
	}
	if row.CostUsdMicros != 0 {
		t.Errorf("S10 cost = %d, want 0 without an analyst call", row.CostUsdMicros)
	}
	if v.CostUsdMicros != 4000 {
		t.Errorf("verdict cost = %d, want the S09 spend of 4000", v.CostUsdMicros)
	}
}

func jsonEqual(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ax, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return string(ax) == string(by)
}

// capturingModels answers every qa-analyst call with one scripted body.
type capturingModels struct {
	mu   sync.Mutex
	body string
	cost int64
	reqs []common.ModelRequest
}

func (m *capturingModels) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reqs = append(m.reqs, req)
	return common.ModelResponse{Text: m.body, JSON: json.RawMessage(m.body), CostUsdMicros: m.cost, TokensIn: 10, TokensOut: 5}, nil
}

func (m *capturingModels) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, nil
}

func TestS10Analyze_AC2_productFailureIsFailAndCostsTheAnalyst(t *testing.T) {
	models := &capturingModels{cost: 2500, body: `{"class":"product","reasoning":"AC-2 demands the order is stored but the assertion shows a 500 from the product.","assertion":"expected 201, got 500","note":"AC-2 fails on status, see junit.xml."}`}
	e := run(t, scenario{
		acs:    []string{"AC-1", "AC-2"},
		suites: []common.SuiteResult{suite(testFor("AC-1", common.TestStatusPass), testFor("AC-2", common.TestStatusFail, att(1, common.TestStatusFail, "expected 201, got 500")))},
		opts:   s10analyze.Options{Analyst: s10analyze.ModelAnalyst{Models: models}},
	})
	v := e.verdict(t)
	if v.Overall != common.OverallFail || acStatus(t, v, "AC-2") != common.AcStatusFail {
		t.Fatalf("verdict = %+v", v)
	}
	row, _ := e.Row(common.StageS10)
	if row.CostUsdMicros != 2500 || v.CostUsdMicros != 6500 {
		t.Errorf("S10 cost %d verdict cost %d, want 2500 and 6500", row.CostUsdMicros, v.CostUsdMicros)
	}
	if len(models.reqs) != 1 {
		t.Fatalf("model calls = %d, want 1", len(models.reqs))
	}
	r := models.reqs[0]
	if r.Logical != "qa-analyst" || r.Stage != common.StageS10 || r.RunID != pipelinetest.RunID || r.JSONSchema == nil || !strings.Contains(r.System, "S10 failure analyst") {
		t.Errorf("request = %+v", r)
	}
	if !strings.Contains(r.Messages[0].Content, "expected 201, got 500") || !strings.Contains(r.Messages[0].Content, "AC-2") {
		t.Errorf("message does not carry the failure and the criterion: %s", r.Messages[0].Content)
	}
	var a common.AcResult
	for _, x := range v.PerAC {
		if x.ACID == "AC-2" {
			a = x
		}
	}
	if last := a.Reasons[len(a.Reasons)-1]; last != "note: AC-2 fails on status, see junit.xml." {
		t.Errorf("analyst note not used: %q", last)
	}
}

func TestS10Analyze_AC2_testDefectIsNeverPass(t *testing.T) {
	models := &capturingModels{body: `{"class":"test_defect","reasoning":"AC-1 does not define the asserted label.","assertion":"expected label X","note":"AC-1 sets no label, see junit.xml."}`}
	e := run(t, scenario{
		acs:    []string{"AC-1"},
		suites: []common.SuiteResult{suite(testFor("AC-1", common.TestStatusFail, att(1, common.TestStatusFail, "expected label X")))},
		opts:   s10analyze.Options{Analyst: s10analyze.ModelAnalyst{Models: models}},
	})
	v := e.verdict(t)
	if v.Overall != common.OverallRisk || acStatus(t, v, "AC-1") != common.AcStatusRisk || v.Classification["test_defect"] != 1 {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestS10Analyze_AC2_invalidAnalystAnswerIsRiskNotFail(t *testing.T) {
	for name, body := range map[string]string{
		"wrong class":          `{"class":"flaky","reasoning":"AC-1 x","assertion":"a"}`,
		"reasoning cites none": `{"class":"product","reasoning":"it is broken","assertion":"a"}`,
		"no assertion":         `{"class":"product","reasoning":"AC-1 is broken","assertion":""}`,
		"not json":             `nope`,
	} {
		t.Run(name, func(t *testing.T) {
			models := &capturingModels{body: body}
			e := run(t, scenario{
				acs:    []string{"AC-1"},
				suites: []common.SuiteResult{suite(testFor("AC-1", common.TestStatusFail, att(1, common.TestStatusFail, "expected 1 got 2")))},
				opts:   s10analyze.Options{Analyst: s10analyze.ModelAnalyst{Models: models}},
			})
			v := e.verdict(t)
			if v.Overall != common.OverallRisk || v.Classification["infra"] != 1 {
				t.Fatalf("verdict = %+v", v)
			}
		})
	}
}

// measured saves a measurements artifact and returns a suite of passing tests that carries it.
func measured(t *testing.T, body string, acs ...string) func(h *pipelinetest.Harness) []common.SuiteResult {
	return func(h *pipelinetest.Harness) []common.SuiteResult {
		ref, err := h.Deps.Evidence.Save(context.Background(), h.Run, s10analyze.KindMeasurements, "measurements.json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var tests []common.TestResult
		for _, id := range acs {
			tests = append(tests, testFor(id, common.TestStatusPass))
		}
		su := suite(tests...)
		su.Artifacts = append(su.Artifacts, ref)
		return []common.SuiteResult{su}
	}
}

func TestS10Analyze_AC3_coverageGateFromMeasurementsFailsAPassingRun(t *testing.T) {
	e := run(t, scenario{acs: []string{"AC-1", "AC-2"}, build: measured(t, `{"coverageChangedPct":72,"voiceWer":0.1}`, "AC-1", "AC-2")})
	v := e.verdict(t)
	var g common.Gate
	for _, x := range v.Gates {
		if x.Name == "coverageChangedPct" {
			g = x
		}
	}
	if g.Value != 72 || g.Threshold != 80 || g.Passed {
		t.Fatalf("coverage gate = %+v", g)
	}
	for _, a := range v.PerAC {
		if a.Status != common.AcStatusPass {
			t.Fatalf("%s = %s", a.ACID, a.Status)
		}
	}
	if v.Overall != common.OverallFail {
		t.Errorf("overall = %s, want fail", v.Overall)
	}
	if got := e.CurrentRun().Status; got != common.RunStatusFail {
		t.Errorf("run status = %s, want fail", got)
	}
}

func TestS10Analyze_AC3_measurementsOfSeveralSuitesTakeTheWorstValue(t *testing.T) {
	a, b := 90.0, 72.0
	m := s10analyze.MergeMeasurements(
		verdict.Measurements{CoverageChangedPct: &a, ZapHigh: &a},
		verdict.Measurements{CoverageChangedPct: &b, ZapHigh: &b},
	)
	if *m.CoverageChangedPct != 72 || *m.ZapHigh != 162 {
		t.Errorf("merged = coverage %v zap %v", *m.CoverageChangedPct, *m.ZapHigh)
	}
}

func TestS10Analyze_AC3_brokenMeasurementsFailTheStage(t *testing.T) {
	for name, body := range map[string]string{"not json": `{`, "unknown field": `{"coverage":72}`} {
		t.Run(name, func(t *testing.T) {
			e := run(t, scenario{acs: []string{"AC-1"}, build: measured(t, body, "AC-1")})
			if row, ok := e.Row(common.StageS10); !ok || row.Status != common.StageStatusFail {
				t.Fatalf("S10 row = %+v %v, want a failed stage", row, ok)
			}
			if _, ok := e.store.Verdict(pipelinetest.RunID); ok {
				t.Error("a verdict was stored although a gate input was unreadable")
			}
		})
	}
}

func TestS10Analyze_AC4_passDiffAgainstThePreviousPass(t *testing.T) {
	prev := &verdict.Previous{
		Verdict: common.Verdict{CostUsdMicros: 1000, Cases: []common.CaseResult{{CaseID: "c-AC-1"}, {CaseID: "c-AC-2"}}},
		Tests:   map[string]common.TestStatus{"t-AC-1": common.TestStatusPass, "t-AC-2": common.TestStatusFail},
	}
	models := &capturingModels{body: `{"class":"product","reasoning":"AC-1 broke: the assertion on status now fails.","assertion":"expected 200","note":"AC-1 regressed, see junit.xml."}`}
	e := run(t, scenario{
		acs:      []string{"AC-1", "AC-2"},
		pass:     2,
		suites:   []common.SuiteResult{suite(testFor("AC-1", common.TestStatusFail, att(1, common.TestStatusFail, "expected 200")), testFor("AC-2", common.TestStatusPass))},
		opts:     s10analyze.Options{Analyst: s10analyze.ModelAnalyst{Models: models}},
		previous: prev,
	})
	d := e.verdict(t).Deltas
	if d == nil || strings.Join(d.NewlyFailing, ",") != "t-AC-1" || strings.Join(d.NewlyPassing, ",") != "t-AC-2" {
		t.Fatalf("deltas = %+v", d)
	}
	if d.CostDeltaUsdMicros != 3000 {
		t.Errorf("cost delta = %d, want 3000", d.CostDeltaUsdMicros)
	}
}

func TestS10Analyze_AC5_approvedRiskFromTheInjectedSource(t *testing.T) {
	approvals := func(_ context.Context, projectID, runID string) ([]common.Approval, error) {
		if projectID != pipelinetest.ProjectID || runID != pipelinetest.RunID {
			t.Errorf("approvals asked for %s/%s", projectID, runID)
		}
		return []common.Approval{{ID: "ap-1", Kind: common.ApprovalKindRisk, State: common.ApprovalApproved, Subject: "AC-3", Reason: "tracked in FQA-9", DecidedBy: "u-lead"}}, nil
	}
	e := run(t, scenario{
		acs: []string{"AC-1", "AC-3"},
		suites: []common.SuiteResult{suite(testFor("AC-1", common.TestStatusPass),
			testFor("AC-3", common.TestStatusFail, att(1, common.TestStatusFail, "connection refused")))},
		opts: s10analyze.Options{ApprovedRisks: approvals},
	})
	v := e.verdict(t)
	if acStatus(t, v, "AC-3") != common.AcStatusRisk || len(v.AcceptedRisks) != 1 || v.AcceptedRisks[0].Actor != "u-lead" {
		t.Fatalf("verdict = %+v", v)
	}
	if v.Overall != common.OverallPass {
		t.Errorf("overall = %s, want pass with the only risk accepted", v.Overall)
	}
	if v.Classification["environment"] != 1 {
		t.Errorf("classification = %v", v.Classification)
	}
}

func TestS10Analyze_AC6_zeroExecutedTestsFromASuiteSkippedForBudget(t *testing.T) {
	t.Run("a suite skipped for budget", func(t *testing.T) {
		skipped := common.SuiteResult{SkillKey: "gotest-unit", Status: common.TestStatusSkipped}
		e := run(t, scenario{acs: []string{"AC-1"}, suites: []common.SuiteResult{skipped}})
		v := e.verdict(t)
		if acStatus(t, v, "AC-1") != common.AcStatusRisk || v.PerAC[0].Reasons[0] != verdict.ReasonNoExecutedTests {
			t.Fatalf("verdict = %+v", v)
		}
		if v.Overall != common.OverallRisk {
			t.Errorf("overall = %s, want risk", v.Overall)
		}
	})
}

func TestS10Analyze_AC6_assumedClarificationIsRisk(t *testing.T) {
	clar := &common.ClarificationRequest{Status: common.ClarificationStatusAssumed, Questions: []common.ClarificationQuestion{{N: 1, Text: "Which currency?"}}}
	e := run(t, scenario{
		acs:           []string{"AC-1"},
		suites:        []common.SuiteResult{suite(testFor("AC-1", common.TestStatusPass))},
		clarification: clar,
	})
	if got := e.verdict(t).Overall; got != common.OverallRisk {
		t.Errorf("overall = %s, want risk", got)
	}
}

func TestS10Analyze_AC7_missingEvidenceFromSkillRulesIsRisk(t *testing.T) {
	e := run(t, scenario{
		acs:    []string{"AC-1"},
		suites: []common.SuiteResult{suite(testFor("AC-1", common.TestStatusPass))},
		prepare: func(h *pipelinetest.Harness) {
			h.Deps.Skills.(*fakes.Skills).Enable(pipelinetest.ProjectID, common.SkillManifest{
				Key: "gotest-unit", Version: "1.0.0", EvidenceRules: common.EvidenceRules{Required: []string{"junit", "coverage"}},
			})
		},
	})
	v := e.verdict(t)
	if acStatus(t, v, "AC-1") != common.AcStatusRisk || !strings.Contains(strings.Join(v.PerAC[0].Reasons, "|"), "missing_evidence: Test_AC-1 lacks coverage") {
		t.Fatalf("verdict = %+v", v.PerAC)
	}
}

func TestS10Analyze_AC7_integrityGatesAndReportsFlowIntoTheVerdict(t *testing.T) {
	su := suite(testFor("AC-1", common.TestStatusPass))
	su.Artifacts = append(su.Artifacts, common.ArtifactRef{Kind: "report-a11y", Key: "qa/tenant/p-hos/FQA-1/pass1/axe.json"})
	e := run(t, scenario{
		acs:      []string{"AC-1"},
		suites:   []common.SuiteResult{su},
		authored: common.AuthoringResult{CostUsdMicros: 1000, Integrity: []common.IntegrityCheck{{Check: "allowlist", Passed: true}, {Check: "mutation", Passed: false, Details: "9/20 killed"}}},
	})
	v := e.verdict(t)
	if v.Overall != common.OverallRisk || len(v.Integrity) != 2 {
		t.Errorf("overall = %s integrity = %+v", v.Overall, v.Integrity)
	}
	if v.Reports["a11y"] != "qa/tenant/p-hos/FQA-1/pass1/axe.json" {
		t.Errorf("reports = %v", v.Reports)
	}
	if v.CostUsdMicros != 5000 {
		t.Errorf("cost = %d, want S08 1000 plus S09 4000", v.CostUsdMicros)
	}
}

func TestS10Analyze_AC7_stageNeedsAStore(t *testing.T) {
	if _, err := s10analyze.New(s10analyze.Options{}); err == nil {
		t.Fatal("New accepted no store")
	}
	st, _ := s10analyze.New(s10analyze.Options{Store: verdict.NewMemStore()})
	if st.ID() != common.StageS10 {
		t.Errorf("ID = %s", st.ID())
	}
}

var _ ports.Models = (*capturingModels)(nil)
