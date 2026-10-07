package s10analyze_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s10analyze"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
	s10prompt "bitbucket.org/ttec-digital-ip/hos-forgeqa/skills/roles/qa/s10"
)

// fixtureScenario puts each of the 20 failure fixtures in its own case and AC.
func fixtureScenario(t *testing.T, models ports.Models, answers map[string]analystAnswer) (scenario, []fixtureFailure) {
	t.Helper()
	fx := loadFixtures(t)
	sc := scenario{Facts: s10analyze.Facts{Thresholds: thresholds}, Logs: map[string]string{}, Models: models}
	var tests []common.TestResult
	for i, f := range fx {
		ac := fmt.Sprintf("AC-%d", i+1)
		sc.ACs = append(sc.ACs, ac)
		sc.Cases = append(sc.Cases, common.TestCase{ID: "C-" + ac, ACIDs: []string{ac}, Kind: common.TestKindUnit, SkillKey: "gotest-unit"})
		tests = append(tests, testOf(f.Name, "C-"+ac, common.TestStatusFail))
		sc.Logs[f.Name] = f.Log
	}
	sc.Suites = []common.SuiteResult{suiteOf("gotest-unit", tests...)}
	if m, ok := models.(*mockAnalyst); ok {
		m.answers = answers
	}
	return sc, fx
}

// goldenAnswers is what a sound analyst says about the product and test_defect fixtures.
func goldenAnswers(fx []fixtureFailure) map[string]analystAnswer {
	out := map[string]analystAnswer{}
	for i, f := range fx {
		ac := fmt.Sprintf("AC-%d", i+1)
		switch f.Golden {
		case common.ClassProduct:
			out[f.Name] = analystAnswer{Class: "product", Assertion: "assertion on product output", Reasoning: ac + " requires the value; the product returned another."}
		case common.ClassTestDefect:
			out[f.Name] = analystAnswer{Class: "test_defect", Assertion: "the failing assertion", Reasoning: ac + " does not require what the assertion expects, so the test is wrong."}
		}
	}
	return out
}

// AC-1: >= 18 of the 20 fixtures match the golden class, and the rules cover every
// environment, infra and flaky fixture without a model call.
func TestStage_AC1_twentyFixturesMatchGoldenAndRulesNeedNoModel(t *testing.T) {
	models := &mockAnalyst{cost: 1200}
	_, fx := fixtureScenario(t, models, nil)
	sc, _ := fixtureScenario(t, models, goldenAnswers(fx))
	o := run(t, sc)

	matches := 0
	got := map[string]common.Classification{}
	for i, c := range o.verdict.Cases {
		got[fx[i].Name] = c.Classification
		if c.Classification == fx[i].Golden {
			matches++
		}
	}
	if matches < 18 {
		t.Fatalf("matches = %d of 20, want >= 18: %v", matches, got)
	}
	if matches != 20 {
		t.Errorf("a sound analyst should reproduce all 20, got %d: %v", matches, got)
	}
	want := map[string]int{"product": 6, "test_defect": 3, "environment": 4, "flaky": 4, "infra": 3}
	if !reflect.DeepEqual(o.verdict.Classification, want) {
		t.Errorf("classification = %v, want %v", o.verdict.Classification, want)
	}

	if models.calls != 1 {
		t.Fatalf("model calls = %d, want exactly one batched call", models.calls)
	}
	var ambiguous []string
	for _, f := range fx {
		if f.Golden == common.ClassProduct || f.Golden == common.ClassTestDefect {
			ambiguous = append(ambiguous, f.Name)
		}
	}
	slices.Sort(ambiguous)
	asked := slices.Clone(models.asked)
	slices.Sort(asked)
	if !slices.Equal(asked, ambiguous) {
		t.Fatalf("the analyst saw %v, want only the 9 ambiguous failures %v", asked, ambiguous)
	}
	if o.row.CostUsdMicros != 1200 {
		t.Errorf("stage cost = %d, want the analyst's 1200", o.row.CostUsdMicros)
	}
	if o.verdict.Overall != common.OverallFail {
		t.Errorf("overall = %s, want fail (product failures)", o.verdict.Overall)
	}
	for i, f := range fx {
		ac := o.ac(t, fmt.Sprintf("AC-%d", i+1))
		want := common.AcStatusRisk
		if f.Golden == common.ClassProduct {
			want = common.AcStatusFail
		}
		if ac.Status != want {
			t.Errorf("%s: AC status = %s, want %s", f.Name, ac.Status, want)
		}
	}
}

