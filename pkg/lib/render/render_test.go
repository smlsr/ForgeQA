package render

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var update = flag.Bool("update", false, "rewrite testdata/golden")

const testConsole = "https://qa.example.com"

func ts(t time.Time) *common.Timestamp { v := common.NewTimestamp(t); return &v }

func stage(id common.StageID, out any, start, end time.Time) common.StageResult {
	raw, err := json.Marshal(out)
	if err != nil {
		panic(err)
	}
	return common.StageResult{RunID: "01RUN", Stage: id, Status: common.StageStatusOk, Output: raw, StartedAt: ts(start), EndedAt: ts(end)}
}

func baseVerdict(overall common.Overall) *common.Verdict {
	v := &common.Verdict{
		RunID: "01RUN", ProjectID: "p-hos", TicketRef: "FQA-12", Pass: 2, Overall: overall, CostUsdMicros: 1_234_500,
		PerAC: []common.AcResult{
			{ACID: "AC-1", Status: common.AcStatusPass, CaseIDs: []string{"c1"}, EvidenceKeys: []string{"qa/t/p/FQA-12/pass2/junit/ac1.xml", "qa/t/p/FQA-12/pass2/logs/ac1.log"}},
			{ACID: "AC-2", Status: common.AcStatusPass, CaseIDs: []string{"c2"}},
		},
		Cases: []common.CaseResult{
			{CaseID: "c1", ACID: "AC-1", SkillKey: "api-contract", Status: common.TestStatusPass},
			{CaseID: "c2", ACID: "AC-2", SkillKey: "unit-go", Status: common.TestStatusPass},
			{CaseID: "c3", ACID: "AC-2", SkillKey: "api-contract", Status: common.TestStatusPass},
		},
		Gates: []common.Gate{
			{Name: "coverageChangedPct", Value: 91.5, Threshold: 80, Passed: true},
			{Name: "mutationScore", Value: 70, Threshold: 60, Passed: true},
		},
		Notes: "All criteria proved by api-contract evidence.",
	}
	switch overall {
	case common.OverallFail:
		v.PerAC[1] = common.AcResult{ACID: "AC-2", Status: common.AcStatusFail, CaseIDs: []string{"c2"}, EvidenceKeys: []string{"qa/t/p/FQA-12/pass2/traces/ac2.zip"}}
		v.Gates[1] = common.Gate{Name: "mutationScore", Value: 41, Threshold: 60, Passed: false, Severity: common.GateSeverityFail}
		v.Classification = map[string]int{"product": 1, "flaky": 1}
		v.Integrity = []common.IntegrityCheck{{Check: "assertion_density", Passed: false, Details: "2 tests without assertions"}}
		v.Notes = "AC-2 fails on a product defect."
	case common.OverallRisk:
		v.PerAC[1] = common.AcResult{ACID: "AC-2", Status: common.AcStatusRisk, Reasons: []string{"no automated proof"}}
		v.AcceptedRisks = []common.AcceptedRisk{{ACID: "AC-2", Reason: "manual check planned", Actor: "u-lead"}}
		v.Notes = ""
	case common.OverallKickedBack:
		v.PerAC = nil
		v.Cases = nil
		v.Gates = nil
		v.Notes = "The ticket was sent back for clarification."
	}
	return v
}

func baseStages() []common.StageResult {
	t0 := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	return []common.StageResult{
		stage(common.StageS04, common.ScoresOutput{
			Task:        common.ComplexityScore{Kind: "task", Score: 40},
			Testing:     common.ComplexityScore{Kind: "testing", Score: 55},
			BlastRadius: common.ComplexityScore{Kind: "blastRadius", Score: 20},
		}, t0, t0.Add(30*time.Second)),
		stage(common.StageS06, map[string]any{"steps": map[string]any{"revision": 3, "status": "accepted"}}, t0.Add(time.Minute), t0.Add(3*time.Minute)),
		stage(common.StageS10, baseVerdict(common.OverallPass), t0.Add(10*time.Minute), t0.Add(10*time.Minute+45*time.Second)),
	}
}

type fixture struct {
	name  string
	input Input
}

