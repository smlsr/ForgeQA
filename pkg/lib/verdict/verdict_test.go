package verdict_test

import (
	"context"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

func TestVerdict_AC2_flakyOnlyFailureIsRiskAndProductIsFail(t *testing.T) {
	t.Run("flaky passed on retry", func(t *testing.T) {
		res := compute(t, input([]string{"AC-2"}, retried("AC-2")))
		a := perAC(t, res.Verdict, "AC-2")
		if a.Status != common.AcStatusRisk {
			t.Fatalf("AC-2 = %s, want risk (%v)", a.Status, a.Reasons)
		}
		if !hasReason(a, "flaky:") {
			t.Errorf("reasons %v do not say flaky", a.Reasons)
		}
		if !hasReason(a, "note: ") || !strings.Contains(strings.Join(a.Reasons, "|"), "junit.xml") {
			t.Errorf("reasons %v carry no note citing junit.xml", a.Reasons)
		}
		if res.Verdict.Overall != common.OverallRisk {
			t.Errorf("overall = %s, want risk", res.Verdict.Overall)
		}
		if res.Verdict.Classification["flaky"] != 1 {
			t.Errorf("classification = %v", res.Verdict.Classification)
		}
	})
	t.Run("flaky with a failing final status", func(t *testing.T) {
		res := compute(t, input([]string{"AC-2"}, failing("AC-2", common.ClassFlaky)))
		if got := perAC(t, res.Verdict, "AC-2").Status; got != common.AcStatusRisk || res.Verdict.Overall != common.OverallRisk {
			t.Fatalf("AC-2 = %s, overall = %s, want risk and risk", got, res.Verdict.Overall)
		}
	})
	t.Run("product", func(t *testing.T) {
		res := compute(t, input([]string{"AC-2"}, failing("AC-2", common.ClassProduct)))
		if got := perAC(t, res.Verdict, "AC-2").Status; got != common.AcStatusFail || res.Verdict.Overall != common.OverallFail {
			t.Fatalf("AC-2 = %s, overall = %s, want fail and fail", got, res.Verdict.Overall)
		}
	})
	t.Run("environment infra and test_defect are risk", func(t *testing.T) {
		for _, c := range []common.Classification{common.ClassEnvironment, common.ClassInfra, common.ClassTestDefect} {
			res := compute(t, input([]string{"AC-2"}, failing("AC-2", c)))
			if got := perAC(t, res.Verdict, "AC-2").Status; got != common.AcStatusRisk || res.Verdict.Overall != common.OverallRisk {
				t.Errorf("%s: AC-2 = %s, overall = %s, want risk and risk", c, got, res.Verdict.Overall)
			}
		}
	})
	t.Run("a product failure beats a flaky one on the same criterion", func(t *testing.T) {
		a, b := failing("AC-2", common.ClassProduct), retried("AC-2")
		b.ID = "t-AC-2-b"
		res := compute(t, input([]string{"AC-2"}, a, b))
		if got := perAC(t, res.Verdict, "AC-2").Status; got != common.AcStatusFail {
			t.Fatalf("AC-2 = %s, want fail", got)
		}
	})
}

func TestVerdict_AC2_cleanRunPasses(t *testing.T) {
	res := compute(t, input([]string{"AC-1", "AC-2"}, passing("AC-1"), passing("AC-2")))
	if res.Verdict.Overall != common.OverallPass {
		t.Fatalf("overall = %s, want pass: %+v", res.Verdict.Overall, res.Verdict.PerAC)
	}
	for _, a := range res.Verdict.PerAC {
		if a.Status != common.AcStatusPass || len(a.EvidenceKeys) == 0 {
			t.Errorf("%s = %s with evidence %v", a.ACID, a.Status, a.EvidenceKeys)
		}
	}
	if len(res.Rows) != 2 || res.Rows[0].Status != common.TestStatusPass {
		t.Errorf("run case rows = %+v", res.Rows)
	}
}

func TestVerdict_AC2_missingEvidenceIsRiskNotPass(t *testing.T) {
	p := passing("AC-1")
	p.MissingEvidence = []string{"coverage"}
	res := compute(t, input([]string{"AC-1"}, p))
	a := perAC(t, res.Verdict, "AC-1")
	if a.Status != common.AcStatusRisk || !hasReason(a, verdict.ReasonMissingEvidence) {
		t.Fatalf("AC-1 = %s %v, want risk missing_evidence", a.Status, a.Reasons)
	}
}

func TestVerdict_AC2_unclassifiedFailureIsAnError(t *testing.T) {
	bad := failing("AC-1", "")
	if _, err := verdict.Compute(input([]string{"AC-1"}, bad)); err == nil {
		t.Fatal("a failed test without a classification was accepted")
	}
	flip := retried("AC-1")
	flip.Class = ""
	if _, err := verdict.Compute(input([]string{"AC-1"}, flip)); err == nil {
		t.Fatal("a flipped test without a classification was accepted")
	}
}

func TestVerdict_AC3_coverageGateBlocksEvenWhenEveryAcPasses(t *testing.T) {
	in := input([]string{"AC-1", "AC-2"}, passing("AC-1"), passing("AC-2"))
	in.Measured.CoverageChangedPct = f(72)
	res := compute(t, in)
	g := gate(t, res.Verdict, "coverageChangedPct")
	if g.Value != 72 || g.Threshold != 80 || g.Passed || g.Severity != common.GateSeverityFail {
		t.Fatalf("gate = %+v", g)
	}
	for _, a := range res.Verdict.PerAC {
		if a.Status != common.AcStatusPass {
			t.Fatalf("%s = %s, want pass", a.ACID, a.Status)
		}
	}
	if res.Verdict.Overall != common.OverallFail {
		t.Fatalf("overall = %s, want fail", res.Verdict.Overall)
	}
	if !strings.Contains(res.Verdict.Notes, "coverageChangedPct") {
		t.Errorf("notes %q do not name the failed gate", res.Verdict.Notes)
	}
}

func TestVerdict_AC3_everyGate(t *testing.T) {
	type tc struct {
		name     string
		set      func(*verdict.Measurements)
		labels   []string
		policy   common.APIBreakingPolicy
		gate     string
		passed   bool
		severity common.GateSeverity
		overall  common.Overall
	}
	cases := []tc{
		{name: "coverage at threshold", set: func(m *verdict.Measurements) { m.CoverageChangedPct = f(80) }, gate: "coverageChangedPct", passed: true, severity: common.GateSeverityFail, overall: common.OverallPass},
		{name: "mutation below is a risk gate", set: func(m *verdict.Measurements) { m.MutationScore = f(55) }, gate: "mutationScore", passed: false, severity: common.GateSeverityRisk, overall: common.OverallRisk},
		{name: "mutation ok", set: func(m *verdict.Measurements) { m.MutationScore = f(61) }, gate: "mutationScore", passed: true, severity: common.GateSeverityRisk, overall: common.OverallPass},
		{name: "assertion density too sparse", set: func(m *verdict.Measurements) { m.AssertionDensityLines = f(20) }, gate: "assertionDensity", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "assertion density ok", set: func(m *verdict.Measurements) { m.AssertionDensityLines = f(12) }, gate: "assertionDensity", passed: true, severity: common.GateSeverityFail, overall: common.OverallPass},
		{name: "a11y serious", set: func(m *verdict.Measurements) { m.A11ySerious = f(1) }, gate: "a11ySerious", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "spectral errors", set: func(m *verdict.Measurements) { m.SpectralErrors = f(2) }, gate: "spectralErrors", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "api breaking blocks", set: func(m *verdict.Measurements) { m.APIBreaking = f(1) }, gate: "apiBreaking", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "api breaking with the approved label", set: func(m *verdict.Measurements) { m.APIBreaking = f(1) }, labels: []string{"API:breaking-approved"}, gate: "apiBreaking", passed: true, severity: common.GateSeverityFail, overall: common.OverallPass},
		{name: "api breaking under policy risk", set: func(m *verdict.Measurements) { m.APIBreaking = f(1) }, policy: common.APIBreakingPolicyRisk, gate: "apiBreaking", passed: false, severity: common.GateSeverityRisk, overall: common.OverallRisk},
		{name: "zap high", set: func(m *verdict.Measurements) { m.ZapHigh = f(1) }, gate: "zapHigh", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "security high", set: func(m *verdict.Measurements) { m.SecurityHigh = f(3) }, gate: "securityHigh", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "k6 over", set: func(m *verdict.Measurements) {
			m.K6 = []verdict.K6Threshold{{Name: "http_req_duration_p95", Value: 620, Threshold: 500}}
		}, gate: "k6.http_req_duration_p95", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "k6 rate at least", set: func(m *verdict.Measurements) {
			m.K6 = []verdict.K6Threshold{{Name: "checks_rate", Value: 0.99, Threshold: 0.95, Op: ">="}}
		}, gate: "k6.checks_rate", passed: true, severity: common.GateSeverityFail, overall: common.OverallPass},
		{name: "voice wer", set: func(m *verdict.Measurements) { m.VoiceWER = f(0.2) }, gate: "voice.werMax", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "voice judge", set: func(m *verdict.Measurements) { m.VoiceJudge = f(3) }, gate: "voice.judgeMin", passed: false, severity: common.GateSeverityFail, overall: common.OverallFail},
		{name: "voice ok", set: func(m *verdict.Measurements) { m.VoiceWER, m.VoiceJudge = f(0.1), f(4.5) }, gate: "voice.judgeMin", passed: true, severity: common.GateSeverityFail, overall: common.OverallPass},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := input([]string{"AC-1"}, passing("AC-1"))
			c.set(&in.Measured)
			in.Labels = c.labels
			if c.policy != "" {
				in.Thresholds.APIBreaking = c.policy
			}
			res := compute(t, in)
			g := gate(t, res.Verdict, c.gate)
			if g.Passed != c.passed || g.Severity != c.severity {
				t.Errorf("gate = %+v, want passed=%v severity=%s", g, c.passed, c.severity)
			}
			if res.Verdict.Overall != c.overall {
				t.Errorf("overall = %s, want %s", res.Verdict.Overall, c.overall)
			}
		})
	}
	t.Run("an unmeasured gate has no row", func(t *testing.T) {
		if got := compute(t, input([]string{"AC-1"}, passing("AC-1"))).Verdict.Gates; len(got) != 0 {
			t.Errorf("gates = %+v, want none", got)
		}
	})
	t.Run("a severity override turns a fail gate into a risk gate", func(t *testing.T) {
		in := input([]string{"AC-1"}, passing("AC-1"))
		in.Measured.CoverageChangedPct = f(50)
		in.Severity = map[string]common.GateSeverity{"coverageChangedPct": common.GateSeverityRisk}
		if got := compute(t, in).Verdict.Overall; got != common.OverallRisk {
			t.Errorf("overall = %s, want risk", got)
		}
	})
}

