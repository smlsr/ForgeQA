package verdict_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

var junit = common.ArtifactRef{Kind: "junit", Key: "qa/t1/p-hos/FQA-1/pass1/junit.xml"}

func suite(skill string, tests ...common.TestResult) common.SuiteResult {
	return common.SuiteResult{SkillKey: skill, Status: common.TestStatusPass, Artifacts: []common.ArtifactRef{junit}, Tests: tests}
}

func passed(id, caseID string) common.TestResult {
	return common.TestResult{ID: id, CaseID: caseID, Name: id, Status: common.TestStatusPass}
}

func failedTest(id, caseID string) common.TestResult {
	return common.TestResult{ID: id, CaseID: caseID, Name: id, Status: common.TestStatusFail}
}

func plan(acs ...string) []common.TestCase {
	var out []common.TestCase
	for _, ac := range acs {
		out = append(out, common.TestCase{ID: "C-" + ac, ACIDs: []string{ac}, Kind: common.TestKindUnit, SkillKey: "gotest-unit"})
	}
	return out
}

func base(acs ...string) verdict.Input {
	return verdict.Input{
		RunID: "run-1", ProjectID: "p-hos", TicketRef: "FQA-1", Pass: 1, ACs: acs, Cases: plan(acs...),
		Thresholds: thresholds, CostUsdMicros: 5000,
	}
}

func acStatus(t *testing.T, v common.Verdict, ac string) common.AcResult {
	t.Helper()
	for _, r := range v.PerAC {
		if r.ACID == ac {
			return r
		}
	}
	t.Fatalf("no perAc entry for %s in %+v", ac, v.PerAC)
	return common.AcResult{}
}

func gate(t *testing.T, v common.Verdict, name string) common.Gate {
	t.Helper()
	for _, g := range v.Gates {
		if g.Name == name {
			return g
		}
	}
	t.Fatalf("no gate %s in %+v", name, v.Gates)
	return common.Gate{}
}

func TestCompute_allPass(t *testing.T) {
	in := base("AC-1", "AC-2")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"), passed("T2", "C-AC-2"))}
	in.EvidenceRules = map[string][]string{"gotest-unit": {"junit"}}
	r := verdict.Compute(in).Verdict
	if r.Overall != common.OverallPass {
		t.Fatalf("overall = %s, want pass: %+v", r.Overall, r)
	}
	for _, ac := range r.PerAC {
		if ac.Status != common.AcStatusPass || !slices.Equal(ac.EvidenceKeys, []string{junit.Key}) {
			t.Errorf("%s = %+v", ac.ACID, ac)
		}
	}
	if len(r.Cases) != 2 || r.Cases[0].Status != common.TestStatusPass || r.Cases[0].ACID != "AC-1" {
		t.Errorf("cases = %+v", r.Cases)
	}
	if r.Classification != nil || r.Deltas != nil || r.AcceptedRisks != nil {
		t.Errorf("a clean first pass has no classification, deltas or accepted risks: %+v", r)
	}
	if !strings.Contains(r.Notes, "AC-1: pass; evidence junit.xml") {
		t.Errorf("notes = %q", r.Notes)
	}
}

