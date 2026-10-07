package s06plan_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s06plan"
)

func TestS06Plan_AC1_loggerTicketPlanHasFiveCasesFullRTMAndNoPerfSkill(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}})
	out := e.output(t)

	if len(out.Plan.Cases) < 5 {
		t.Fatalf("cases = %d, want at least 5", len(out.Plan.Cases))
	}
	for _, id := range []string{"AC-1", "AC-2", "AC-3", "NFR-1"} {
		if len(rtmOf(out, id)) == 0 {
			t.Errorf("rtm has no case for %s: %+v", id, out.Plan.RTM)
		}
	}
	if len(out.RTMIncomplete) != 0 {
		t.Errorf("rtmIncomplete = %v, want none", out.RTMIncomplete)
	}
	if !slices.Contains(out.NotApplicable, "perf: not applicable — no measurable load target") {
		t.Errorf("notApplicable = %v, want the explicit perf line", out.NotApplicable)
	}
	nfr, ok := caseByID(out, rtmOf(out, "NFR-1")[0])
	if !ok || nfr.Kind != common.TestKindObservability {
		t.Errorf("NFR-1 case = %+v, want an observability case", nfr)
	}
	for _, c := range out.Plan.Cases {
		if c.SkillKey == "" {
			t.Errorf("case %s has no skillKey", c.ID)
		}
		if c.SkillKey == "k6-perf" {
			t.Errorf("case %s got k6-perf although perf is not applicable", c.ID)
		}
	}
	if nfr.SkillKey != "observability-logs-metrics" {
		t.Errorf("NFR case skill = %q", nfr.SkillKey)
	}
	if len(out.Selections) != len(out.Plan.Cases) {
		t.Errorf("selections = %d, want one per case (%d)", len(out.Selections), len(out.Plan.Cases))
	}
	if !slices.Contains(out.Plan.ExitCriteria, "p95 latency <= 50 ms (NFR-1)") || !slices.Contains(out.Plan.ExitCriteria, "error rate <= 1 % (NFR-1)") {
		t.Errorf("exit criteria = %v, want the NFR thresholds", out.Plan.ExitCriteria)
	}
	if len(e.models.calls()) != 1 {
		t.Errorf("model calls = %d, want 1", len(e.models.calls()))
	}
}

func TestS06Plan_AC1_assemblyPutsEveryInputBlockInTheRequest(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}})
	e.output(t)
	req := e.models.calls()[0]
	if req.Logical != "qa-planner" || req.Stage != common.StageS06 || req.JSONSchema == nil {
		t.Fatalf("request = %+v", req)
	}
	if !strings.Contains(req.System, "S06 test plan generator") {
		t.Errorf("system prompt is not the embedded S06 prompt")
	}
	var in map[string]json.RawMessage
	if err := json.Unmarshal([]byte(req.Messages[0].Content), &in); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"ticket", "acceptanceCriteria", "nfrs", "coverage", "regression", "applicability", "environments", "testData", "thresholds"} {
		if _, ok := in[k]; !ok {
			t.Errorf("planner input has no %q", k)
		}
	}
	var nfrs []s06plan.NFRFacts
	_ = json.Unmarshal(in["nfrs"], &nfrs)
	if len(nfrs) != 1 || len(nfrs[0].Thresholds) != 2 {
		t.Errorf("nfrs = %+v, want p95 and error rate parsed", nfrs)
	}
	if _, ok := in["problemsToFix"]; ok {
		t.Errorf("first attempt carries problemsToFix")
	}
}