func TestVerdict_AC4_passDiffNewlyFailingAndPassing(t *testing.T) {
	x, y, z := passing("AC-1"), failing("AC-2", common.ClassProduct), passing("AC-3")
	x.ID, y.ID, z.ID = "X", "Y", "Z"
	x.Status, x.Class = common.TestStatusFail, common.ClassProduct
	y.Status, y.Class = common.TestStatusPass, ""
	y.Attempts = nil
	in := input([]string{"AC-1", "AC-2", "AC-3"}, x, y, z)
	in.Measured.CoverageChangedPct = f(85)
	in.CostUsdMicros = 2_500_000
	in.Previous = &verdict.Previous{
		Verdict: common.Verdict{
			CostUsdMicros: 1_000_000,
			Gates:         []common.Gate{{Name: "coverageChangedPct", Value: 78, Threshold: 80}},
			Cases:         []common.CaseResult{{CaseID: "c-AC-1"}, {CaseID: "c-AC-2"}, {CaseID: "c-old"}},
		},
		Tests: map[string]common.TestStatus{"X": common.TestStatusPass, "Y": common.TestStatusFail, "Z": common.TestStatusPass},
	}
	res := compute(t, in)
	d := res.Verdict.Deltas
	if d == nil {
		t.Fatal("verdict has no deltas")
	}
	if strings.Join(d.NewlyFailing, ",") != "X" || strings.Join(d.NewlyPassing, ",") != "Y" {
		t.Errorf("newlyFailing = %v newlyPassing = %v, want [X] [Y]", d.NewlyFailing, d.NewlyPassing)
	}
	if d.CoverageDeltaPct != 7 || d.CostDeltaUsdMicros != 1_500_000 {
		t.Errorf("coverage delta %v cost delta %v, want 7 and 1500000", d.CoverageDeltaPct, d.CostDeltaUsdMicros)
	}
	if strings.Join(res.Diff.CasesAdded, ",") != "c-AC-3" || strings.Join(res.Diff.CasesRemoved, ",") != "c-old" {
		t.Errorf("cases added %v removed %v", res.Diff.CasesAdded, res.Diff.CasesRemoved)
	}
}