// AC-2: a flaky failure is RISK and a product failure is FAIL, for the overall too.
func TestCompute_AC2_flakyIsRiskProductIsFail(t *testing.T) {
	flaky := common.TestResult{ID: "T2", CaseID: "C-AC-2", Name: "T2", Status: common.TestStatusFail, Attempts: []common.Attempt{
		{N: 1, Status: common.TestStatusFail}, {N: 2, Status: common.TestStatusPass},
	}}
	in := base("AC-1", "AC-2")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"), flaky)}
	in.Classes = map[string]verdict.Classified{"T2": {TestID: "T2", Class: common.ClassFlaky, Reason: "flaky.passed_on_retry", Source: verdict.SourceRule}}
	in.AnalystNotes = map[string]string{"AC-2": "Failed once and passed on retry; see junit.xml attempt 2."}
	got := verdict.Compute(in).Verdict
	ac2 := acStatus(t, got, "AC-2")
	if ac2.Status != common.AcStatusRisk || !slices.Contains(ac2.Reasons, "flaky:T2") {
		t.Fatalf("AC-2 = %+v, want risk flaky:T2", ac2)
	}
	if got.Overall != common.OverallRisk {
		t.Fatalf("overall = %s, want risk", got.Overall)
	}
	if !strings.Contains(got.Notes, "AC-2: Failed once and passed on retry; see junit.xml attempt 2.") {
		t.Errorf("analyst note citing junit.xml was not kept: %q", got.Notes)
	}
	if got.Classification["flaky"] != 1 {
		t.Errorf("classification = %v", got.Classification)
	}

	in.Classes = map[string]verdict.Classified{"T2": {TestID: "T2", Class: common.ClassProduct, Reason: "assertion", Source: verdict.SourceAnalyst}}
	got = verdict.Compute(in).Verdict
	if acStatus(t, got, "AC-2").Status != common.AcStatusFail || got.Overall != common.OverallFail {
		t.Fatalf("product class: AC-2 %s overall %s, want fail/fail", acStatus(t, got, "AC-2").Status, got.Overall)
	}
}

func TestCompute_flipWithPassingFinalStatusIsStillRisk(t *testing.T) {
	flip := common.TestResult{ID: "T1", CaseID: "C-AC-1", Name: "T1", Status: common.TestStatusPass, Attempts: []common.Attempt{
		{N: 1, Status: common.TestStatusFail}, {N: 2, Status: common.TestStatusPass},
	}}
	in := base("AC-1")
	in.Suites = []common.SuiteResult{suite("gotest-unit", flip)}
	got := verdict.Compute(in).Verdict
	if acStatus(t, got, "AC-1").Status != common.AcStatusRisk || got.Overall != common.OverallRisk {
		t.Fatalf("a test that passed only on retry must not be PASS: %+v", got.PerAC)
	}
	if got.Classification["flaky"] != 1 {
		t.Errorf("classification = %v, want one flaky", got.Classification)
	}
}

// AC-3: a failed block gate fails the run although every AC passed.
func TestCompute_AC3_coverageGateBlocksEvenWhenEveryAcPasses(t *testing.T) {
	in := base("AC-1")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"))}
	in.Measurements.CoverageChangedPct = verdict.Float(72)
	got := verdict.Compute(in).Verdict
	if acStatus(t, got, "AC-1").Status != common.AcStatusPass {
		t.Fatalf("AC-1 must pass: %+v", got.PerAC)
	}
	g := gate(t, got, "coverageChangedPct")
	if g.Value != 72 || g.Threshold != 80 || g.Passed || g.Severity != common.GateSeverityFail {
		t.Fatalf("gate = %+v", g)
	}
	if got.Overall != common.OverallFail {
		t.Fatalf("overall = %s, want fail", got.Overall)
	}
}

// AC-5: an approved risk stays RISK in perAc, is recorded, and lets the overall pass.
func TestCompute_AC5_acceptedRiskIsRecordedAndNotHidden(t *testing.T) {
	flaky := common.TestResult{ID: "T3", CaseID: "C-AC-3", Name: "T3", Status: common.TestStatusFail}
	in := base("AC-1", "AC-3")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"), flaky)}
	in.Classes = map[string]verdict.Classified{"T3": {TestID: "T3", Class: common.ClassEnvironment, Reason: "environment.dns", Source: verdict.SourceRule}}
	in.Accepted = []common.AcceptedRisk{
		{ACID: "AC-3", Reason: "staging DNS is flaky this week", Actor: "u-approver"},
		{ACID: "AC-1", Reason: "ignored: AC-1 passed", Actor: "u-approver"},
	}
	got := verdict.Compute(in).Verdict
	ac3 := acStatus(t, got, "AC-3")
	if ac3.Status != common.AcStatusRisk || !slices.Contains(ac3.Reasons, verdict.ReasonAcceptedRisk) {
		t.Fatalf("AC-3 = %+v, want risk and accepted_risk reason", ac3)
	}
	want := []common.AcceptedRisk{{ACID: "AC-3", Reason: "staging DNS is flaky this week", Actor: "u-approver"}}
	if !reflect.DeepEqual(got.AcceptedRisks, want) {
		t.Fatalf("acceptedRisks = %+v, want %+v", got.AcceptedRisks, want)
	}
	if got.Overall != common.OverallPass {
		t.Fatalf("overall = %s, want pass when the only RISK is accepted", got.Overall)
	}

	in.Measurements.MutationScore = verdict.Float(40)
	if got = verdict.Compute(in).Verdict; got.Overall != common.OverallRisk {
		t.Fatalf("overall = %s, want risk when something else is RISK too", got.Overall)
	}
}