func TestS06Plan_AC1_s05DecisionsAreCopiedAndStageCostIsTheModelSpend(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}})
	out := e.output(t)
	want := map[string]struct {
		d     common.SkillDecision
		reuse string
	}{
		"c1": {common.DecisionAmend, "asset-redact"}, "c3": {common.DecisionNew, ""},
		"c4": {common.DecisionReuse, "asset-plain"}, "c5": {common.DecisionNew, ""},
	}
	for id, w := range want {
		c, _ := caseByID(out, id)
		if c.Decision != w.d || c.ReuseOf != w.reuse {
			t.Errorf("case %s decision = %s reuseOf %q, want %s %q", id, c.Decision, c.ReuseOf, w.d, w.reuse)
		}
	}
	if !slices.Equal(out.Plan.Regression, []string{"pkg/util/log/log_test.go"}) {
		t.Errorf("regression = %v", out.Plan.Regression)
	}
	row, _ := e.Row(common.StageS06)
	if row.CostUsdMicros != 1000 {
		t.Errorf("stage cost = %d, want the single model call of 1000", row.CostUsdMicros)
	}
	if out.Plan.Estimates.Cases != 5 || out.Plan.Estimates.Minutes <= 0 {
		t.Errorf("estimates = %+v", out.Plan.Estimates)
	}
	raw, ok := e.bundle.File(pipelinetest.RunID, "06-plan.json")
	if !ok {
		t.Fatal("bundle has no 06-plan.json")
	}
	var inBundle s06plan.Output
	if err := json.Unmarshal(raw, &inBundle); err != nil || len(inBundle.Plan.Cases) != 5 {
		t.Errorf("06-plan.json = %s (%v)", raw, err)
	}
	if len(out.Steps.Steps) == 0 || out.Steps.Status != common.StepSetStatusInReview || out.Steps.Revision != 1 {
		t.Errorf("steps = %+v, want a revision 1 set in review", out.Steps)
	}
}

func TestS06Plan_AC1_runCasesRecordSkillsAndDecisions(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}})
	e.output(t)
	rows := e.store.Cases(pipelinetest.RunID)
	if len(rows) != 4 {
		t.Fatalf("qa_run_cases rows = %+v, want one per criterion and case (NFR excluded)", rows)
	}
	for _, r := range rows {
		if r.ACID == "NFR-1" || r.SkillKey == "" || r.CaseID == "" || r.Decision == "" {
			t.Errorf("row = %+v", r)
		}
	}
}

func TestS06Plan_AC1_selectionGapIsARiskNoteNotASilentCase(t *testing.T) {
	sel := defaultSelector()
	delete(sel.skills, common.TestKindObservability)
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, selector: sel})
	out := e.output(t)
	c, _ := caseByID(out, "c5")
	if c.SkillKey != "" {
		t.Errorf("gap case skill = %q, want none", c.SkillKey)
	}
	gaps := 0
	for _, s := range out.Selections {
		if s.Gap {
			gaps++
		}
	}
	if gaps != 1 {
		t.Errorf("selection gaps = %d, want 1", gaps)
	}
	if !slices.ContainsFunc(out.Risks, func(r string) bool {
		return strings.HasPrefix(r, "RISK:") && strings.Contains(r, "NFR-1") && strings.Contains(r, "c5")
	}) {
		t.Errorf("risks = %v, want a gap note naming c5 and NFR-1", out.Risks)
	}
}

func TestS06Plan_AC2_missingCaseRegeneratesOnceWithTheGapNamed(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(without(fullPlan(), "c3"), nil), answer(fullPlan(), nil)}})
	out := e.output(t)
	calls := e.models.calls()
	if len(calls) != 2 {
		t.Fatalf("model calls = %d, want 2", len(calls))
	}
	var second struct {
		Problems []string        `json:"problemsToFix"`
		Previous json.RawMessage `json:"previousAnswer"`
	}
	if err := json.Unmarshal([]byte(calls[1].Messages[0].Content), &second); err != nil {
		t.Fatal(err)
	}
	if len(second.Problems) != 1 || !strings.Contains(second.Problems[0], "AC-2 has no case") {
		t.Errorf("problemsToFix = %v, want the gap AC-2 named", second.Problems)
	}
	if len(second.Previous) == 0 {
		t.Errorf("second attempt carries no previousAnswer")
	}
	if len(out.RTMIncomplete) != 0 || len(rtmOf(out, "AC-2")) != 1 {
		t.Errorf("rtmIncomplete = %v, rtm AC-2 = %v", out.RTMIncomplete, rtmOf(out, "AC-2"))
	}
	row, _ := e.Row(common.StageS06)
	if row.CostUsdMicros != 2000 {
		t.Errorf("stage cost = %d, want both attempts (2000)", row.CostUsdMicros)
	}
}

