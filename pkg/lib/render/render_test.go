package render_test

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
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func ts(s string) *common.Timestamp {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	v := common.NewTimestamp(t)
	return &v
}

func stage(id common.StageID, v any, start, end string) common.StageResult {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return common.StageResult{RunID: "run-3", Stage: id, Status: common.StageStatusOk, Output: raw, StartedAt: ts(start), EndedAt: ts(end)}
}

func bundleFor(overall common.Overall) common.RunBundle {
	perAC := []common.AcResult{
		{ACID: "AC-1", Status: common.AcStatusPass, CaseIDs: []string{"c1"}, EvidenceKeys: []string{"qa/t1/p-hos/FQA-7/pass3/junit/c1.xml"}},
		{ACID: "AC-10", Status: common.AcStatusPass, EvidenceKeys: []string{"qa/t1/p-hos/FQA-7/pass3/logs/a|b.log"}},
		{ACID: "AC-2", Status: common.AcStatusPass},
	}
	switch overall {
	case common.OverallFail:
		perAC[1].Status = common.AcStatusFail
	case common.OverallRisk:
		perAC[1].Status = common.AcStatusRisk
	}
	v := &common.Verdict{
		RunID: "run-3", ProjectID: "p-hos", TicketRef: "FQA-7", Pass: 3, Overall: overall, PerAC: perAC,
		Cases: []common.CaseResult{
			{CaseID: "c1", ACID: "AC-1", SkillKey: "redis-inject", Status: common.TestStatusPass},
			{CaseID: "c2", ACID: "AC-1", SkillKey: "gotest-unit", Status: common.TestStatusPass},
			{CaseID: "c3", ACID: "AC-10", SkillKey: "gotest-unit", Status: common.TestStatusPass},
		},
		Gates: []common.Gate{
			{Name: "coverageChangedPct", Value: 87.5, Threshold: 80, Passed: true},
			{Name: "flakeRate", Value: 0.06, Threshold: 0.05, Passed: false},
		},
		Classification: map[string]int{"product_bug": 1, "environment": 2},
		Deltas:         &common.VerdictDeltas{NewlyFailing: []string{"TestA"}, CoverageDeltaPct: -1.5},
		AcceptedRisks:  []common.AcceptedRisk{{ACID: "AC-10", Reason: "accepted for now", Actor: "u-approver"}},
		Integrity:      []common.IntegrityCheck{{Check: "assertion-density", Passed: false, Details: "2 empty tests"}, {Check: "path-allowlist", Passed: true}},
		CostUsdMicros:  1_234_000,
		Reports:        map[string]string{},
	}
	plan := common.PlanOutput{Steps: common.TestStepSet{Revision: 2}, Clarification: &common.ClarificationRequest{
		Status: common.ClarificationStatusOpen, Questions: []common.ClarificationQuestion{{N: 1, Text: "Which\nregion?"}},
	}}
	scores := common.ScoresOutput{Task: common.ComplexityScore{Score: 40}, Testing: common.ComplexityScore{Score: 55}, BlastRadius: common.ComplexityScore{Score: 20}}
	return common.RunBundle{
		Index: common.Bundle{RunID: "run-3", TicketRef: "FQA-7", Pass: 3, Overall: overall},
		Stages: []common.StageResult{
			stage(common.StageS04, scores, "2026-10-01T10:00:00Z", "2026-10-01T10:00:20Z"),
			stage(common.StageS06, plan, "2026-10-01T10:00:20Z", "2026-10-01T10:01:00Z"),
			stage(common.StageS10, v, "2026-10-01T10:05:00Z", "2026-10-01T10:07:05Z"),
		},
		Verdict: v,
	}
}