func TestCompute_acceptanceDoesNotRescueAFailedAC(t *testing.T) {
	in := base("AC-1")
	in.Suites = []common.SuiteResult{suite("gotest-unit", failedTest("T1", "C-AC-1"))}
	in.Accepted = []common.AcceptedRisk{{ACID: "AC-1", Reason: "r", Actor: "u"}}
	got := verdict.Compute(in).Verdict
	if got.Overall != common.OverallFail || len(got.AcceptedRisks) != 0 {
		t.Fatalf("overall %s accepted %+v, want fail and none recorded", got.Overall, got.AcceptedRisks)
	}
}

// AC-6: no executed test means RISK with the reason no_executed_tests.
func TestCompute_AC6_noExecutedTestsIsRisk(t *testing.T) {
	skipped := common.TestResult{ID: "T1", CaseID: "C-AC-1", Name: "T1", Status: common.TestStatusSkipped}
	for name, suites := range map[string][]common.SuiteResult{
		"suite skipped for budget": {suite("gotest-unit", skipped)},
		"no suite ran at all":      nil,
	} {
		in := base("AC-1")
		in.Suites = suites
		got := verdict.Compute(in).Verdict
		ac := acStatus(t, got, "AC-1")
		if ac.Status != common.AcStatusRisk || ac.Reasons[0] != verdict.ReasonNoExecutedTests {
			t.Errorf("%s: AC-1 = %+v, want risk no_executed_tests", name, ac)
		}
		if got.Overall != common.OverallRisk {
			t.Errorf("%s: overall = %s, want at most risk", name, got.Overall)
		}
	}
	in := base("AC-1")
	in.Cases = nil
	if got := verdict.Compute(in).Verdict; acStatus(t, got, "AC-1").Reasons[0] != verdict.ReasonNoExecutedTests {
		t.Errorf("an AC with no case must be no_executed_tests: %+v", got.PerAC)
	}
}

func TestCompute_perACRules(t *testing.T) {
	two := common.TestCase{ID: "C-AC-1b", ACIDs: []string{"AC-1"}, Kind: common.TestKindUnit}
	tests := []struct {
		name   string
		mod    func(*verdict.Input)
		status common.AcStatus
		reason string
	}{
		{"missing required evidence", func(in *verdict.Input) {
			in.EvidenceRules = map[string][]string{"gotest-unit": {"junit", "coverage"}}
		}, common.AcStatusRisk, "missing_evidence:gotest-unit:coverage"},
		{"a second mapped case never ran", func(in *verdict.Input) { in.Cases = append(in.Cases, two) }, common.AcStatusRisk, "case_not_executed:C-AC-1b"},
		{"skipped test", func(in *verdict.Input) {
			in.Suites[0].Tests = append(in.Suites[0].Tests, common.TestResult{ID: "T9", CaseID: "C-AC-1", Status: common.TestStatusSkipped})
		}, common.AcStatusRisk, "skipped:T9"},
		{"rtm maps a further case", func(in *verdict.Input) {
			in.RTM = []common.RTMEntry{{ACID: "AC-1", CaseIDs: []string{"C-extra"}}}
		}, common.AcStatusRisk, "case_not_executed:C-extra"},
		{"error status without class is product", func(in *verdict.Input) {
			in.Suites[0].Tests[0].Status = common.TestStatusError
		}, common.AcStatusFail, "product:T1"},
		{"infra", func(in *verdict.Input) {
			in.Suites[0].Tests[0].Status = common.TestStatusFail
			in.Classes = map[string]verdict.Classified{"T1": {TestID: "T1", Class: common.ClassInfra}}
		}, common.AcStatusRisk, "infra:T1"},
		{"test_defect is never PASS", func(in *verdict.Input) {
			in.Suites[0].Tests[0].Status = common.TestStatusFail
			in.Classes = map[string]verdict.Classified{"T1": {TestID: "T1", Class: common.ClassTestDefect}}
		}, common.AcStatusRisk, "test_defect:T1"},
	}
	for _, tc := range tests {
		in := base("AC-1")
		in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"))}
		tc.mod(&in)
		ac := acStatus(t, verdict.Compute(in).Verdict, "AC-1")
		if ac.Status != tc.status || !slices.Contains(ac.Reasons, tc.reason) {
			t.Errorf("%s: AC-1 = %+v, want %s with %s", tc.name, ac, tc.status, tc.reason)
		}
	}
}