func TestS06Plan_AC2_stillMissingIsRTMIncompleteAndARiskNeverASilentPass(t *testing.T) {
	short := answer(without(fullPlan(), "c3"), nil)
	e := run(t, scenario{replies: []string{short, short, short}})
	out := e.output(t)
	if len(e.models.calls()) != 2 {
		t.Errorf("model calls = %d, want exactly one regeneration", len(e.models.calls()))
	}
	if !slices.Equal(out.RTMIncomplete, []string{"AC-2"}) {
		t.Fatalf("rtmIncomplete = %v, want [AC-2]", out.RTMIncomplete)
	}
	if got := rtmOf(out, "AC-2"); len(got) != 0 {
		t.Errorf("rtm AC-2 = %v, want an entry with no case", got)
	}
	if !slices.ContainsFunc(out.Risks, func(r string) bool { return strings.HasPrefix(r, "RISK:") && strings.Contains(r, "AC-2") }) {
		t.Errorf("risks = %v, want a RISK note for AC-2", out.Risks)
	}
	if !slices.ContainsFunc(out.Plan.RTM, func(e common.RTMEntry) bool { return e.ACID == "AC-2" && e.CaseIDs != nil }) {
		t.Errorf("rtm = %+v, want the AC-2 row listed", out.Plan.RTM)
	}
}

func TestS06Plan_AC2_unrepairableProblemsFailTheStage(t *testing.T) {
	bad := fullPlan()
	bad[4].Kind = common.TestKindPerf
	e := run(t, scenario{replies: []string{answer(bad, nil), answer(bad, nil)}})
	if st := e.status(t); st != common.StageStatusFail {
		t.Fatalf("S06 status = %s, want fail", st)
	}
	row, _ := e.Row(common.StageS06)
	mustContain(t, string(row.Output), "not applicable")
	calls := e.models.calls()
	if len(calls) != 2 {
		t.Fatalf("model calls = %d, want 2", len(calls))
	}
	mustContain(t, calls[1].Messages[0].Content, "has kind perf, which is not applicable")
	if got := e.CurrentRun().Status; got != common.RunStatusFailed {
		t.Errorf("run status = %s, want failed", got)
	}
}

func TestS06Plan_AC2_validationRejectsUnknownCriteriaEnvironmentsAndProductionData(t *testing.T) {
	cases := map[string]func(c *common.TestCase){
		"unknown criterion":   func(c *common.TestCase) { c.ACIDs = []string{"AC-9"} },
		"unknown environment": func(c *common.TestCase) { c.Environment = "prod-eu" },
		"production data":     func(c *common.TestCase) { c.Data = "a dump of the production customers table" },
		"duplicate id":        func(c *common.TestCase) { c.ID = "c1" },
		"no kind":             func(c *common.TestCase) { c.Kind = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			bad := fullPlan()
			mutate(&bad[1])
			e := run(t, scenario{replies: []string{answer(bad, nil), answer(bad, nil)}})
			if st := e.status(t); st != common.StageStatusFail {
				t.Errorf("S06 status = %s, want fail", st)
			}
		})
	}
	t.Run("synthetic data may mention production", func(t *testing.T) {
		ok := fullPlan()
		ok[1].Data = "synthetic tokens, never production data"
		e := run(t, scenario{replies: []string{answer(ok, nil)}})
		e.output(t)
	})
	t.Run("answer that is not a plan", func(t *testing.T) {
		e := run(t, scenario{replies: []string{`{"cases": "none"}`, `[]`}})
		if st := e.status(t); st != common.StageStatusFail {
			t.Errorf("S06 status = %s, want fail", st)
		}
	})
}

func jiraTarget(target string) common.ProjectConfig {
	return common.ProjectConfig{Jira: &common.JiraConfig{PlanTarget: target}}
}

func TestS06Plan_AC3_attachmentIsIdempotentByNameAndLabelIsSetOnce(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil), answer(fullPlan(), nil)}, cfg: jiraTarget("attachment"), twice: true})
	e.output(t)

	if len(e.models.calls()) != 2 {
		t.Fatalf("model calls = %d, want 2: the stage completed twice", len(e.models.calls()))
	}
	if got := e.tracker.Attachments(ticketKey); !slices.Equal(got, []string{"qa-test-plan-pass1.md"}) {
		t.Errorf("attachments = %v, want exactly qa-test-plan-pass1.md", got)
	}
	if n := len(e.tracker.CallsTo("AddAttachment")); n != 2 {
		t.Errorf("AddAttachment calls = %d, want the second completion to repeat the same name", n)
	}
	if n := len(e.tracker.CallsTo("SetLabels")); n != 1 {
		t.Errorf("SetLabels calls = %d, want the label set once", n)
	}
	issue, err := e.tracker.GetIssue(context.Background(), ticketKey)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(issue.Labels, []string{"qa:plan-ready"}) {
		t.Errorf("labels = %v", issue.Labels)
	}
}