func TestVerdict_AC4_stillFailingFlakesAndNoPrevious(t *testing.T) {
	a, b := failing("AC-1", common.ClassProduct), retried("AC-2")
	a.ID, b.ID = "A", "B"
	in := input([]string{"AC-1", "AC-2"}, a, b)
	if compute(t, in).Verdict.Deltas != nil {
		t.Error("a first pass has deltas")
	}
	in.Previous = &verdict.Previous{Tests: map[string]common.TestStatus{"A": common.TestStatusFail, "B": common.TestStatusPass}}
	res := compute(t, in)
	if strings.Join(res.Diff.StillFailing, ",") != "A" || strings.Join(res.Verdict.Deltas.Flakes, ",") != "B" {
		t.Errorf("still failing %v flakes %v", res.Diff.StillFailing, res.Verdict.Deltas.Flakes)
	}
	if len(res.Verdict.Deltas.NewlyFailing) != 0 {
		t.Errorf("newlyFailing = %v, want none", res.Verdict.Deltas.NewlyFailing)
	}
}

func approval(kind common.ApprovalKind, state common.ApprovalState, subject string) common.Approval {
	return common.Approval{ID: "ap-1", Kind: kind, State: state, Subject: subject, Reason: "ship it, tracked in FQA-9", DecidedBy: "u-lead"}
}

