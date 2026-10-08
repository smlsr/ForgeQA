package s06plan

import (
	"context"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestS06Plan_AC1_parseThresholds(t *testing.T) {
	tests := []struct {
		name, text string
		want       []Threshold
	}{
		{"p95 in ms and error rate", "Flush p95 latency stays under 50 ms and the error rate stays under 1%.", []Threshold{
			{"NFR-1", "latency_p95", "<=", 50, "ms"}, {"NFR-1", "error_rate", "<=", 1, "%"}}},
		{"p99 in seconds becomes ms", "p99 under 1.5 s", []Threshold{{"NFR-1", "latency_p99", "<=", 1500, "ms"}}},
		{"rps with a thousands separator", "Sustain 1,200 rps", []Threshold{{"NFR-1", "throughput", ">=", 1200, "rps"}}},
		{"requests per second", "at least 500 requests per second", []Threshold{{"NFR-1", "throughput", ">=", 500, "rps"}}},
		{"errors below a percentage", "errors below 0.5%", []Threshold{{"NFR-1", "error_rate", "<=", 0.5, "%"}}},
		{"a burst of events is not a threshold", "a burst of 1000 events is flushed in order", nil},
		{"no unit no threshold", "p95 of 1000 events", nil},
		{"first of a repeated metric wins", "p95 under 50 ms, later p95 under 80 ms", []Threshold{{"NFR-1", "latency_p95", "<=", 50, "ms"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseThresholds("NFR-1", tc.text)
			if len(got) != len(tc.want) {
				t.Fatalf("thresholds = %+v, want %+v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("threshold %d = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
	if got := (Threshold{Source: "NFR-1", Metric: "throughput", Op: ">=", Value: 500, Unit: "rps"}).Criterion(); got != "throughput >= 500 rps (NFR-1)" {
		t.Errorf("criterion = %q", got)
	}
}

func TestS06Plan_AC5_replaceSection(t *testing.T) {
	body := "# QA test plan: HOS-1 (pass 1)\n\n1 cases.\n\n## Cases\n\nrow\n"
	section := "## QA Test Plan (pass 1)"
	t.Run("appended to a description without the section", func(t *testing.T) {
		got := replaceSection("Intro text.", "QA Test Plan (pass 1)", body)
		if !strings.HasPrefix(got, "Intro text.\n\n"+section+"\n\n1 cases.") || !strings.Contains(got, "### Cases") {
			t.Errorf("got:\n%s", got)
		}
	})
	t.Run("replaced in place between neighbours", func(t *testing.T) {
		old := "Intro.\n\n" + section + "\n\nstale body\n\n### Cases\n\nstale\n\n## Other\n\nkeep me\n"
		got := replaceSection(old, "QA Test Plan (pass 1)", body)
		if strings.Contains(got, "stale") || !strings.Contains(got, "## Other\n\nkeep me") || !strings.HasPrefix(got, "Intro.\n\n"+section) {
			t.Errorf("got:\n%s", got)
		}
		if again := replaceSection(got, "QA Test Plan (pass 1)", body); again != got {
			t.Errorf("a second replace changed the description:\n%s\n---\n%s", got, again)
		}
	})
	t.Run("empty description", func(t *testing.T) {
		if got := replaceSection("", "QA Test Plan (pass 1)", body); !strings.HasPrefix(got, section) {
			t.Errorf("got:\n%s", got)
		}
	})
}

func TestS06Plan_AC2_productionDataDetection(t *testing.T) {
	bad := []string{"a dump of the production customers table", "prod database snapshot", "live customer records", "real users"}
	good := []string{"fixtures/data/tokens.json", "synthetic tokens, never production data", "", "seed-projects.json"}
	for _, s := range bad {
		if !dataIsProduction(s) {
			t.Errorf("%q not flagged", s)
		}
	}
	for _, s := range good {
		if dataIsProduction(s) {
			t.Errorf("%q flagged", s)
		}
	}
}

func TestS06Plan_AC2_reasonOfStripsTheNotApplicablePrefix(t *testing.T) {
	for in, want := range map[string]string{
		"not applicable - no voice surfaces": "no voice surfaces",
		"Not applicable — no UI":             "no UI",
		"no load target":                     "no load target",
		"":                                   "no reason recorded",
	} {
		if got := reasonOf(common.ApplicabilityDecision{Reason: in}); got != want {
			t.Errorf("reasonOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestS06Plan_AC1_applyCoveragePrecedence(t *testing.T) {
	cov := map[string]common.CoverageEntry{
		"AC-1": {ACID: "AC-1", Decision: common.DecisionReuse, AssetID: "a1", Path: "p1"},
		"AC-2": {ACID: "AC-2", Decision: common.DecisionAmend, AssetID: "a2", Path: "p2"},
		"AC-3": {ACID: "AC-3", Decision: common.DecisionNew},
		"AC-4": {ACID: "AC-4", Decision: common.DecisionSkip},
	}
	tests := []struct {
		acs       []string
		planner   common.SkillDecision
		want      common.SkillDecision
		wantReuse string
	}{
		{[]string{"AC-1"}, "", common.DecisionReuse, "a1"},
		{[]string{"AC-1", "AC-2"}, "", common.DecisionAmend, "a2"},
		{[]string{"AC-1", "AC-3"}, "", common.DecisionNew, ""},
		{[]string{"AC-4"}, common.DecisionAmend, common.DecisionAmend, ""},
		{[]string{"AC-4"}, common.DecisionSkip, common.DecisionNew, ""},
		{[]string{"NFR-1"}, "", common.DecisionNew, ""},
	}
	for _, tc := range tests {
		c := common.TestCase{ACIDs: tc.acs, Decision: tc.planner, ReuseOf: "stale", Path: "stale"}
		applyCoverage(&c, cov)
		if c.Decision != tc.want || c.ReuseOf != tc.wantReuse {
			t.Errorf("%v: decision %q reuseOf %q, want %q %q", tc.acs, c.Decision, c.ReuseOf, tc.want, tc.wantReuse)
		}
	}
}

func TestS06Plan_AC5_objectPlanStoreRoundTrips(t *testing.T) {
	store := ObjectPlanStore{Objects: fakes.NewObjectStore()}
	ctx := context.Background()
	if got, err := store.Load(ctx, "p-hos", "run-1"); got != nil || err != nil {
		t.Fatalf("Load of an unknown run = %+v, %v", got, err)
	}
	want := Saved{Output: Output{Plan: common.TestPlan{Cases: []common.TestCase{{ID: "c1", ACIDs: []string{"AC-1"}, Kind: common.TestKindUnit}}}, Steps: common.TestStepSet{Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi}}, ApprovalID: "ap-1", Done: true, CostUsdMicros: 7, Mode: common.RunModeFresh}
	if err := store.Save(ctx, "p-hos", "run-1", want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(ctx, "p-hos", "run-1")
	if err != nil || got == nil || got.ApprovalID != "ap-1" || !got.Done || got.CostUsdMicros != 7 || got.Output.Plan.Cases[0].ID != "c1" {
		t.Fatalf("Load = %+v, %v", got, err)
	}
	if other, _ := store.Load(ctx, "p-hos", "run-2"); other != nil {
		t.Errorf("run-2 sees the plan of run-1")
	}
	var _ ports.ObjectStore = fakes.NewObjectStore()
}

func TestS06Plan_AC5_markdownEscapesCellsAndFlagsGaps(t *testing.T) {
	out := Output{Plan: common.TestPlan{
		Cases: []common.TestCase{{ID: "c1", ACIDs: []string{"AC-1"}, Kind: common.TestKindUnit, Target: "a|b\nc"}},
		RTM:   []common.RTMEntry{{ACID: "AC-1", CaseIDs: []string{"c1"}}, {ACID: "AC-2", CaseIDs: []string{}}},
	}, Risks: []string{"RISK: AC-2"}}
	md := Markdown("HOS-1", 2, out)
	for _, want := range []string{"(pass 2)", "none (selection gap)", `a\|b c`, "| AC-2 | none (incomplete) |", "## Risks\n\n- RISK: AC-2"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
}

func TestS06Plan_AC5_provisionalStepsFollowTheCases(t *testing.T) {
	run := &common.Run{ID: "r1", TicketRef: "HOS-1"}
	set := provisionalSteps(run, []common.TestCase{
		{ID: "c1", ACIDs: []string{"AC-1", "AC-2"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Preconditions: []string{"a token"},
			Steps: []string{"write", "flush", "read"}, Expected: []string{"written", "flushed"}},
		{ID: "c2", ACIDs: []string{"AC-3"}, Kind: common.TestKindManual, Target: "console banner"},
		{ID: "c3", ACIDs: []string{"AC-4"}, Kind: common.TestKindApi},
	})
	if set.Revision != 1 || set.Status != common.StepSetStatusInReview || set.Source != common.StepSourceAi || set.RunID != "r1" || len(set.Steps) != 5 {
		t.Fatalf("set = %+v", set)
	}
	s := set.Steps
	if s[0].ACID != "AC-1" || len(s[0].Preconditions) != 1 || len(s[1].Preconditions) != 0 || s[2].Expected != "flushed" {
		t.Errorf("steps of c1 = %+v", s[:3])
	}
	if s[3].Action != "Verify console banner" || s[3].Kind != common.StepKindManual || s[3].Expected != "AC-3 holds" {
		t.Errorf("step of c2 = %+v", s[3])
	}
	if s[4].Action != "Verify c3" || s[4].Kind != common.StepKindAutomated {
		t.Errorf("step of c3 = %+v", s[4])
	}
	for i, st := range s {
		if st.Order != i+1 || !strings.HasPrefix(st.ID, "st_") {
			t.Errorf("step %d = %+v, want order %d and an st_ id", i, st, i+1)
		}
	}
	if len(s[0].ProvedBy) != 1 || s[0].ProvedBy[0] != "gotest-unit" {
		t.Errorf("provedBy = %v", s[0].ProvedBy)
	}
}