func TestS06Plan_AC3_savedPlanIsMarkedDoneAfterTheWrites(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: jiraTarget("attachment")})
	e.output(t)
	saved, ok := e.store.Plan(pipelinetest.RunID)
	if !ok || !saved.Done {
		t.Fatalf("saved plan = %+v (found %v), want done", saved, ok)
	}
	if len(e.models.calls()) != 1 {
		t.Errorf("model calls = %d, want 1", len(e.models.calls()))
	}
}

func TestS06Plan_AC3_qaStatusIsPlanReadyThroughTheConfiguredField(t *testing.T) {
	cfg := jiraTarget("attachment")
	cfg.Jira.Fields = map[string]string{"qaStatus": "customfield_10042"}
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: cfg})
	e.output(t)
	issue, _ := e.tracker.GetIssue(context.Background(), ticketKey)
	if issue.Fields["customfield_10042"] != "Plan Ready" {
		t.Errorf("fields = %v, want QA Status = Plan Ready", issue.Fields)
	}
}

func TestS06Plan_AC3_attachmentHoldsTheRenderedPlan(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: jiraTarget("attachment")})
	out := e.output(t)
	md := s06plan.Markdown(ticketKey, 1, out)
	for _, want := range []string{"# QA test plan: HOS-77 (pass 1)", "| c5 | NFR-1 | observability |", "perf: not applicable — no measurable load target", "## Traceability", "| AC-2 | c3 |"} {
		mustContain(t, md, want)
	}
	if s06plan.AttachmentName(3) != "qa-test-plan-pass3.md" {
		t.Errorf("attachment name = %q", s06plan.AttachmentName(3))
	}
}

func TestS06Plan_AC3_descriptionSectionIsReplacedInPlace(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil), answer(fullPlan(), nil)}, cfg: jiraTarget("description_section"), twice: true})
	e.output(t)

	issue, _ := e.tracker.GetIssue(context.Background(), ticketKey)
	if n := strings.Count(issue.Description, "## QA Test Plan (pass 1)"); n != 1 {
		t.Errorf("description has %d plan sections, want 1:\n%s", n, issue.Description)
	}
	mustContain(t, issue.Description, "The logger writes lines.")
	mustContain(t, issue.Description, "### Cases")
	if got := e.tracker.Attachments(ticketKey); len(got) != 0 {
		t.Errorf("attachments = %v, want none for a description target", got)
	}
}

func TestS06Plan_AC3_commentTargetUpsertsOneComment(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: jiraTarget("comment")})
	e.output(t)
	calls := e.tracker.CallsTo("UpsertComment")
	if len(calls) != 1 || calls[0].Args[1] != "forge:qa:HOS-77:plan:pass1" {
		t.Errorf("UpsertComment calls = %+v", calls)
	}
}

func TestS06Plan_AC3_ticketWithoutAKeyWritesNothingToTheTracker(t *testing.T) {
	tk := logger77()
	tk.Key, tk.TempID = "", "P-9"
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, ticket: &tk})
	out := e.output(t)
	if len(out.Plan.Cases) != 5 {
		t.Errorf("cases = %d", len(out.Plan.Cases))
	}
	for _, c := range e.tracker.Calls() {
		if c.Method != "GetIssue" && c.Method != "OnGetIssue" {
			t.Errorf("tracker call %s for a ticket without a key", c.Method)
		}
	}
}

func approvalCfg() common.ProjectConfig {
	return common.ProjectConfig{Pipeline: &common.PipelineConfig{PlanApproval: true}, Jira: &common.JiraConfig{PlanTarget: "attachment"}}
}