func fixtures() []fixture {
	run := &common.Run{ID: "01RUN", ProjectID: "p-hos", TicketRef: "FQA-12", Pass: 2, Ref: &common.RunRef{
		Branch: "feature/fqa-12", Commit: "3f9c2a7d1e5b4c6a8f90", PRURL: "https://git.example.com/acme/app/pull-requests/7", PRID: "7",
	}}
	history := []PassRecord{{Pass: 1, RunID: "01PREV", Overall: common.OverallFail, ACsPassed: 1, ACsTotal: 2, Commit: "`9a8b7c6`", CostUsdMicros: 900_000}}
	mk := func(overall common.Overall) Input {
		return Input{Bundle: common.RunBundle{Verdict: baseVerdict(overall), Stages: baseStages()}, Run: run, History: history}
	}
	risk := mk(common.OverallRisk)
	risk.Clarifications = []string{"1. Which currency does AC-2 round to?"}
	ticketless := mk(common.OverallPass)
	ticketless.Ticketless = true
	ticketless.History = nil
	ticketless.Run = &common.Run{ID: "01RUN", ProjectID: "p-hos", TicketRef: "FQA-12", Pass: 2}
	return []fixture{
		{"pass", mk(common.OverallPass)},
		{"fail", mk(common.OverallFail)},
		{"risk", risk},
		{"kicked_back", mk(common.OverallKickedBack)},
		{"ticketless", ticketless},
	}
}

func newEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := New(Options{ConsoleURL: testConsole + "/"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".golden")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s (run with -update to create it): %v", path, err)
	}
	if string(want) != got {
		t.Errorf("%s differs from its golden file; run with -update after checking the change.\n--- got ---\n%s", name, got)
	}
}

func TestRender_AC6_GoldenForEveryKindAndOutcome(t *testing.T) {
	e := newEngine(t)
	for _, fx := range fixtures() {
		for _, kind := range Kinds() {
			t.Run(fx.name+"."+kind, func(t *testing.T) {
				got, err := e.RenderInput(context.Background(), fx.input, kind)
				if err != nil {
					t.Fatal(err)
				}
				again, err := e.RenderInput(context.Background(), fx.input, kind)
				if err != nil || again != got {
					t.Fatalf("a second render differs or failed: %v", err)
				}
				checkGolden(t, fx.name+"."+kind, got)
			})
		}
	}
}

func TestRender_AC1_JiraCommentHasMarkerMatrixGatesHistoryAndOneLabel(t *testing.T) {
	e := newEngine(t)
	pass := fixtures()[0].input
	got, err := e.RenderInput(context.Background(), pass, KindJiraComment)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<!-- forge:qa:FQA-12 -->", "### Acceptance criteria", "| AC-1 | PASS | rev 3 |", "api-contract, unit-go",
		"### Gates", "| coverageChangedPct | 91.5 | 80 | pass |", "### Pass history", "| 1 | FAIL | `9a8b7c6` | 1 of 2 |", "| 2 | PASS | `3f9c2a7` | 2 of 2 |",
		"Label: `qa:pass`", testConsole + "/qa/runs/01RUN",
		"[ac1.xml](" + testConsole + "/qa/runs/01RUN/outputs/bundle?file=qa%2Ft%2Fp%2FFQA-12%2Fpass2%2Fjunit%2Fac1.xml)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("jira comment lacks %q:\n%s", want, got)
		}
	}
	if n := countLabels(got); n != 1 {
		t.Errorf("comment names %d exclusive labels, want 1", n)
	}
	if strings.Contains(got, "Would write") {
		t.Errorf("a linked run shows the would-write notice")
	}
}

func TestRender_AC4_TicketlessCommentCarriesTheWouldWriteNotice(t *testing.T) {
	e := newEngine(t)
	for _, fx := range fixtures() {
		got, err := e.RenderInput(context.Background(), fx.input, KindJiraComment)
		if err != nil {
			t.Fatal(err)
		}
		if has := strings.Contains(got, "**Would write.**"); has != (fx.name == "ticketless") {
			t.Errorf("%s: would-write notice = %v", fx.name, has)
		}
	}
}

func countLabels(s string) int {
	n := 0
	for _, l := range ExclusiveLabels {
		n += strings.Count(s, "`"+l+"`")
	}
	return n
}