func TestStage_AC1_noModelCallWhenEveryFailureIsDeterministic(t *testing.T) {
	models := &mockAnalyst{}
	sc, fx := fixtureScenario(t, models, nil)
	keep := map[string]bool{}
	var tests []common.TestResult
	var acs []string
	var cases []common.TestCase
	for i, f := range fx {
		if f.Golden == common.ClassProduct || f.Golden == common.ClassTestDefect {
			continue
		}
		keep[f.Name] = true
		ac := fmt.Sprintf("AC-%d", i+1)
		acs = append(acs, ac)
		cases = append(cases, sc.Cases[i])
		tests = append(tests, testOf(f.Name, "C-"+ac, common.TestStatusFail))
	}
	sc.ACs, sc.Cases, sc.Suites = acs, cases, []common.SuiteResult{suiteOf("gotest-unit", tests...)}
	o := run(t, sc)
	if models.calls != 0 || o.row.CostUsdMicros != 0 {
		t.Fatalf("model calls = %d cost = %d, want none", models.calls, o.row.CostUsdMicros)
	}
	if o.verdict.Overall != common.OverallRisk {
		t.Fatalf("overall = %s, want risk: no product failure among them", o.verdict.Overall)
	}
	if len(keep) != 11 || len(o.verdict.Cases) != 11 {
		t.Fatalf("scenario has %d kept fixtures and %d cases, want 11", len(keep), len(o.verdict.Cases))
	}
}

// AC-1 boundary: two of three test_defect claims that cite no criterion are
// rejected and become product; 18 of 20 still match.
func TestStage_AC1_eighteenOfTwentyWhenTwoTestDefectClaimsAreRejected(t *testing.T) {
	models := &mockAnalyst{}
	_, fx := fixtureScenario(t, models, nil)
	answers := goldenAnswers(fx)
	rejected := 0
	for name, a := range answers {
		if a.Class == "test_defect" && rejected < 2 {
			a.Reasoning = "the test looks wrong to me"
			answers[name] = a
			rejected++
		}
	}
	sc, _ := fixtureScenario(t, models, answers)
	o := run(t, sc)
	matches := 0
	for i, c := range o.verdict.Cases {
		if c.Classification == fx[i].Golden {
			matches++
		}
	}
	if matches != 18 {
		t.Fatalf("matches = %d, want 18 (two test_defect claims rejected)", matches)
	}
	if o.verdict.Classification["test_defect"] != 1 || o.verdict.Classification["product"] != 8 {
		t.Fatalf("classification = %v", o.verdict.Classification)
	}
}

// AC-2 at stage level: flaky -> RISK with a note citing the junit artifact; product -> FAIL.
func TestStage_AC2_flakyIsRiskWithJunitNoteAndProductIsFail(t *testing.T) {
	flaky := testOf("T2", "C-AC-2", common.TestStatusFail)
	flaky.Attempts = []common.Attempt{{N: 1, Status: common.TestStatusFail, Error: "timeout waiting"}, {N: 2, Status: common.TestStatusPass}}
	sc := scenario{
		ACs: []string{"AC-1", "AC-2"}, Cases: casesFor("AC-1", "AC-2"),
		Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusPass), flaky)},
		Facts:  s10analyze.Facts{Thresholds: thresholds},
	}
	o := run(t, sc)
	ac2 := o.ac(t, "AC-2")
	if ac2.Status != common.AcStatusRisk || o.verdict.Overall != common.OverallRisk {
		t.Fatalf("AC-2 %s overall %s, want risk/risk", ac2.Status, o.verdict.Overall)
	}
	if !strings.Contains(o.verdict.Notes, "AC-2: risk (flaky:T2); evidence junit.xml") {
		t.Fatalf("notes = %q, want one citing junit.xml", o.verdict.Notes)
	}

	models := &mockAnalyst{answers: map[string]analystAnswer{
		"T2": {Class: "product", Assertion: "got 500", Reasoning: "AC-2 requires 201 and the product returned 500."},
	}}
	sc.Models = models
	sc.Suites = []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusPass), testOf("T2", "C-AC-2", common.TestStatusFail))}
	sc.Logs = map[string]string{"T2": "Have: 500 Expected: 201"}
	o = run(t, sc)
	if o.ac(t, "AC-2").Status != common.AcStatusFail || o.verdict.Overall != common.OverallFail {
		t.Fatalf("product class: AC-2 %s overall %s, want fail/fail", o.ac(t, "AC-2").Status, o.verdict.Overall)
	}
}