func TestS06Plan_AC4_approvalParksTheRunAndResumeDoesNotPlanAgain(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: approvalCfg()})

	if st := e.status(t); st != common.StageStatusAwaiting {
		t.Fatalf("S06 status = %s, want awaiting", st)
	}
	if got := e.CurrentRun().Status; got != common.RunStatusAwaiting {
		t.Errorf("run status = %s, want awaiting", got)
	}
	if ws := e.WorkState(t); ws != common.WorkStateAwaitingPlanApproval {
		t.Errorf("work state = %s, want awaiting_plan_approval", ws)
	}
	if _, ran := e.Row(common.StageS07); ran {
		t.Fatalf("S07 ran while the plan awaits approval")
	}
	reqs := e.approval.CallsTo("Request")
	if len(reqs) != 1 || reqs[0].Args[1] != string(common.ApprovalKindPlan) {
		t.Fatalf("approval requests = %+v, want one of kind plan", reqs)
	}
	if got := e.tracker.Attachments(ticketKey); len(got) != 1 {
		t.Errorf("attachments = %v: the plan is written before the approval is awaited", got)
	}
	row, _ := e.Row(common.StageS06)
	var parked struct {
		Reason     string `json:"reason"`
		ApprovalID string `json:"approvalId"`
	}
	_ = json.Unmarshal(row.Output, &parked)
	if parked.Reason != pipeline.ReasonPlanApproval || parked.ApprovalID == "" {
		t.Fatalf("parked output = %s", row.Output)
	}

	if _, err := e.approval.Decide(context.Background(), parked.ApprovalID, common.ApprovalDecision{Approve: true, Actor: "u-approver"}); err != nil {
		t.Fatal(err)
	}
	e.Resume(t, common.StageS06)

	out := e.output(t)
	if len(out.Plan.Cases) != 5 {
		t.Errorf("cases after resume = %d", len(out.Plan.Cases))
	}
	if st, ran := e.Row(common.StageS07); !ran || st.Status != common.StageStatusOk {
		t.Errorf("S07 row = %+v (ran %v), want ok after the approval", st, ran)
	}
	if n := len(e.models.calls()); n != 1 {
		t.Errorf("model calls = %d: the plan was generated again after the approval", n)
	}
	if n := len(e.approval.CallsTo("Request")); n != 1 {
		t.Errorf("approval requests = %d, want still 1", n)
	}
	row, _ = e.Row(common.StageS06)
	if row.CostUsdMicros != 0 {
		t.Errorf("resumed S06 cost = %d, want 0", row.CostUsdMicros)
	}
}

func TestS06Plan_AC4_stillPendingParksAgainWithoutANewRequest(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: approvalCfg()})
	e.Resume(t, common.StageS06)
	if st := e.status(t); st != common.StageStatusAwaiting {
		t.Fatalf("S06 status = %s, want awaiting", st)
	}
	if n := len(e.approval.CallsTo("Request")); n != 1 {
		t.Errorf("approval requests = %d, want 1", n)
	}
	if n := len(e.models.calls()); n != 1 {
		t.Errorf("model calls = %d, want 1", n)
	}
}

type failApprovalSave struct {
	*s06plan.MemStore
	failed bool
}

func (f *failApprovalSave) Save(ctx context.Context, projectID, runID string, v s06plan.Saved) error {
	if v.ApprovalID != "" && !f.failed {
		f.failed = true
		return errors.New("object store unavailable")
	}
	return f.MemStore.Save(ctx, projectID, runID, v)
}

func TestS06Plan_AC4_retryAfterAFailedApprovalSaveDoesNotRequestASecondApproval(t *testing.T) {
	e := run(t, scenario{
		replies: []string{answer(fullPlan(), nil)}, cfg: approvalCfg(), retryAfterError: true,
		mut: func(o *s06plan.Options) { o.Plans = &failApprovalSave{MemStore: o.Plans.(*s06plan.MemStore)} },
	})
	if st := e.status(t); st != common.StageStatusAwaiting {
		t.Fatalf("S06 status = %s, want awaiting", st)
	}
	reqs := e.approval.CallsTo("Request")
	if len(reqs) != 1 {
		t.Fatalf("approval requests = %d, want 1: the retry must await the approval already requested", len(reqs))
	}
	saved, ok := e.store.Plan(e.Run.ID)
	if !ok || saved.ApprovalID == "" {
		t.Errorf("saved plan = %+v (found %v), want the approval id saved by the retry", saved, ok)
	}
	row, _ := e.Row(common.StageS06)
	mustContain(t, string(row.Output), saved.ApprovalID)
}

