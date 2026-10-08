package s08author

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/harness"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// outputStage stands in for an earlier stage with a fixed output.
type outputStage struct {
	id  common.StageID
	doc any
}

func (s outputStage) ID() common.StageID { return s.id }

func (s outputStage) Run(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
	return pipeline.StageOutput{Output: s.doc}, nil
}

func planDoc() common.PlanOutput {
	return common.PlanOutput{
		Plan: common.TestPlan{
			Cases: []common.TestCase{
				{ID: "c1", ACIDs: []string{"AC-1"}, Kind: common.TestKindIntegration, Target: "XTRIM", SkillKey: "redis-inject"},
				{ID: "c2", ACIDs: []string{"AC-2"}, Kind: common.TestKindIntegration, Target: "other", SkillKey: "redis-inject"},
			},
			Estimates: common.PlanEstimates{Cases: 2},
		},
		Steps: common.TestStepSet{Revision: 3, Status: common.StepSetStatusInReview, Source: common.StepSourceAi, Steps: []common.Step{
			{ID: "s1", ACID: "AC-1", Order: 1, Action: "add an old entry", Expected: "it is trimmed", Kind: common.StepKindAutomated},
			{ID: "s2", ACID: "AC-2", Order: 1, Action: "unrelated", Expected: "unrelated", Kind: common.StepKindAutomated},
		}},
	}
}

func hosTicket() common.Ticket {
	return common.Ticket{
		Key: "HOS-77", Summary: "Redis retention", IssueType: common.IssueTypeStory,
		Why: "w", What: "w",
		AcceptanceCriteria: []common.AcceptanceCriterion{{ID: "AC-1", Kind: common.AcKindHappy, Text: "Given x when y then z"}},
	}
}

func skillFS() fstest.MapFS {
	return fstest.MapFS{
		"redis-inject/SKILL.md":                      {Data: []byte("# redis-inject\nstreams")},
		"redis-inject/templates/stream_test.go.tmpl": {Data: []byte("package redis")},
		"redis-inject/examples/ok_test.go.txt":       {Data: []byte("example")},
		"redis-inject/skill.yaml":                    {Data: []byte("key: redis-inject")},
		"playwright-ui/SKILL.md":                     {Data: []byte("# playwright")},
	}
}