// AC-3 at stage level.
func TestStage_AC3_coverageGateBlocksWhileEveryAcPasses(t *testing.T) {
	sc := scenario{
		ACs: []string{"AC-1"}, Cases: casesFor("AC-1"),
		Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusPass))},
		Facts:  s10analyze.Facts{Thresholds: thresholds, Measurements: verdict.Measurements{CoverageChangedPct: verdict.Float(72)}},
	}
	o := run(t, sc)
	if o.ac(t, "AC-1").Status != common.AcStatusPass || o.verdict.Overall != common.OverallFail {
		t.Fatalf("AC-1 %s overall %s", o.ac(t, "AC-1").Status, o.verdict.Overall)
	}
	want := common.Gate{Name: "coverageChangedPct", Value: 72, Threshold: 80, Passed: false, Severity: common.GateSeverityFail}
	if len(o.verdict.Gates) != 1 || o.verdict.Gates[0] != want {
		t.Fatalf("gates = %+v, want %+v", o.verdict.Gates, want)
	}
}

// AC-4 at stage level: the previous pass comes from the Source; deltas land in the
// verdict and the full diff in the bundle.
func TestStage_AC4_passDiffInVerdictAndBundle(t *testing.T) {
	cov := 70.0
	sc := scenario{
		ACs: []string{"AC-1", "AC-2"}, Cases: casesFor("AC-1", "AC-2"),
		Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("X", "C-AC-1", common.TestStatusFail), testOf("Y", "C-AC-2", common.TestStatusPass))},
		Logs:   map[string]string{"X": "Have: 1 Expected: 2"},
		Models: &mockAnalyst{answers: map[string]analystAnswer{"X": {Class: "product", Assertion: "a", Reasoning: "AC-1 broken"}}},
		Facts: s10analyze.Facts{
			Thresholds: thresholds, CostUsdMicros: 9000, Measurements: verdict.Measurements{CoverageChangedPct: verdict.Float(75)},
			Previous: &verdict.Snapshot{
				Tests: map[string]common.TestStatus{"X": common.TestStatusPass, "Y": common.TestStatusFail}, Cases: []string{"C-AC-1", "C-old"},
				CoverageChangedPct: &cov, CostUsdMicros: 4000,
			},
		},
	}
	o := run(t, sc)
	d := o.verdict.Deltas
	if d == nil || !slices.Equal(d.NewlyFailing, []string{"X"}) || !slices.Equal(d.NewlyPassing, []string{"Y"}) || d.CoverageDeltaPct != 5 || d.CostDeltaUsdMicros != 5000 {
		t.Fatalf("deltas = %+v", d)
	}
	raw, ok := o.bundle.File(o.h.Run.ID, s10analyze.BundleDiff)
	if !ok {
		t.Fatalf("%s not written", s10analyze.BundleDiff)
	}
	var diff verdict.Diff
	if err := json.Unmarshal(raw, &diff); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(diff.CasesAdded, []string{"C-AC-2"}) || !slices.Equal(diff.CasesRemoved, []string{"C-old"}) {
		t.Fatalf("diff = %+v", diff)
	}
}

// AC-5 at stage level.
func TestStage_AC5_acceptedRiskRecordedAndOverallPass(t *testing.T) {
	sc := scenario{
		ACs: []string{"AC-1", "AC-3"}, Cases: casesFor("AC-1", "AC-3"),
		Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusPass), testOf("T3", "C-AC-3", common.TestStatusFail))},
		Logs:   map[string]string{"T3": "dial tcp 10.0.0.1:5432: connect: connection refused"},
		Facts: s10analyze.Facts{
			Thresholds:    thresholds,
			AcceptedRisks: []common.AcceptedRisk{{ACID: "AC-3", Reason: "db down for maintenance", Actor: "u-approver"}},
		},
	}
	o := run(t, sc)
	if o.ac(t, "AC-3").Status != common.AcStatusRisk {
		t.Fatalf("AC-3 = %+v, must stay risk", o.ac(t, "AC-3"))
	}
	if len(o.verdict.AcceptedRisks) != 1 || o.verdict.AcceptedRisks[0].ACID != "AC-3" || o.verdict.AcceptedRisks[0].Reason != "db down for maintenance" {
		t.Fatalf("acceptedRisks = %+v", o.verdict.AcceptedRisks)
	}
	if o.verdict.Overall != common.OverallPass {
		t.Fatalf("overall = %s, want pass", o.verdict.Overall)
	}
}