func TestS06Plan_AC4_rejectedPlanFailsTheStageWithReason(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: approvalCfg()})
	row, _ := e.Row(common.StageS06)
	var parked struct {
		ApprovalID string `json:"approvalId"`
	}
	_ = json.Unmarshal(row.Output, &parked)
	if _, err := e.approval.Decide(context.Background(), parked.ApprovalID, common.ApprovalDecision{Approve: false, Actor: "u-approver", Reason: "wrong scope"}); err != nil {
		t.Fatal(err)
	}
	e.Resume(t, common.StageS06)
	if st := e.status(t); st != common.StageStatusFail {
		t.Fatalf("S06 status = %s, want fail", st)
	}
	row, _ = e.Row(common.StageS06)
	mustContain(t, string(row.Output), s06plan.ReasonPlanRejected)
	if _, ran := e.Row(common.StageS07); ran {
		t.Errorf("S07 ran after a rejected plan")
	}
}

func TestS06Plan_AC4_noApprovalWhenTheProjectDoesNotAskForOne(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}})
	e.output(t)
	if n := len(e.approval.CallsTo("Request")); n != 0 {
		t.Errorf("approval requests = %d, want none", n)
	}
	if _, ran := e.Row(common.StageS07); !ran {
		t.Errorf("S07 did not run")
	}
}

func TestS06Plan_AC5_replanGeneratesANewPlanOnceThenReusesIt(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil), answer(fullPlan()[:4], nil), answer(fullPlan(), nil)}, mode: common.RunModeReplan})
	if n := len(e.output(t).Plan.Cases); n != 5 {
		t.Fatalf("cases = %d", n)
	}
	e.Resume(t, common.StageS06)
	e.output(t)
	if n := len(e.models.calls()); n != 1 {
		t.Errorf("model calls = %d, want the replan-mode plan reused", n)
	}
}

func TestS06Plan_AC5_inputProblemsFailBeforeAnyModelCall(t *testing.T) {
	t.Run("no S05 output", func(t *testing.T) {
		stage, _ := s06plan.New(s06plan.Options{Plans: s06plan.NewMemStore(), Models: &scriptedModels{}, Selector: defaultSelector()})
		noS05 := fn{id: common.StageS05, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			return pipeline.StageOutput{Status: common.StageStatusSkipped, Reason: "nothing to inventory"}, nil
		}}
		h := pipelinetest.Run(t, logger77(), noS05, stage)
		row, _ := h.Row(common.StageS06)
		if row.Status != common.StageStatusFail {
			t.Errorf("S06 status = %s, want fail without S05", row.Status)
		}
		mustContain(t, string(row.Output), "no S05 output")
	})
	t.Run("a plan store is required", func(t *testing.T) {
		if _, err := s06plan.New(s06plan.Options{}); err == nil {
			t.Error("New without a store returned no error")
		}
	})
}

func TestS06Plan_AC5_proposedAndDeclinedCriteriaNeedNoCase(t *testing.T) {
	tk := logger77()
	tk.AcceptanceCriteria[2].Tags = []string{"proposed"}
	e := run(t, scenario{replies: []string{answer(without(fullPlan(), "c4"), nil)}, ticket: &tk})
	out := e.output(t)
	if len(out.RTMIncomplete) != 0 || rtmOf(out, "AC-3") != nil {
		t.Errorf("rtmIncomplete = %v, rtm = %+v: a proposed criterion is not counted", out.RTMIncomplete, out.Plan.RTM)
	}
	if len(e.models.calls()) != 1 {
		t.Errorf("model calls = %d, want 1", len(e.models.calls()))
	}
}

func TestS06Plan_AC5_stepsGeneratorReplacesTheProvisionalSteps(t *testing.T) {
	gen := stepsFunc(func(_ context.Context, _ *pipeline.RunContext, plan common.TestPlan, _ *common.CodeBrief) (common.TestStepSet, int64, error) {
		return common.TestStepSet{Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi, Steps: []common.Step{
			{ID: "st_x", ACID: "AC-1", Order: 1, Action: "generated", Expected: "ok", Kind: common.StepKindEither},
		}}, 500, nil
	})
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, mut: func(o *s06plan.Options) { o.Steps = gen }})
	out := e.output(t)
	if len(out.Steps.Steps) != 1 || out.Steps.Steps[0].Action != "generated" {
		t.Errorf("steps = %+v", out.Steps)
	}
	row, _ := e.Row(common.StageS06)
	if row.CostUsdMicros != 1500 {
		t.Errorf("stage cost = %d, want 1000 planner + 500 steps", row.CostUsdMicros)
	}
}