func TestRender_AC6_LabelExclusiveForEveryOverall(t *testing.T) {
	want := map[common.Overall]string{
		common.OverallPass: LabelPass, common.OverallFail: LabelFail, common.OverallRisk: LabelRisk,
		common.OverallKickedBack: LabelNeedsClarification,
	}
	for _, o := range common.Overall("").Values() {
		set, remove, err := LabelPlan(o)
		if o == common.OverallRunning {
			if err == nil {
				t.Errorf("%s: want an error, a running run has no label", o)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", o, err)
		}
		if set != want[o] {
			t.Errorf("%s: label = %s, want %s", o, set, want[o])
		}
		if len(remove) != len(ExclusiveLabels)-1 {
			t.Errorf("%s: remove = %v, want the other %d labels", o, remove, len(ExclusiveLabels)-1)
		}
		for _, r := range remove {
			if r == set {
				t.Errorf("%s: %s is set and removed", o, set)
			}
		}
	}
	_, remove, _ := LabelPlan(common.OverallFail)
	if strings.Join(remove, ",") != "qa:pass,qa:risk,qa:queued-manual,qa:needs-clarification" {
		t.Errorf("fail remove = %v", remove)
	}
}

func TestRender_EveryOverallRendersExactlyOneLabel(t *testing.T) {
	e := newEngine(t)
	for _, fx := range fixtures() {
		got, err := e.RenderInput(context.Background(), fx.input, KindJiraComment)
		if err != nil {
			t.Fatal(err)
		}
		if n := countLabels(got); n != 1 {
			t.Errorf("%s: %d labels in the comment, want 1", fx.name, n)
		}
	}
}

func TestRender_RunningOverallAndMissingVerdictAreInvalid(t *testing.T) {
	e := newEngine(t)
	if _, err := e.Render(context.Background(), common.RunBundle{}, KindJiraComment); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no verdict: %v, want ErrInvalid", err)
	}
	if _, err := e.Render(context.Background(), common.RunBundle{}, KindVerdictJSON); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no verdict json: %v, want ErrInvalid", err)
	}
	running := common.RunBundle{Verdict: baseVerdict(common.OverallRunning)}
	if _, err := e.Render(context.Background(), running, KindJiraComment); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("running: %v, want ErrInvalid", err)
	}
	if _, err := e.Render(context.Background(), common.RunBundle{Verdict: baseVerdict(common.OverallPass)}, "html"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown kind: %v, want ErrInvalid", err)
	}
}

type fixedLinker struct{ fail bool }

func (l fixedLinker) EvidenceURL(_ context.Context, key string) (string, error) {
	if l.fail {
		return "", errors.New("store down")
	}
	return "https://objects.example.com/" + key + "?sig=abc", nil
}

func TestRender_EvidenceUsesSignedURLsAndFallsBackToConsoleLinks(t *testing.T) {
	in := fixtures()[0].input
	signed, err := New(Options{ConsoleURL: testConsole, Links: fixedLinker{}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := signed.RenderInput(context.Background(), in, KindPRComment)
	if !strings.Contains(got, "[ac1.xml](https://objects.example.com/qa/t/p/FQA-12/pass2/junit/ac1.xml?sig=abc)") {
		t.Errorf("signed link missing:\n%s", got)
	}
	broken, _ := New(Options{ConsoleURL: testConsole, Links: fixedLinker{fail: true}})
	got, _ = broken.RenderInput(context.Background(), in, KindPRComment)
	if !strings.Contains(got, testConsole+"/qa/runs/01RUN/outputs/bundle?file=") {
		t.Errorf("fallback console link missing:\n%s", got)
	}
}

func TestRender_TextFromTheBundleIsRedactedAndEscaped(t *testing.T) {
	e := newEngine(t)
	v := baseVerdict(common.OverallFail)
	v.Notes = "token Bearer abcdefghijklmnop1234567890 leaked --> <script>"
	v.PerAC[0].ACID = "AC-1|x"
	v.Integrity[0].Details = "line one\nline two | pipe"
	got, err := e.Render(context.Background(), common.RunBundle{Verdict: v}, KindJiraComment)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"abcdefghijklmnop1234567890", "<script>", "-->  ", "line one\nline two"} {
		if strings.Contains(got, bad) {
			t.Errorf("comment contains %q:\n%s", bad, got)
		}
	}
	if !strings.Contains(got, "AC-1\\|x") || !strings.Contains(got, "line one line two \\| pipe") {
		t.Errorf("cell text not escaped:\n%s", got)
	}
	if n := strings.Count(got, "-->"); n != 1 {
		t.Errorf("comment has %d comment terminators, want only the marker's", n)
	}
}

func TestRender_VerdictJSONIsTheVerdict(t *testing.T) {
	e := newEngine(t)
	in := fixtures()[1].input
	got, err := e.RenderInput(context.Background(), in, KindVerdictJSON)
	if err != nil {
		t.Fatal(err)
	}
	var back common.Verdict
	if err := json.Unmarshal([]byte(got), &back); err != nil {
		t.Fatal(err)
	}
	if back.RunID != "01RUN" || back.Overall != common.OverallFail || len(back.PerAC) != 2 {
		t.Errorf("verdict_json = %+v", back)
	}
}

func TestRender_UsdFormatting(t *testing.T) {
	for in, want := range map[int64]string{0: "$0.00", 1_234_500: "$1.2345", 25_000_000: "$25.00", 1: "$0.000001", -500_000: "-$0.50"} {
		if got := usd(in); got != want {
			t.Errorf("usd(%d) = %s, want %s", in, got, want)
		}
	}
}