func TestS08_AC6_stageRunsThroughThePipelineAndSatisfiesTheSchema(t *testing.T) {
	const testPath = "tests/redis/retention_ac1_test.go"
	fake := harness.NewFake(harness.Script{
		Files:  map[string]string{testPath: testSource("redis", "TestRedis_AC1_retention", okBody)},
		Result: &common.HarnessResult{Summary: "one test", TestsAdded: []string{testPath}},
		Usage:  harness.Usage{CostUsdMicros: 5000},
	})
	r := newRig(t, rigOptions{harness: fake})
	st, err := NewStage(r.worker, StageOptions{
		Repo: Repo{URL: r.url, BaseBranch: "main"}, Skills: FSSkills{FS: skillFS()},
		Scope: common.WriteScope{Allow: []string{"tests/**"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tickets := common.AuthoringTicketsOutput{Tickets: []common.TestAuthoringTicket{{
		ID: "AT-1", TicketRef: "HOS-77", Inputs: []string{"plan"}, Outputs: []string{"tests/redis/**"},
		ACs: []string{"each case has a test"}, Tests: []string{"c1"}, SkillKeys: []string{"redis-inject"},
	}}}
	h := pipelinetest.RunWith(t, pipelinetest.Options{Prepare: func(h *pipelinetest.Harness) {
		h.Deps.Skills.(*fakes.Skills).Enable(pipelinetest.ProjectID, redisSkill().Manifest)
	}}, hosTicket(),
		outputStage{common.StageS06, planDoc()}, outputStage{common.StageS07, tickets}, st)

	row, ok := h.Row(common.StageS08)
	if !ok {
		t.Fatalf("no S08 row; stages %v", h.StageIDs())
	}
	if row.Status != common.StageStatusOk {
		t.Fatalf("S08 status %s, output %s", row.Status, row.Output)
	}
	var out AuthoringResult
	if err := json.Unmarshal(row.Output, &out); err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomePass || len(out.TestsAdded) != 1 || out.TestsAdded[0] != testPath || out.Branch != "qa/HOS-77/pass1" {
		t.Errorf("output = %+v", out)
	}
	if row.CostUsdMicros != 5000 {
		t.Errorf("stage cost = %d, want 5000", row.CostUsdMicros)
	}
	// the task carried only the selected skill, only the c1 case and its step
	task := fake.Tasks()[0]
	if _, ok := task.Files[".qa-task/skills/redis-inject/templates/stream_test.go.tmpl"]; !ok {
		t.Errorf("skill template missing: %v", task.SkillKeys)
	}
	if _, ok := task.Files[".qa-task/skills/playwright-ui/SKILL.md"]; ok {
		t.Error("an unselected skill was mounted")
	}
	if strings.Contains(task.TicketMarkdown, "unrelated") || !strings.Contains(task.TicketMarkdown, "add an old entry") || !strings.Contains(task.TicketMarkdown, "Redis retention") {
		t.Errorf("ticket markdown:\n%s", task.TicketMarkdown)
	}
	if got := git(t, r.bare, "branch", "--list", "qa/HOS-77/pass1"); !strings.Contains(got, "qa/HOS-77/pass1") {
		t.Errorf("remote branches: %q", got)
	}
	if assets, _ := r.lib.Search(context.Background(), pipelinetest.ProjectID, "retention"); len(assets) != 1 || assets[0].Provenance.StepsRev != 3 {
		t.Errorf("assets = %+v, want one with steps revision 3", assets)
	}
}

func TestS08_AC6_stageFailureCarriesTheReasonAndCost(t *testing.T) {
	fake := harness.NewFake(harness.Script{NoResult: true, Usage: harness.Usage{CostUsdMicros: 900}})
	r := newRig(t, rigOptions{harness: fake})
	st, _ := NewStage(r.worker, StageOptions{Repo: Repo{URL: r.url, BaseBranch: "main"}, Skills: FSSkills{FS: skillFS()}, Scope: common.WriteScope{Allow: []string{"tests/**"}}})
	tickets := common.AuthoringTicketsOutput{Tickets: []common.TestAuthoringTicket{{ID: "AT-1", TicketRef: "HOS-77", Inputs: []string{"p"}, Outputs: []string{"tests/**"}, ACs: []string{"a"}, SkillKeys: []string{"redis-inject"}}}}
	h := pipelinetest.RunWith(t, pipelinetest.Options{Prepare: func(h *pipelinetest.Harness) {
		h.Deps.Skills.(*fakes.Skills).Enable(pipelinetest.ProjectID, redisSkill().Manifest)
	}}, hosTicket(), outputStage{common.StageS06, planDoc()}, outputStage{common.StageS07, tickets}, st)
	row, _ := h.Row(common.StageS08)
	if row.Status != common.StageStatusFail || row.CostUsdMicros != 900 {
		t.Fatalf("row = %s cost %d output %s", row.Status, row.CostUsdMicros, row.Output)
	}
	var out AuthoringResult
	_ = json.Unmarshal(row.Output, &out)
	if out.Reason != ReasonNoResult || out.Outcome != OutcomeFail {
		t.Errorf("output = %+v", out)
	}
}

func TestS08_AC6_stageSkipsWithoutAuthoringTickets(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{})})
	st, _ := NewStage(r.worker, StageOptions{Repo: Repo{URL: r.url, BaseBranch: "main"}, Skills: FSSkills{FS: skillFS()}})
	h := pipelinetest.Run(t, hosTicket(), outputStage{common.StageS06, planDoc()},
		outputStage{common.StageS07, common.AuthoringTicketsOutput{Tickets: []common.TestAuthoringTicket{}}}, st)
	if row, _ := h.Row(common.StageS08); row.Status != common.StageStatusSkipped {
		t.Errorf("S08 status = %s, want skipped", row.Status)
	}
}

func TestS08_AC6_testFixRunWithoutAScopeFailsTheStage(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{})})
	st, _ := NewStage(r.worker, StageOptions{Repo: Repo{URL: r.url, BaseBranch: "main"}, Skills: FSSkills{FS: skillFS()}})
	tickets := common.AuthoringTicketsOutput{Tickets: []common.TestAuthoringTicket{{ID: "AT-1", TicketRef: "HOS-77", Inputs: []string{"p"}, Outputs: []string{"tests/**"}, ACs: []string{"a"}}}}
	h := pipelinetest.RunWith(t, pipelinetest.Options{Mode: common.RunModeTestFix}, hosTicket(),
		outputStage{common.StageS06, planDoc()}, outputStage{common.StageS07, tickets}, st)
	row, _ := h.Row(common.StageS08)
	var out AuthoringResult
	_ = json.Unmarshal(row.Output, &out)
	if row.Status != common.StageStatusFail || out.Reason != ReasonTestFixScopeNeeds {
		t.Errorf("row %s output %+v", row.Status, out)
	}
}