func TestVerdict_AC5_acceptedRiskStaysRiskButOverallIsAccepted(t *testing.T) {
	in := input([]string{"AC-1", "AC-3"}, passing("AC-1"), failing("AC-3", common.ClassEnvironment))
	in.Approvals = []common.Approval{approval(common.ApprovalKindRisk, common.ApprovalApproved, "AC-3")}
	res := compute(t, in)
	if got := perAC(t, res.Verdict, "AC-3").Status; got != common.AcStatusRisk {
		t.Fatalf("AC-3 = %s, want risk (acceptance must stay visible)", got)
	}
	if len(res.Verdict.AcceptedRisks) != 1 {
		t.Fatalf("acceptedRisks = %+v", res.Verdict.AcceptedRisks)
	}
	if r := res.Verdict.AcceptedRisks[0]; r.ACID != "AC-3" || r.Reason != "ship it, tracked in FQA-9" || r.Actor != "u-lead" {
		t.Errorf("accepted risk = %+v", r)
	}
	if res.Verdict.Overall != common.OverallPass {
		t.Errorf("overall = %s, want pass: the only risk is accepted", res.Verdict.Overall)
	}

	t.Run("another RISK keeps the overall at risk", func(t *testing.T) {
		in := input([]string{"AC-1", "AC-3"}, failing("AC-1", common.ClassFlaky), failing("AC-3", common.ClassEnvironment))
		in.Approvals = []common.Approval{approval(common.ApprovalKindRisk, common.ApprovalApproved, "AC-3")}
		if got := compute(t, in).Verdict.Overall; got != common.OverallRisk {
			t.Errorf("overall = %s, want risk", got)
		}
	})
	t.Run("a failed AC stays fail whatever is accepted", func(t *testing.T) {
		in := input([]string{"AC-1", "AC-3"}, failing("AC-1", common.ClassProduct), failing("AC-3", common.ClassEnvironment))
		in.Approvals = []common.Approval{approval(common.ApprovalKindRisk, common.ApprovalApproved, "AC-3")}
		if got := compute(t, in).Verdict.Overall; got != common.OverallFail {
			t.Errorf("overall = %s, want fail", got)
		}
	})
	t.Run("pending rejected and other kinds do not accept", func(t *testing.T) {
		for _, a := range []common.Approval{
			approval(common.ApprovalKindRisk, common.ApprovalPending, "AC-3"),
			approval(common.ApprovalKindPlan, common.ApprovalApproved, "AC-3"),
			approval(common.ApprovalKindRisk, common.ApprovalApproved, "AC-4"),
		} {
			in := input([]string{"AC-3"}, failing("AC-3", common.ClassEnvironment))
			in.Approvals = []common.Approval{a}
			res := compute(t, in)
			if len(res.Verdict.AcceptedRisks) != 0 || res.Verdict.Overall != common.OverallRisk {
				t.Errorf("%+v accepted the risk: %+v overall %s", a, res.Verdict.AcceptedRisks, res.Verdict.Overall)
			}
		}
	})
	t.Run("a subject prefixed with the ticket matches", func(t *testing.T) {
		in := input([]string{"AC-3"}, failing("AC-3", common.ClassEnvironment))
		in.Approvals = []common.Approval{approval(common.ApprovalKindRisk, common.ApprovalApproved, "FQA-1:AC-3")}
		if got := compute(t, in).Verdict.AcceptedRisks; len(got) != 1 {
			t.Errorf("acceptedRisks = %+v", got)
		}
	})
}