func TestCompute_unmappedFailuresStillMoveTheOverall(t *testing.T) {
	in := base("AC-1")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"), failedTest("REG-1", "C-regression"))}
	if got := verdict.Compute(in).Verdict; got.Overall != common.OverallFail {
		t.Fatalf("a failed regression test must fail the run, overall = %s", got.Overall)
	}
	in.Classes = map[string]verdict.Classified{"REG-1": {TestID: "REG-1", Class: common.ClassFlaky}}
	if got := verdict.Compute(in).Verdict; got.Overall != common.OverallRisk {
		t.Fatalf("a flaky regression test is risk, overall = %s", got.Overall)
	}
}

func TestCompute_overallInputsThatCapAtRisk(t *testing.T) {
	for name, mod := range map[string]func(*verdict.Input){
		"budget stopped":   func(in *verdict.Input) { in.BudgetStopped = true },
		"assumptions":      func(in *verdict.Input) { in.Assumptions = []string{"assumed staging seed"} },
		"integrity failed": func(in *verdict.Input) { in.Integrity = []common.IntegrityCheck{{Check: "assertion_density", Passed: false}} },
		"risk gate":        func(in *verdict.Input) { in.Measurements.MutationScore = verdict.Float(10) },
		"no ACs at all":    func(in *verdict.Input) { in.ACs, in.Cases = nil, nil },
	} {
		in := base("AC-1")
		in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"))}
		mod(&in)
		if got := verdict.Compute(in).Verdict.Overall; got != common.OverallRisk {
			t.Errorf("%s: overall = %s, want risk", name, got)
		}
	}
}

func TestCompute_failBeatsRisk(t *testing.T) {
	in := base("AC-1")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"))}
	in.BudgetStopped = true
	in.Measurements.ZapHigh = verdict.Int(2)
	if got := verdict.Compute(in).Verdict.Overall; got != common.OverallFail {
		t.Fatalf("overall = %s, want fail", got)
	}
}

func TestCompute_isDeterministicAndSerializesToTheSchemaShape(t *testing.T) {
	in := base("AC-1", "AC-2", "AC-3")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"), failedTest("T2", "C-AC-2"), failedTest("T3", "C-AC-3"))}
	in.Classes = map[string]verdict.Classified{
		"T2": {TestID: "T2", Class: common.ClassFlaky}, "T3": {TestID: "T3", Class: common.ClassInfra},
	}
	in.Previous = &verdict.Snapshot{Tests: map[string]common.TestStatus{"T1": common.TestStatusPass}, Cases: []string{"C-AC-1"}}
	in.Reports = map[string]string{"api": "qa/t1/p-hos/FQA-1/pass1/api.json"}
	first, _ := json.Marshal(verdict.Compute(in).Verdict)
	for i := 0; i < 20; i++ {
		again, _ := json.Marshal(verdict.Compute(in).Verdict)
		if string(again) != string(first) {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, again)
		}
	}
	var back common.Verdict
	if err := json.Unmarshal(first, &back); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(back.EvidenceKeys, "qa/t1/p-hos/FQA-1/pass1/api.json") {
		t.Errorf("evidenceKeys = %v, want the report key", back.EvidenceKeys)
	}
}