func TestS08_AC6_newStageValidatesItsOptions(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{})})
	good := StageOptions{Repo: Repo{URL: r.url, BaseBranch: "main"}, Skills: FSSkills{FS: skillFS()}}
	if _, err := NewStage(nil, good); err == nil {
		t.Error("no worker accepted")
	}
	bad := good
	bad.Skills = nil
	if _, err := NewStage(r.worker, bad); err == nil {
		t.Error("no skill source accepted")
	}
	bad = good
	bad.Repo.URL = ""
	if _, err := NewStage(r.worker, bad); err == nil {
		t.Error("no repository accepted")
	}
	if st, err := NewStage(r.worker, good); err != nil || st.ID() != common.StageS08 {
		t.Errorf("NewStage = %v, %v", st, err)
	}
}

func TestS08_AC6_fsSkillsReadsSkillMDTemplatesAndExamples(t *testing.T) {
	md, files, err := FSSkills{FS: skillFS()}.Files(context.Background(), "redis-inject")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "streams") || len(files) != 2 || files["templates/stream_test.go.tmpl"] == "" || files["examples/ok_test.go.txt"] == "" {
		t.Errorf("md %q files %v (skill.yaml must not be mounted)", md, files)
	}
	for _, key := range []string{"", "..", "a/b", "missing"} {
		if _, _, err := (FSSkills{FS: skillFS()}).Files(context.Background(), key); err == nil {
			t.Errorf("key %q was accepted", key)
		}
	}
	big := fstest.MapFS{"k/SKILL.md": {Data: []byte("x")}, "k/templates/big": {Data: make([]byte, maxSkillFile+1)}}
	if _, _, err := (FSSkills{FS: big}).Files(context.Background(), "k"); err == nil {
		t.Error("an oversized skill file was accepted")
	}
}

func TestS08_AC6_stageRejectsASkillThatIsNotEnabled(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{})})
	st, _ := NewStage(r.worker, StageOptions{Repo: Repo{URL: r.url, BaseBranch: "main"}, Skills: FSSkills{FS: skillFS()}})
	tickets := common.AuthoringTicketsOutput{Tickets: []common.TestAuthoringTicket{{ID: "AT-1", TicketRef: "HOS-77", Inputs: []string{"p"}, Outputs: []string{"tests/**"}, ACs: []string{"a"}, SkillKeys: []string{"twoway"}}}}
	h := pipelinetest.RunWith(t, pipelinetest.Options{}, hosTicket(), outputStage{common.StageS06, planDoc()}, outputStage{common.StageS07, tickets}, st)
	if row, ok := h.Row(common.StageS08); ok && row.Status == common.StageStatusOk {
		t.Errorf("S08 passed with a skill the project has not enabled: %s", row.Output)
	}
}

func TestS08_AC6_mergeFoldsTicketsAndKeepsTheWorstOutcome(t *testing.T) {
	dst := AuthoringResult{FilesChanged: []string{}, TestsAdded: []string{}, TestsAmended: []string{}, Integrity: []common.IntegrityCheck{}, Outcome: OutcomePass}
	merge(&dst, AuthoringResult{FilesChanged: []string{"b"}, TestsAdded: []string{"b_test.go"}, CostUsdMicros: 5, Outcome: OutcomePass, Summary: "one", Branch: "qa/x/pass1", Commit: "c1"})
	merge(&dst, AuthoringResult{FilesChanged: []string{"a", "b"}, CostUsdMicros: 7, Outcome: OutcomeRisk, Reason: "r", Summary: "two", Commit: "c2",
		Integrity: []common.IntegrityCheck{{Check: "scope"}}})
	if got := strings.Join(dst.FilesChanged, ","); got != "a,b" || dst.CostUsdMicros != 12 || dst.Outcome != OutcomeRisk || dst.Reason != "r" ||
		dst.Commit != "c2" || dst.Branch != "qa/x/pass1" || dst.Summary != "one\ntwo" || len(dst.Integrity) != 1 {
		t.Errorf("merged = %+v", dst)
	}
	merge(&dst, AuthoringResult{Outcome: OutcomeFail, Reason: "f"})
	if dst.Outcome != OutcomeFail || dst.Reason != "f" {
		t.Errorf("after fail: %+v", dst)
	}
}