func inputFor(overall common.Overall) render.Input {
	return render.Input{
		Bundle: bundleFor(overall),
		Run:    &common.Run{ID: "run-3", Ref: &common.RunRef{Commit: "0123456789abcdef"}},
		Previous: []common.Verdict{
			{Pass: 2, Overall: common.OverallFail, PerAC: []common.AcResult{{ACID: "AC-1", Status: common.AcStatusFail}}, CostUsdMicros: 900_000},
			{Pass: 1, Overall: common.OverallRisk, PerAC: []common.AcResult{{ACID: "AC-1", Status: common.AcStatusRisk}}, CostUsdMicros: 800_000},
		},
		BaseURL: "https://console.example.test/",
		EvidenceURLs: map[string]string{
			"qa/t1/p-hos/FQA-7/pass3/junit/c1.xml": "https://objects.example.test/c1.xml?sig=abc",
		},
	}
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v (run go test -update)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from its golden:\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func engine(t *testing.T) *render.Engine {
	t.Helper()
	e, err := render.New()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestRender_AC6_goldenPerOverall(t *testing.T) {
	e := engine(t)
	cases := []struct {
		name    string
		overall common.Overall
		mutate  func(*render.Input)
	}{
		{"pass", common.OverallPass, nil},
		{"fail", common.OverallFail, nil},
		{"risk", common.OverallRisk, nil},
		{"kicked_back", common.OverallKickedBack, nil},
		{"ticketless", common.OverallPass, func(in *render.Input) {
			in.WouldWrite = true
			in.Previous = nil
			in.BaseURL = ""
			in.EvidenceURLs = nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := inputFor(tc.overall)
			if tc.mutate != nil {
				tc.mutate(&in)
			}
			for _, kind := range render.Kinds() {
				got, err := e.RenderInput(context.Background(), in, kind)
				if err != nil {
					t.Fatalf("%s: %v", kind, err)
				}
				golden(t, tc.name+"."+kind, got)
			}
		})
	}
}

func TestRender_AC1_jiraCommentCarriesTheLivingSections(t *testing.T) {
	got, err := engine(t).RenderInput(context.Background(), inputFor(common.OverallPass), render.KindJiraComment)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<!-- forge:qa:FQA-7 -->", "| AC-1 | pass |", "### Gates", "| coverageChangedPct | 87.5 | 80 | true |",
		"### Pass history", "| 1 | risk |", "| 3 (this run) | pass | 3/3 |", "Label: `qa:pass`",
		"https://objects.example.test/c1.xml?sig=abc", "?evidence=", "### Clarifications open", "1. Which region?",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("jira comment misses %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "`qa:"); n != 1 {
		t.Errorf("jira comment names %d qa:* labels, want exactly one", n)
	}
	if strings.Index(got, "| AC-2 |") > strings.Index(got, "| AC-10 |") {
		t.Errorf("AC-2 must sort before AC-10:\n%s", got)
	}
}

func TestRender_AC4_ticketlessCommentSaysWouldWrite(t *testing.T) {
	in := inputFor(common.OverallPass)
	in.WouldWrite = true
	got, err := engine(t).RenderInput(context.Background(), in, render.KindJiraComment)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "**Would write.**") {
		t.Errorf("ticketless comment has no would-write notice:\n%s", got)
	}
	in.WouldWrite = false
	got, _ = engine(t).RenderInput(context.Background(), in, render.KindJiraComment)
	if strings.Contains(got, "Would write") {
		t.Errorf("a ticketed run must not carry the notice:\n%s", got)
	}
}

func TestRender_AC6_sameBundleSameText(t *testing.T) {
	e := engine(t)
	for _, kind := range render.Kinds() {
		a, err := e.RenderInput(context.Background(), inputFor(common.OverallFail), kind)
		if err != nil {
			t.Fatal(err)
		}
		for range 5 {
			b, _ := e.RenderInput(context.Background(), inputFor(common.OverallFail), kind)
			if a != b {
				t.Fatalf("%s is not deterministic", kind)
			}
		}
	}
}

func TestRender_AC6_portRenderNeedsOnlyTheBundle(t *testing.T) {
	var r ports.Renderer = engine(t)
	got, err := r.Render(context.Background(), bundleFor(common.OverallPass), render.KindPRComment)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "<!-- forge:qa:FQA-7:pr -->") || !strings.Contains(got, "| AC-1 | pass |") {
		t.Errorf("pr comment:\n%s", got)
	}
}

func TestRender_AC6_unknownKindAndMissingVerdictAreInvalid(t *testing.T) {
	e := engine(t)
	if _, err := e.Render(context.Background(), bundleFor(common.OverallPass), "html"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown kind: %v", err)
	}
	if _, err := e.Render(context.Background(), common.RunBundle{}, render.KindJiraComment); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("missing verdict: %v", err)
	}
	if _, err := e.Render(context.Background(), bundleFor(common.OverallRunning), render.KindJiraComment); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("running verdict: %v", err)
	}
}

func TestRender_AC6_secretsAreRedacted(t *testing.T) {
	b := bundleFor(common.OverallFail)
	b.Verdict.AcceptedRisks[0].Reason = "see Bearer abcdefghijklmnopqrstuvwxyz0123456789"
	got, err := engine(t).Render(context.Background(), b, render.KindJiraComment)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Errorf("bearer token leaked:\n%s", got)
	}
}

func TestLabels_AC2_exactlyOneExclusiveLabelForEveryOverall(t *testing.T) {
	want := map[common.Overall]string{
		common.OverallPass: render.LabelPass, common.OverallFail: render.LabelFail, common.OverallRisk: render.LabelRisk,
		common.OverallKickedBack: render.LabelNeedsClarification,
	}
	for _, o := range common.Overall("").Values() {
		add, remove, err := render.Labels(o)
		if o == common.OverallRunning {
			if !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("running: want ErrInvalid, got %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", o, err)
		}
		if add != want[o] {
			t.Errorf("%s: add %q, want %q", o, add, want[o])
		}
		all := append([]string{add}, remove...)
		if len(all) != len(render.ExclusiveLabels()) || len(remove) != 4 {
			t.Errorf("%s: add %q remove %v must cover the five exclusive labels once", o, add, remove)
		}
		seen := map[string]bool{}
		for _, l := range all {
			if seen[l] {
				t.Errorf("%s: label %q appears twice", o, l)
			}
			seen[l] = true
		}
	}
	_, remove, _ := render.Labels(common.OverallFail)
	if strings.Join(remove, ",") != "qa:pass,qa:risk,qa:queued-manual,qa:needs-clarification" {
		t.Errorf("fail removes %v", remove)
	}
}