// AC-7 (gates): every gate, pass and fail side.
func TestGates_AC7_everyGate(t *testing.T) {
	pass := verdict.Measurements{
		CoverageChangedPct: verdict.Float(80), MutationScore: verdict.Float(60), AssertionDensity: verdict.Float(1.0 / 12),
		A11ySerious: verdict.Int(0), SpectralErrors: verdict.Int(0), APIBreaking: verdict.Int(0), ZapHigh: verdict.Int(0),
		SecurityHigh: verdict.Int(0), VoiceWER: verdict.Float(0.15), VoiceJudge: verdict.Float(4),
		K6: []verdict.K6Threshold{{Name: "http_req_duration:p(95)<500", Value: 420, Limit: 500, Passed: true}},
	}
	for _, g := range verdict.Gates(thresholds, pass, nil, nil) {
		if !g.Passed {
			t.Errorf("at the threshold %s must pass: %+v", g.Name, g)
		}
	}
	if n := len(verdict.Gates(thresholds, pass, nil, nil)); n != 11 {
		t.Fatalf("gates = %d, want 11", n)
	}
	if n := len(verdict.Gates(thresholds, verdict.Measurements{}, nil, nil)); n != 0 {
		t.Fatalf("unmeasured gates must be omitted, got %d", n)
	}

	failing := verdict.Measurements{
		CoverageChangedPct: verdict.Float(72), MutationScore: verdict.Float(59), AssertionDensity: verdict.Float(0.05),
		A11ySerious: verdict.Int(1), SpectralErrors: verdict.Int(2), APIBreaking: verdict.Int(1), ZapHigh: verdict.Int(1),
		SecurityHigh: verdict.Int(3), VoiceWER: verdict.Float(0.2), VoiceJudge: verdict.Float(3.5),
		K6: []verdict.K6Threshold{{Name: "http_req_failed:rate<0.01", Value: 0.05, Limit: 0.01, Passed: false}},
	}
	wantSev := map[string]common.GateSeverity{
		"coverageChangedPct": common.GateSeverityFail, "mutationScore": common.GateSeverityRisk, "assertionDensity": common.GateSeverityRisk,
		"a11ySerious": common.GateSeverityFail, "spectralErrors": common.GateSeverityFail, "apiBreaking": common.GateSeverityFail,
		"zapHigh": common.GateSeverityFail, "securityHigh": common.GateSeverityFail, "voiceWerMax": common.GateSeverityFail,
		"voiceJudgeMin": common.GateSeverityFail, "k6:http_req_failed:rate<0.01": common.GateSeverityFail,
	}
	gates := verdict.Gates(thresholds, failing, nil, nil)
	if len(gates) != len(wantSev) {
		t.Fatalf("gates = %d, want %d", len(gates), len(wantSev))
	}
	for _, g := range gates {
		if g.Passed || g.Severity != wantSev[g.Name] {
			t.Errorf("%s = %+v, want failed with severity %s", g.Name, g, wantSev[g.Name])
		}
	}
	if g := gates[0]; g.Name != "coverageChangedPct" || g.Value != 72 || g.Threshold != 80 {
		t.Errorf("first gate = %+v", g)
	}
}