func TestVerdict_AC6_noExecutedTestsIsRisk(t *testing.T) {
	t.Run("no tests at all", func(t *testing.T) {
		res := compute(t, input([]string{"AC-1", "AC-2"}, passing("AC-1")))
		a := perAC(t, res.Verdict, "AC-2")
		if a.Status != common.AcStatusRisk || a.Reasons[0] != verdict.ReasonNoExecutedTests {
			t.Fatalf("AC-2 = %s %v, want risk no_executed_tests", a.Status, a.Reasons)
		}
		if res.Verdict.Overall != common.OverallRisk {
			t.Errorf("overall = %s, want risk", res.Verdict.Overall)
		}
	})
	t.Run("every test skipped", func(t *testing.T) {
		s := passing("AC-1")
		s.Status = common.TestStatusSkipped
		res := compute(t, input([]string{"AC-1"}, s))
		a := perAC(t, res.Verdict, "AC-1")
		if a.Status != common.AcStatusRisk || a.Reasons[0] != verdict.ReasonNoExecutedTests {
			t.Fatalf("AC-1 = %s %v", a.Status, a.Reasons)
		}
		if res.Rows[0].Status != common.TestStatusSkipped {
			t.Errorf("run case status = %s, want skipped", res.Rows[0].Status)
		}
	})
	t.Run("a budget stop is risk even when every test passed", func(t *testing.T) {
		in := input([]string{"AC-1"}, passing("AC-1"))
		in.BudgetStopped = true
		if got := compute(t, in).Verdict.Overall; got != common.OverallRisk {
			t.Errorf("overall = %s, want risk", got)
		}
	})
	t.Run("a recorded assumption is risk", func(t *testing.T) {
		in := input([]string{"AC-1"}, passing("AC-1"))
		in.Assumptions = []string{"Q1 assumed"}
		if got := compute(t, in).Verdict.Overall; got != common.OverallRisk {
			t.Errorf("overall = %s, want risk", got)
		}
	})
	t.Run("one of two cases not executed", func(t *testing.T) {
		in := input([]string{"AC-1"}, passing("AC-1"))
		in.Cases = append(in.Cases, common.TestCase{ID: "c-extra", ACIDs: []string{"AC-1"}, Kind: common.TestKindUnit})
		a := perAC(t, compute(t, in).Verdict, "AC-1")
		if a.Status != common.AcStatusRisk || !hasReason(a, verdict.ReasonCaseNotExecuted) {
			t.Errorf("AC-1 = %s %v, want risk case_not_executed", a.Status, a.Reasons)
		}
	})
	t.Run("a proposed criterion is not applicable", func(t *testing.T) {
		in := input([]string{"AC-1", "AC-2"}, passing("AC-1"))
		in.ACs[1].Tags = []string{"proposed"}
		res := compute(t, in)
		if got := perAC(t, res.Verdict, "AC-2").Status; got != common.AcStatusNa || res.Verdict.Overall != common.OverallPass {
			t.Errorf("AC-2 = %s overall = %s, want na and pass", got, res.Verdict.Overall)
		}
	})
}

func TestVerdict_AC7_integrityFailureIsAtLeastRisk(t *testing.T) {
	in := input([]string{"AC-1"}, passing("AC-1"))
	in.Integrity = []common.IntegrityCheck{{Check: "allowlist", Passed: true}, {Check: "assertion_density", Passed: false, Details: "no assertions"}}
	res := compute(t, in)
	if res.Verdict.Overall != common.OverallRisk || len(res.Verdict.Integrity) != 2 {
		t.Fatalf("overall = %s integrity = %+v", res.Verdict.Overall, res.Verdict.Integrity)
	}
}

func TestVerdict_AC7_caseResultsAndRows(t *testing.T) {
	a, b := failing("AC-1", common.ClassEnvironment), failing("AC-1", common.ClassTestDefect)
	b.ID = "t-b"
	in := input([]string{"AC-1", "AC-2"}, a, b, passing("AC-2"))
	in.Cases[1].ACIDs = []string{"AC-2", "AC-1"}
	res := compute(t, in)
	c := res.Verdict.Cases
	if len(c) != 2 || c[0].Classification != common.ClassTestDefect || c[0].Status != common.TestStatusFail || c[1].Status != common.TestStatusPass {
		t.Fatalf("cases = %+v", c)
	}
	byKey := map[string]common.TestStatus{}
	for _, r := range res.Rows {
		byKey[r.ACID+"/"+r.SkillKey] = r.Status
	}
	if byKey["AC-1/gotest-unit"] != common.TestStatusFail || byKey["AC-2/gotest-unit"] != common.TestStatusPass {
		t.Errorf("rows = %+v", res.Rows)
	}
	if res.Verdict.Classification["environment"] != 1 || res.Verdict.Classification["test_defect"] != 1 {
		t.Errorf("classification = %v", res.Verdict.Classification)
	}
}