// AC-6 at stage level: the suite never ran.
func TestStage_AC6_noExecutedTestsIsRisk(t *testing.T) {
	sc := scenario{ACs: []string{"AC-1"}, Cases: casesFor("AC-1"), Facts: s10analyze.Facts{Thresholds: thresholds}}
	o := run(t, sc)
	ac := o.ac(t, "AC-1")
	if ac.Status != common.AcStatusRisk || ac.Reasons[0] != "no_executed_tests" || o.verdict.Overall != common.OverallRisk {
		t.Fatalf("AC-1 = %+v overall %s", ac, o.verdict.Overall)
	}
	if !strings.Contains(o.verdict.Notes, "09-execution.json") {
		t.Errorf("a note without artifacts must cite the bundle file: %q", o.verdict.Notes)
	}
}

// AC-7: persistence.
func TestStage_AC7_persistsVerdictCaseStatusesAndBundle(t *testing.T) {
	sc := scenario{
		ACs: []string{"AC-1", "AC-2"}, Cases: casesFor("AC-1", "AC-2"),
		Suites:   []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusPass), testOf("T2", "C-AC-2", common.TestStatusFail))},
		Logs:     map[string]string{"T2": "connection refused"},
		Facts:    s10analyze.Facts{Thresholds: thresholds, Reports: map[string]string{"api": "qa/t1/p-hos/FQA-1/pass1/api.json"}},
		Integrit: []common.IntegrityCheck{{Check: "assertion_density", Passed: false, Details: "T9 has none"}},
	}
	o := run(t, sc)
	stored, ok := o.store.Verdict(o.h.Run.ID)
	if !ok || !reflect.DeepEqual(stored, o.verdict) {
		t.Fatalf("stored verdict differs from the stage output:\n%+v\n%+v", stored, o.verdict)
	}
	if got := o.store.CaseStatuses(o.h.Run.ID); got["AC-1"] != common.AcStatusPass || got["AC-2"] != common.AcStatusRisk {
		t.Fatalf("case statuses = %v", got)
	}
	raw, ok := o.bundle.File(o.h.Run.ID, s10analyze.BundleVerdict)
	if !ok {
		t.Fatalf("%s not written", s10analyze.BundleVerdict)
	}
	var inBundle common.Verdict
	if err := json.Unmarshal(raw, &inBundle); err != nil || !reflect.DeepEqual(inBundle, o.verdict) {
		t.Fatalf("10-verdict.json differs from verdict.json (err %v)", err)
	}
	if _, has := o.bundle.File(o.h.Run.ID, s10analyze.BundleDiff); has {
		t.Errorf("a first pass has no diff file")
	}
	if !slices.Contains(o.verdict.EvidenceKeys, "qa/t1/p-hos/FQA-1/pass1/api.json") || len(o.verdict.Integrity) != 1 {
		t.Errorf("verdict = %+v", o.verdict)
	}
	if o.verdict.Overall != common.OverallRisk {
		t.Errorf("overall = %s: a failed integrity check and an environment failure are RISK", o.verdict.Overall)
	}
	if got := o.h.CurrentRun(); got.Status != common.RunStatusRisk {
		t.Errorf("run status = %s, the runner takes the overall from the S10 verdict", got.Status)
	}
}

func TestMemStore_secondSaveReplacesTheFirst(t *testing.T) {
	store := s10analyze.NewMemStore()
	for _, overall := range []common.Overall{common.OverallRisk, common.OverallPass} {
		if err := store.SaveVerdict(context.Background(), "p", common.Verdict{RunID: "r", Overall: overall}); err != nil {
			t.Fatal(err)
		}
	}
	if v, _ := store.Verdict("r"); v.Overall != common.OverallPass {
		t.Fatalf("second save must replace the first, got %s", v.Overall)
	}
}