func TestGates_apiBreakingLabelPolicyAndOverrides(t *testing.T) {
	m := verdict.Measurements{APIBreaking: verdict.Int(2)}
	if g := verdict.Gates(thresholds, m, []string{"api:breaking-approved"}, nil)[0]; !g.Passed {
		t.Errorf("api:breaking-approved must pass the gate: %+v", g)
	}
	if g := verdict.Gates(thresholds, m, []string{"other"}, nil)[0]; g.Passed || g.Severity != common.GateSeverityFail {
		t.Errorf("breaking change without the label must block: %+v", g)
	}
	riskPolicy := thresholds
	riskPolicy.APIBreaking = common.APIBreakingPolicyRisk
	if g := verdict.Gates(riskPolicy, m, nil, nil)[0]; g.Severity != common.GateSeverityRisk {
		t.Errorf("thresholds.apiBreaking=risk must make it a risk gate: %+v", g)
	}
	g := verdict.Gates(thresholds, verdict.Measurements{CoverageChangedPct: verdict.Float(10)}, nil,
		map[string]common.GateSeverity{"coverageChangedPct": common.GateSeverityRisk})[0]
	if g.Severity != common.GateSeverityRisk {
		t.Errorf("policy override ignored: %+v", g)
	}
	in := base("AC-1")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"))}
	in.Measurements.CoverageChangedPct = verdict.Float(10)
	in.Severity = map[string]common.GateSeverity{"coverageChangedPct": common.GateSeverityRisk}
	if got := verdict.Compute(in).Verdict.Overall; got != common.OverallRisk {
		t.Errorf("a failed risk gate is RISK, overall = %s", got)
	}
}

// AC-4: newly failing / newly passing, numeric deltas.
func TestDiff_AC4_newlyFailingAndNewlyPassing(t *testing.T) {
	cov1, cov2 := 70.0, 82.5
	prev := verdict.Snapshot{
		Tests: map[string]common.TestStatus{"X": common.TestStatusPass, "Y": common.TestStatusFail, "Z": common.TestStatusFail, "K": common.TestStatusPass},
		Cases: []string{"C1", "C2"}, CoverageChangedPct: &cov1, CostUsdMicros: 4000,
	}
	cur := verdict.Snapshot{
		Tests: map[string]common.TestStatus{"X": common.TestStatusFail, "Y": common.TestStatusPass, "Z": common.TestStatusError, "K": common.TestStatusPass, "N": common.TestStatusFail},
		Cases: []string{"C2", "C3"}, CoverageChangedPct: &cov2, CostUsdMicros: 9500,
	}
	d := verdict.Compare(prev, cur, []string{"K", "K"})
	if !slices.Equal(d.NewlyFailing, []string{"X"}) || !slices.Equal(d.NewlyPassing, []string{"Y"}) || !slices.Equal(d.StillFailing, []string{"Z"}) {
		t.Fatalf("diff = %+v", d)
	}
	if !slices.Equal(d.CasesAdded, []string{"C3"}) || !slices.Equal(d.CasesRemoved, []string{"C1"}) || !slices.Equal(d.Flakes, []string{"K"}) {
		t.Fatalf("cases/flakes = %+v", d)
	}
	if d.CoverageDeltaPct != 12.5 || d.CostDeltaUsdMicros != 5500 {
		t.Fatalf("deltas = %v %v", d.CoverageDeltaPct, d.CostDeltaUsdMicros)
	}
	dl := d.Deltas()
	if !slices.Equal(dl.NewlyFailing, []string{"X"}) || !slices.Equal(dl.NewlyPassing, []string{"Y"}) || dl.CoverageDeltaPct != 12.5 || dl.CostDeltaUsdMicros != 5500 {
		t.Fatalf("Deltas() = %+v", dl)
	}
}

func TestDiff_AC4_computeFillsVerdictDeltas(t *testing.T) {
	cov := 70.0
	in := base("AC-1", "AC-2")
	in.Suites = []common.SuiteResult{suite("gotest-unit", failedTest("X", "C-AC-1"), passed("Y", "C-AC-2"))}
	in.CostUsdMicros = 9000
	in.Measurements.CoverageChangedPct = verdict.Float(75)
	in.Previous = &verdict.Snapshot{
		Tests: map[string]common.TestStatus{"X": common.TestStatusPass, "Y": common.TestStatusFail}, Cases: []string{"C-AC-1", "C-AC-2"},
		CoverageChangedPct: &cov, CostUsdMicros: 4000,
	}
	res := verdict.Compute(in)
	d := res.Verdict.Deltas
	if d == nil || !slices.Equal(d.NewlyFailing, []string{"X"}) || !slices.Equal(d.NewlyPassing, []string{"Y"}) {
		t.Fatalf("deltas = %+v", d)
	}
	if d.CoverageDeltaPct != 5 || d.CostDeltaUsdMicros != 5000 || res.Diff == nil {
		t.Fatalf("deltas = %+v diff %+v", d, res.Diff)
	}
}