type stepsFunc func(context.Context, *pipeline.RunContext, common.TestPlan, *common.CodeBrief) (common.TestStepSet, int64, error)

func (f stepsFunc) Generate(ctx context.Context, rc *pipeline.RunContext, p common.TestPlan, b *common.CodeBrief) (common.TestStepSet, int64, error) {
	return f(ctx, rc, p, b)
}

func TestS06Plan_AC5_historyFeedsTheEstimates(t *testing.T) {
	e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, mut: func(o *s06plan.Options) {
		o.History = func(_ context.Context, _, skill string) (s06plan.Estimate, bool, error) {
			if skill == "gotest-unit" {
				return s06plan.Estimate{AuthoringMinutes: 10, ExecutionMinutes: 7, CostUsdMicros: 2500}, true, nil
			}
			return s06plan.Estimate{}, false, nil
		}
	}})
	out := e.output(t)
	// three unit cases from history (7 min, 2500 micros each), integration 3 and observability 2 by default.
	if out.Plan.Estimates.Minutes != 3*7+3+2 || out.Plan.Estimates.CostUsdMicros != 3*2500 {
		t.Errorf("estimates = %+v", out.Plan.Estimates)
	}
	if out.AuthoringMinutes != 3*10+6+4 {
		t.Errorf("authoring minutes = %d", out.AuthoringMinutes)
	}
}

func TestS06Plan_AC5_portFailuresFailTheStageInsteadOfPassingAPartialPlan(t *testing.T) {
	t.Run("selector error", func(t *testing.T) {
		e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, selector: errSelector{}})
		if st := e.status(t); st != common.StageStatusFail {
			t.Errorf("S06 status = %s, want fail", st)
		}
	})
	t.Run("model error", func(t *testing.T) {
		e := run(t, scenario{})
		if st := e.status(t); st != common.StageStatusFail {
			t.Errorf("S06 status = %s, want fail", st)
		}
	})
	t.Run("tracker write error", func(t *testing.T) {
		e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: jiraTarget("attachment"), tracker: func(tr *fakes.Tracker) {
			tr.FailWith("AddAttachment", errors.New("tracker down"))
		}})
		if st := e.status(t); st != common.StageStatusFail {
			t.Errorf("S06 status = %s, want fail", st)
		}
		if _, ok := e.store.Plan(pipelinetest.RunID); !ok {
			t.Errorf("the generated plan was not saved before the tracker write")
		}
		if saved, _ := e.store.Plan(pipelinetest.RunID); saved.Done {
			t.Errorf("plan marked done although the tracker write failed")
		}
	})
	t.Run("approvals port missing", func(t *testing.T) {
		e := run(t, scenario{replies: []string{answer(fullPlan(), nil)}, cfg: approvalCfg(), noApprovals: true})
		if st := e.status(t); st != common.StageStatusFail {
			t.Errorf("S06 status = %s, want fail", st)
		}
	})
}

// failOnceCases fails its first SaveCases call, after the plan was generated and saved.
type failOnceCases struct {
	s06plan.CaseStore
	failed bool
}

func (f *failOnceCases) SaveCases(ctx context.Context, projectID, runID string, rows []s06plan.CaseRow) error {
	if !f.failed {
		f.failed = true
		return errors.New("database down")
	}
	return f.CaseStore.SaveCases(ctx, projectID, runID, rows)
}

func TestS06Plan_AC5_retryAfterAFailedPersistKeepsTheGenerationSpend(t *testing.T) {
	e := run(t, scenario{
		replies:         []string{answer(fullPlan(), nil)},
		retryAfterError: true,
		mut: func(o *s06plan.Options) {
			o.Cases = &failOnceCases{CaseStore: o.Cases}
		},
	})
	e.output(t)

	if n := len(e.models.calls()); n != 1 {
		t.Errorf("model calls = %d, want the saved plan reused on the retry", n)
	}
	row, _ := e.Row(common.StageS06)
	if row.CostUsdMicros != 1000 {
		t.Errorf("stage cost = %d, want the generation spend of 1000 kept on the retry", row.CostUsdMicros)
	}
}

type errSelector struct{}

func (errSelector) Select(context.Context, common.TestCase, common.SelectionFacts) (common.StrategySelection, error) {
	return common.StrategySelection{}, errors.New("selector down")
}