func TestStage_analystFailureNeverDowngradesARedTest(t *testing.T) {
	for name, models := range map[string]*mockAnalyst{
		"model error":     {err: errors.New("503")},
		"budget exceeded": {err: fmt.Errorf("router: %w", ports.ErrBudgetExceeded)},
		"invalid json":    {err: fmt.Errorf("x: %w", ports.ErrInvalidJSON)},
	} {
		sc := scenario{
			ACs: []string{"AC-1"}, Cases: casesFor("AC-1"),
			Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusFail))},
			Logs:   map[string]string{"T1": "Have: 1 Expected: 2"}, Models: models, Facts: s10analyze.Facts{Thresholds: thresholds},
		}
		o := run(t, sc)
		if o.ac(t, "AC-1").Status != common.AcStatusFail || o.verdict.Overall != common.OverallFail || o.verdict.Classification["product"] != 1 {
			t.Errorf("%s: AC-1 %s overall %s classification %v, want fail/fail/product", name, o.ac(t, "AC-1").Status, o.verdict.Overall, o.verdict.Classification)
		}
		if models.calls != 1 {
			t.Errorf("%s: calls = %d", name, models.calls)
		}
	}
}

func TestAnalyst_errorsAndReasons(t *testing.T) {
	ambiguous := []s10analyze.Ambiguous{{Failure: verdict.Failure{Test: common.TestResult{ID: "T1"}}, ACIDs: []string{"AC-1"}}}
	acs := []s10analyze.ACText{{ID: "AC-1"}}
	budget := fmt.Errorf("router: %w", ports.ErrBudgetExceeded)
	if _, err := (s10analyze.Analyst{Models: &mockAnalyst{err: budget}}).Analyze(context.Background(), acs, ambiguous, nil); !errors.Is(err, ports.ErrBudgetExceeded) {
		t.Fatalf("err = %v, want the budget error to survive wrapping", err)
	}
	an, err := (s10analyze.Analyst{Models: &garbageModels{}}).Analyze(context.Background(), acs, ambiguous, nil)
	if !errors.Is(err, ports.ErrInvalidJSON) || an.CostUsdMicros != 77 {
		t.Fatalf("err = %v cost = %d, want invalid json with the call's cost kept", err, an.CostUsdMicros)
	}
	for name, tc := range map[string]struct {
		answers map[string]analystAnswer
		reason  string
		source  string
	}{
		"missing":         {nil, "analyst_missing", verdict.SourceFallback},
		"rejected":        {map[string]analystAnswer{"T1": {Class: "test_defect", Assertion: "a", Reasoning: "no citation"}}, "test_defect_rejected", verdict.SourceFallback},
		"invalid class":   {map[string]analystAnswer{"T1": {Class: "flaky", Assertion: "a", Reasoning: "AC-1"}}, "analyst_invalid_class: flaky", verdict.SourceFallback},
		"accepted":        {map[string]analystAnswer{"T1": {Class: "test_defect", Assertion: "a", Reasoning: "AC-1 is not what the test asserts"}}, "AC-1 is not what the test asserts", verdict.SourceAnalyst},
		"product default": {map[string]analystAnswer{"T1": {Class: "product", Assertion: "a"}}, "analyst: product failure", verdict.SourceAnalyst},
	} {
		an, err := (s10analyze.Analyst{Models: &mockAnalyst{answers: tc.answers}}).Analyze(context.Background(), acs, ambiguous, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := an.Classes["T1"]
		if !strings.HasPrefix(got.Reason, tc.reason) || got.Source != tc.source {
			t.Errorf("%s: %+v, want reason %q source %s", name, got, tc.reason, tc.source)
		}
	}
}

func TestStage_garbageReplyFromTheAnalystFallsBackToProduct(t *testing.T) {
	models := &garbageModels{}
	sc := scenario{
		ACs: []string{"AC-1"}, Cases: casesFor("AC-1"),
		Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusFail))},
		Logs:   map[string]string{"T1": "Have: 1 Expected: 2"}, Models: models, Facts: s10analyze.Facts{Thresholds: thresholds},
	}
	o := run(t, sc)
	if o.verdict.Classification["product"] != 1 || o.verdict.Overall != common.OverallFail {
		t.Fatalf("verdict = %+v", o.verdict)
	}
}

type garbageModels struct{ mockAnalyst }

func (g *garbageModels) Complete(context.Context, common.ModelRequest) (common.ModelResponse, error) {
	return common.ModelResponse{Text: "not json", CostUsdMicros: 77}, nil
}