func TestSnapshotOf(t *testing.T) {
	s := verdict.SnapshotOf([]common.SuiteResult{suite("s", passed("A", "C1"), failedTest("B", "C2"))}, plan("AC-1"), nil, 7)
	if s.Tests["A"] != common.TestStatusPass || s.Tests["B"] != common.TestStatusFail || !slices.Equal(s.Cases, []string{"C-AC-1"}) || s.CostUsdMicros != 7 {
		t.Fatalf("snapshot = %+v", s)
	}
}

// AC-7 (note validation).
func TestValidateNote_AC7(t *testing.T) {
	names := verdict.ArtifactNames([]common.ArtifactRef{junit, {Kind: "video", Key: "qa/t1/x/clip.webm"}, {Kind: "a", Key: "k"}})
	long := strings.Repeat("word ", 61) + "junit.xml"
	exactly60 := strings.Repeat("word ", 59) + "junit.xml"
	for _, tc := range []struct {
		name string
		note string
		want error
	}{
		{"cites file name", "Failed on first try, passed on retry; see junit.xml.", nil},
		{"cites file name without extension", "see the junit report", nil},
		{"cites the key", "see qa/t1/p-hos/FQA-1/pass1/junit.xml", nil},
		{"cites the kind", "video shows the timeout", nil},
		{"case insensitive", "See JUnit.XML", nil},
		{"exactly 60 words", exactly60, nil},
		{"61 words", long, verdict.ErrNoteTooLong},
		{"empty", "  ", verdict.ErrNoteEmpty},
		{"no artifact", "The assertion failed because the total was wrong.", verdict.ErrNoteNoEvidence},
		{"substring is not a citation", "the junitxml thing", verdict.ErrNoteNoEvidence},
		{"short labels are ignored", "a k", verdict.ErrNoteNoEvidence},
	} {
		err := verdict.ValidateNote(tc.note, names)
		if tc.want == nil && err != nil || tc.want != nil && !strings.Contains(errString(err), errString(tc.want)) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestCompute_AC7_invalidAnalystNoteFallsBackToTheDeterministicOne(t *testing.T) {
	in := base("AC-1", "AC-2")
	in.Suites = []common.SuiteResult{suite("gotest-unit", passed("T1", "C-AC-1"), failedTest("T2", "C-AC-2"))}
	in.Classes = map[string]verdict.Classified{"T2": {TestID: "T2", Class: common.ClassProduct}}
	in.AnalystNotes = map[string]string{
		"AC-1": "Looks fine to me.",
		"AC-2": strings.Repeat("blah ", 70) + "junit.xml",
	}
	res := verdict.Compute(in)
	for _, ac := range []string{"AC-1", "AC-2"} {
		if res.NoteErrors[ac] == nil {
			t.Errorf("%s: note error missing", ac)
		}
	}
	if !strings.Contains(res.Verdict.Notes, "AC-2: fail (product:T2); evidence junit.xml") || strings.Contains(res.Verdict.Notes, "blah") {
		t.Errorf("notes = %q", res.Verdict.Notes)
	}
	for _, line := range strings.Split(res.Verdict.Notes, "\n") {
		if n := len(strings.Fields(line)); n > verdict.MaxNoteWords+1 {
			t.Errorf("note line has %d words: %q", n, line)
		}
	}
}

func TestCompute_noteCitesBundleFileWhenNothingRan(t *testing.T) {
	in := base("AC-1")
	in.EvidenceNames = []string{"09-execution.json"}
	in.AnalystNotes = map[string]string{"AC-1": "Nothing executed, see 09-execution.json."}
	res := verdict.Compute(in)
	if res.NoteErrors["AC-1"] != nil || !strings.Contains(res.Verdict.Notes, "see 09-execution.json") {
		t.Fatalf("notes %q err %v", res.Verdict.Notes, res.NoteErrors)
	}
}