func TestVerdict_AC7_noteValidation(t *testing.T) {
	labels := []string{"junit.xml", "trace.zip"}
	long := "junit.xml " + strings.Repeat("word ", 60)
	for _, c := range []struct {
		name, note string
		ok         bool
	}{
		{"cites an artifact", "AC-1 fails: the assertion on status 200 in junit.xml got 500.", true},
		{"cites a full key", "see qa/t1/p/FQA-1/pass1/trace.zip", true},
		{"cites nothing", "the test failed because of a bug", false},
		{"empty", "  ", false},
		{"too long", long, false},
		{"exactly sixty words", "junit.xml " + strings.Repeat("w ", 59), true},
	} {
		if err := verdict.ValidateNote(c.note, labels); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestVerdict_AC7_analystNoteIsUsedWhenValidAndReplacedWhenNot(t *testing.T) {
	bad := failing("AC-1", common.ClassProduct)
	bad.Note = "this note names no artifact at all"
	res := compute(t, input([]string{"AC-1"}, bad))
	if len(res.NoteIssues) != 1 {
		t.Fatalf("note issues = %v, want one", res.NoteIssues)
	}
	a := perAC(t, res.Verdict, "AC-1")
	last := a.Reasons[len(a.Reasons)-1]
	if !strings.HasPrefix(last, "note: ") || !strings.Contains(last, "junit.xml") {
		t.Errorf("replacement note = %q", last)
	}

	good := failing("AC-1", common.ClassProduct)
	good.Note = "AC-1 expects 200 but junit.xml records 500 on the assertion."
	res = compute(t, input([]string{"AC-1"}, good))
	if len(res.NoteIssues) != 0 {
		t.Errorf("note issues = %v", res.NoteIssues)
	}
	a = perAC(t, res.Verdict, "AC-1")
	if got := a.Reasons[len(a.Reasons)-1]; got != "note: "+good.Note {
		t.Errorf("note = %q", got)
	}
	if n := verdict.WordCount(res.Verdict.Notes); n > 60 || n == 0 {
		t.Errorf("summary has %d words", n)
	}
}

func TestVerdict_AC7_computeRejectsAnEmptyIdentity(t *testing.T) {
	in := input([]string{"AC-1"}, passing("AC-1"))
	in.Pass = 0
	if _, err := verdict.Compute(in); err == nil {
		t.Fatal("pass 0 accepted")
	}
}

func TestVerdict_AC7_storePersistsTheVerdictAndRunCases(t *testing.T) {
	res := compute(t, input([]string{"AC-1"}, passing("AC-1")))
	st := verdict.NewMemStore()
	ctx := context.Background()
	if err := st.Save(ctx, "p-hos", res.Verdict, res.Rows); err != nil {
		t.Fatal(err)
	}
	got, ok := st.Verdict("run-2")
	if !ok || got.Overall != common.OverallPass || len(st.Rows("run-2")) != 1 {
		t.Fatalf("stored %+v %v rows %v", got, ok, st.Rows("run-2"))
	}
	if err := st.Save(ctx, "p-other", res.Verdict, nil); err == nil {
		t.Error("a verdict of another project was saved")
	}
}

func TestVerdict_AC7_aFailureThatProvesNoCriterionIsAtLeastRisk(t *testing.T) {
	stray := failing("AC-9", common.ClassProduct)
	stray.CaseID = "c-nobody"
	res := compute(t, input([]string{"AC-1"}, passing("AC-1"), stray))
	if got := perAC(t, res.Verdict, "AC-1").Status; got != common.AcStatusPass {
		t.Errorf("AC-1 = %s, want pass", got)
	}
	if res.Verdict.Overall != common.OverallRisk || res.Verdict.Classification["product"] != 1 {
		t.Errorf("overall = %s classification = %v", res.Verdict.Overall, res.Verdict.Classification)
	}
}