func TestStage_analystClaimsAreValidated(t *testing.T) {
	tests := []struct {
		name   string
		answer analystAnswer
		want   common.Classification
	}{
		{"product", analystAnswer{Class: "product", Assertion: "x", Reasoning: "AC-1 broken"}, common.ClassProduct},
		{"test_defect citing AC and assertion", analystAnswer{Class: "test_defect", Assertion: "expects 30", Reasoning: "AC-1 says 3, the assertion expects 30"}, common.ClassTestDefect},
		{"test_defect citing another AC", analystAnswer{Class: "test_defect", Assertion: "expects 30", Reasoning: "AC-10 says 3"}, common.ClassProduct},
		{"test_defect without assertion", analystAnswer{Class: "test_defect", Assertion: " ", Reasoning: "AC-1 says 3"}, common.ClassProduct},
		{"claims a class the rules own", analystAnswer{Class: "flaky", Assertion: "x", Reasoning: "AC-1 flaky"}, common.ClassProduct},
	}
	for _, tc := range tests {
		sc := scenario{
			ACs: []string{"AC-1"}, Cases: casesFor("AC-1"),
			Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusFail))},
			Logs:   map[string]string{"T1": "Have: 3 Expected: 30"}, Models: &mockAnalyst{answers: map[string]analystAnswer{"T1": tc.answer}},
			Facts: s10analyze.Facts{Thresholds: thresholds},
		}
		o := run(t, sc)
		if got := o.verdict.Cases[0].Classification; got != tc.want {
			t.Errorf("%s: class = %s, want %s", tc.name, got, tc.want)
		}
		if tc.want == common.ClassTestDefect && (o.ac(t, "AC-1").Status != common.AcStatusRisk || o.verdict.Overall == common.OverallPass) {
			t.Errorf("%s: test_defect must be RISK, never PASS: %+v", tc.name, o.ac(t, "AC-1"))
		}
	}
}

func TestStage_analystNotesAreValidatedBeforeTheyReachTheVerdict(t *testing.T) {
	models := &mockAnalyst{
		answers: map[string]analystAnswer{"T1": {Class: "product", Assertion: "x", Reasoning: "AC-1 broken"}},
		notes:   map[string]string{"AC-1": "The assertion on the total failed, see junit.xml.", "AC-2": "Looks good.", "AC-99": "junit.xml unknown criterion"},
	}
	sc := scenario{
		ACs: []string{"AC-1", "AC-2"}, Cases: casesFor("AC-1", "AC-2"),
		Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusFail), testOf("T2", "C-AC-2", common.TestStatusPass))},
		Logs:   map[string]string{"T1": "Have: 1 Expected: 2"}, Models: models, Facts: s10analyze.Facts{Thresholds: thresholds},
	}
	o := run(t, sc)
	if !strings.Contains(o.verdict.Notes, "AC-1: The assertion on the total failed, see junit.xml.") {
		t.Errorf("valid analyst note dropped: %q", o.verdict.Notes)
	}
	if strings.Contains(o.verdict.Notes, "Looks good") || strings.Contains(o.verdict.Notes, "AC-99") {
		t.Errorf("a note without an artifact, or for an unknown AC, must not reach the verdict: %q", o.verdict.Notes)
	}
	if !strings.Contains(o.verdict.Notes, "AC-2: pass; evidence junit.xml") {
		t.Errorf("AC-2 must get the deterministic note: %q", o.verdict.Notes)
	}
}

func TestStage_environmentProbeFailureClassifiesAssertionNoise(t *testing.T) {
	cases := casesFor("AC-1")
	cases[0].Environment = "local-compose"
	sc := scenario{
		ACs: []string{"AC-1"}, Cases: cases,
		Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusFail))},
		Probes: []common.EnvProbe{{Environment: "local-compose", Phase: "before", OK: false, Detail: "healthz 503"}},
		Logs:   map[string]string{"T1": "Have: 0 Expected: 1"}, Facts: s10analyze.Facts{Thresholds: thresholds},
	}
	o := run(t, sc)
	if o.verdict.Cases[0].Classification != common.ClassEnvironment || o.verdict.Overall != common.OverallRisk {
		t.Fatalf("verdict = %+v", o.verdict)
	}
}

func TestStage_flakeScoreFromTheFactsAndExecutorAttempts(t *testing.T) {
	t1 := testOf("T1", "C-AC-1", common.TestStatusFail)
	t1.Attempts = []common.Attempt{{N: 1, Status: common.TestStatusFail, Error: "a"}, {N: 2, Status: common.TestStatusFail, Error: "b"}}
	sc := scenario{
		ACs: []string{"AC-1"}, Cases: casesFor("AC-1"), Suites: []common.SuiteResult{suiteOf("gotest-unit", t1)},
		Logs:  map[string]string{"T1": "assert 1 == 2"},
		Facts: s10analyze.Facts{Thresholds: thresholds, FlakeScores: map[string]float64{"T1": 0.6}},
	}
	o := run(t, sc)
	if o.verdict.Cases[0].Classification != common.ClassFlaky {
		t.Fatalf("class = %s, want flaky from flakeScore 0.6 > 0.2 with disagreeing attempts", o.verdict.Cases[0].Classification)
	}
}

func TestStage_proposedAndDeclinedCriteriaAreOutOfScope(t *testing.T) {
	tk := ticketWith("AC-1", "AC-2", "AC-3")
	tk.AcceptanceCriteria[1].Tags = []string{"proposed"}
	tk.AcceptanceCriteria[2].Tags = []string{"declined"}
	sc := scenario{
		Ticket: &tk, Cases: casesFor("AC-1"),
		Suites: []common.SuiteResult{suiteOf("gotest-unit", testOf("T1", "C-AC-1", common.TestStatusPass))},
		Facts:  s10analyze.Facts{Thresholds: thresholds},
	}
	o := run(t, sc)
	if len(o.verdict.PerAC) != 1 || o.verdict.Overall != common.OverallPass {
		t.Fatalf("perAc = %+v overall %s", o.verdict.PerAC, o.verdict.Overall)
	}
}

func TestStage_sourceFailureFailsTheStageAndStoresNothing(t *testing.T) {
	store := s10analyze.NewMemStore()
	stage, err := s10analyze.New(s10analyze.Deps{Store: store, Source: source{err: errors.New("db down")}}, s10analyze.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if stage.ID() != common.StageS10 {
		t.Fatalf("ID = %s", stage.ID())
	}
	tk := ticketWith("AC-1")
	h := pipelinetest.Run(t, tk, stage)
	row, ok := h.Row(common.StageS10)
	if !ok || row.Status != common.StageStatusFail {
		t.Fatalf("S10 row = %+v ok=%v, want fail", row, ok)
	}
	if _, stored := store.Verdict(h.Run.ID); stored {
		t.Fatal("a failed stage must not leave a verdict")
	}
}

func TestNew_reportsEveryMissingDependency(t *testing.T) {
	_, err := s10analyze.New(s10analyze.Deps{}, s10analyze.Options{})
	if err == nil || !strings.Contains(err.Error(), "Store") || !strings.Contains(err.Error(), "Source") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnalyst_requestCarriesPromptSchemaAndOnlyRedactedBoundedLogs(t *testing.T) {
	a := s10analyze.Analyst{Models: &mockAnalyst{}, RunID: "run-1"}
	long := strings.Repeat("x", 9000)
	req, err := a.Request(
		[]s10analyze.ACText{{ID: "AC-1", Text: "Given a when b then c"}},
		[]s10analyze.Ambiguous{{
			Failure: verdict.Failure{Test: common.TestResult{ID: "T1", Name: "T1", Attempts: []common.Attempt{{N: 1, Status: common.TestStatusFail, Error: "boom"}}}, Log: long},
			CaseID:  "C1", ACIDs: []string{"AC-1"},
		}},
		[]string{"junit.xml"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if req.Logical != "qa-analyst" || req.System != s10prompt.Prompt || req.JSONSchema == nil || req.RunID != "run-1" || req.Stage != common.StageS10 {
		t.Fatalf("request = %+v", req)
	}
	var in struct {
		Failures []struct{ Log string } `json:"failures"`
		Evidence []string               `json:"evidence"`
	}
	if err := json.Unmarshal([]byte(req.Messages[0].Content), &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Failures[0].Log) > 4100 || !strings.HasSuffix(in.Failures[0].Log, "[truncated]") || in.Evidence[0] != "junit.xml" {
		t.Fatalf("log length %d, evidence %v", len(in.Failures[0].Log), in.Evidence)
	}
	var schema map[string]any
	if err := json.Unmarshal([]byte(*req.JSONSchema), &schema); err != nil {
		t.Fatalf("reply schema is not JSON: %v", err)
	}
}

func TestPrompt_describesTheContract(t *testing.T) {
	for _, want := range []string{"name: S10-analyze", "model: qa-analyst", "product", "test_defect", "60 words", "evidence", "never downgraded"} {
		if !strings.Contains(s10prompt.Prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}
