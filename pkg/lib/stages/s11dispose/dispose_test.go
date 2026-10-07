package s11dispose_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s11dispose"
)

var prRef = &common.RunRef{Branch: "feature/x", Commit: commit, PRURL: prURL}

func TestS11_AC1_passVerdictRendersEnqueuesAndFinishes(t *testing.T) {
	e := newEnv(t, envOpts{
		verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef), ref: prRef,
		previous: []common.Verdict{{TicketRef: ticketRef, Pass: 1, Overall: common.OverallRisk}},
	})
	e.start()
	out := e.report()

	jira, ok := e.disp.Render(runID, render.KindJiraComment)
	if !ok {
		t.Fatal("no jira_comment render")
	}
	for _, want := range []string{"<!-- forge:qa:FQA-7 -->", "### Acceptance criteria", "| AC-1 | pass |", "### Gates", "coverageChangedPct", "### Pass history", "| 1 | risk |", "Label: `qa:pass`"} {
		if !strings.Contains(jira.Body, want) {
			t.Errorf("jira comment misses %q:\n%s", want, jira.Body)
		}
	}
	if n := strings.Count(jira.Body, "`qa:"); n != 1 {
		t.Errorf("jira comment carries %d qa:* labels, want exactly one", n)
	}
	for _, kind := range []string{render.KindPRComment, render.KindVerdictJSON} {
		if _, ok := e.disp.Render(runID, kind); !ok {
			t.Errorf("no %s render", kind)
		}
	}
	if got := len(e.disp.Renders(runID)); got != 3 || len(out.RenderIDs) != 3 {
		t.Errorf("renders = %d, renderIds = %d, want 3", got, len(out.RenderIDs))
	}
	var verdict common.Verdict
	if body, _ := e.disp.Render(runID, render.KindVerdictJSON); json.Unmarshal([]byte(body.Body), &verdict) != nil || verdict.Overall != common.OverallPass {
		t.Errorf("verdict_json is not the verdict: %s", body.Body)
	}

	plan := out.WritePlan
	if plan.Tracker == nil || plan.WouldWrite {
		t.Fatalf("write plan = %+v, want a tracker part and wouldWrite=false", plan)
	}
	if got := plan.Tracker.Labels; len(got.Add) != 1 || got.Add[0] != "qa:pass" || len(got.Remove) != 4 {
		t.Errorf("labels = %+v", got)
	}
	if plan.Tracker.Comment.Marker != "<!-- forge:qa:FQA-7 -->" || plan.Tracker.Transition != "qaPassed" {
		t.Errorf("comment/transition = %+v / %q", plan.Tracker.Comment, plan.Tracker.Transition)
	}
	if plan.Tracker.Fields["qaStatus"] != "Pass" || plan.PR == nil || plan.PR.Check == nil || plan.PR.Check.State != "success" {
		t.Errorf("fields/pr = %v / %+v", plan.Tracker.Fields, plan.PR)
	}

	if rows := e.mq.Rows(); len(rows) != 1 || rows[0].Overall != common.OverallPass || rows[0].RunID != runID {
		t.Errorf("manual queue rows = %+v, want one pending pass", rows)
	}
	if out.QueueState != "enqueued" {
		t.Errorf("queueState = %q", out.QueueState)
	}
	types := e.eventTypes()
	if count(types, bus.TypeQueueEnqueued) != 1 || count(types, bus.TypeRunFinished) != 1 || count(types, bus.TypeRunKickedBack) != 0 {
		t.Errorf("events = %v", types)
	}
	if e.workState() != common.WorkStateDone {
		t.Errorf("work state = %s, want done", e.workState())
	}
	if e.store.Locked(projectID, ticketRef) {
		t.Error("the ticket lock is still held")
	}
	if len(e.learner.runs) != 1 || e.learner.runs[0].ID != runID {
		t.Errorf("learner runs = %+v", e.learner.runs)
	}
}

func TestS11_AC2_failVerdictKicksBackAndNeverEntersTheManualQueue(t *testing.T) {
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallFail), ticket: newTicket(ticketRef), ref: prRef})
	e.start()
	out := e.report()

	if rows := e.mq.Rows(); len(rows) != 0 {
		t.Errorf("manual queue rows = %+v, want none (Q6)", rows)
	}
	if e.workState() != common.WorkStateKickedBack {
		t.Errorf("work state = %s, want kicked-back", e.workState())
	}
	if out.QueueState != "kicked-back" {
		t.Errorf("queueState = %q", out.QueueState)
	}
	labels := out.WritePlan.Tracker.Labels
	if len(labels.Add) != 1 || labels.Add[0] != "qa:fail" {
		t.Errorf("add = %v", labels.Add)
	}
	if got := strings.Join(labels.Remove, ","); got != "qa:pass,qa:risk,qa:queued-manual,qa:needs-clarification" {
		t.Errorf("remove = %s", got)
	}
	if st := out.WritePlan.PR.Check.State; st != "failure" {
		t.Errorf("check state = %q, want failure", st)
	}
	if out.WritePlan.Tracker.Transition != "qaFailed" || out.WritePlan.Tracker.Fields["qaStatus"] != "Fail" {
		t.Errorf("transition/status = %q / %v", out.WritePlan.Tracker.Transition, out.WritePlan.Tracker.Fields["qaStatus"])
	}
	kicked := e.bus.EventsOfType(bus.TypeRunKickedBack)
	if len(kicked) != 1 {
		t.Fatalf("run.kicked_back published %d times", len(kicked))
	}
	if count(e.eventTypes(), bus.TypeQueueEnqueued) != 0 {
		t.Error("queue.enqueued must not be published for FAIL")
	}
	if count(e.eventTypes(), bus.TypeRunFinished) != 1 || e.store.Locked(projectID, ticketRef) {
		t.Errorf("run must still finish once and release its lock: %v", e.eventTypes())
	}
}

func TestS11_AC3_riskEntersTheQueueAndSkipWhenKeepsCleanPassOut(t *testing.T) {
	skip := common.ProjectConfig{ManualQueue: &common.ManualQueueConfig{SkipWhen: s11dispose.SkipWhenPassAndNoRisk}}
	tests := []struct {
		name      string
		overall   common.Overall
		mutate    func(*common.Verdict)
		rows      int
		label     string
		wantState string
	}{
		{"risk is queued despite skipWhen", common.OverallRisk, nil, 1, "qa:risk", "enqueued"},
		{"clean pass is skipped", common.OverallPass, nil, 0, "qa:pass", "skipped"},
		{"pass with a RISK criterion is queued", common.OverallPass, func(v *common.Verdict) { v.PerAC[1].Status = common.AcStatusRisk }, 1, "qa:pass", "enqueued"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := verdictOf(tc.overall)
			if tc.mutate != nil {
				tc.mutate(&v)
			}
			e := newEnv(t, envOpts{verdict: v, ticket: newTicket(ticketRef), project: skip})
			e.start()
			out := e.report()
			rows := e.mq.Rows()
			if len(rows) != tc.rows {
				t.Fatalf("manual queue rows = %d, want %d", len(rows), tc.rows)
			}
			if tc.rows == 1 && rows[0].Overall != tc.overall {
				t.Errorf("row overall = %s, want %s", rows[0].Overall, tc.overall)
			}
			if got := out.WritePlan.Tracker.Labels.Add[0]; got != tc.label {
				t.Errorf("label = %s, want %s", got, tc.label)
			}
			if out.QueueState != tc.wantState {
				t.Errorf("queueState = %q, want %q", out.QueueState, tc.wantState)
			}
			if e.workState() != common.WorkStateDone {
				t.Errorf("work state = %s, want done", e.workState())
			}
		})
	}
}

func TestS11_AC3_withoutSkipWhenACleanPassIsQueued(t *testing.T) {
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef)})
	e.start()
	if len(e.mq.Rows()) != 1 {
		t.Errorf("rows = %d, want 1", len(e.mq.Rows()))
	}
}

func TestS11_AC4_ticketlessPlanIsWouldWrite(t *testing.T) {
	t.Run("no pull request", func(t *testing.T) {
		e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket("")})
		e.start()
		out := e.report()
		plan := out.WritePlan
		if !plan.WouldWrite || plan.Tracker != nil || plan.PR != nil {
			t.Fatalf("plan = %+v, want wouldWrite with no tracker and no SCM part", plan)
		}
		for _, want := range []string{"tracker.comment <!-- forge:qa:FQA-7 -->", "tracker.label +qa:pass", "tracker.transition qaPassed", "tracker.field qaStatus"} {
			if !contains(out.WouldWrite, want) {
				t.Errorf("wouldWrite misses %q: %v", want, out.WouldWrite)
			}
		}
		jira, _ := e.disp.Render(runID, render.KindJiraComment)
		if !strings.Contains(jira.Body, "**Would write.**") {
			t.Errorf("rendered comment has no would-write notice:\n%s", jira.Body)
		}
	})
	t.Run("pull request url", func(t *testing.T) {
		e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(""), ref: prRef})
		e.start()
		plan := e.report().WritePlan
		if plan.Tracker != nil || plan.PR == nil || plan.PR.Comment == nil {
			t.Fatalf("plan = %+v, want only the PR comment", plan)
		}
		if plan.PR.Check != nil {
			t.Errorf("a ticketless run plans no SCM check: %+v", plan.PR.Check)
		}
		if c := plan.PR.Comment; c.PRURL != prURL || c.PRID != "42" || c.Marker != "<!-- forge:qa:FQA-7:pr -->" {
			t.Errorf("comment = %+v", c)
		}
	})
	t.Run("commit without pull request url", func(t *testing.T) {
		e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(""), ref: &common.RunRef{Commit: commit}})
		e.start()
		if plan := e.report().WritePlan; plan.PR != nil {
			t.Errorf("plan.PR = %+v, want none", plan.PR)
		}
	})
}

func TestS11_AC5_authoredTestsBecomeLibraryCandidates(t *testing.T) {
	const a, b = "tests/redis/retention_ac1_test.go", "tests/redis/retention_ac2_test.go"
	s06 := outputStage(common.StageS06, common.PlanOutput{
		Plan: common.TestPlan{Cases: []common.TestCase{
			{ID: "c1", ACIDs: []string{"AC-1"}, Kind: common.TestKindIntegration, SkillKey: "redis-inject", Decision: common.DecisionNew, Path: a},
			{ID: "c2", ACIDs: []string{"AC-2"}, Kind: common.TestKindIntegration, SkillKey: "redis-inject", Decision: common.DecisionNew, Path: b},
		}, Estimates: common.PlanEstimates{Cases: 2}},
		Steps: common.TestStepSet{Revision: 3, Status: common.StepSetStatusAccepted, Source: common.StepSourceAi, Steps: []common.Step{
			{ID: "s1", ACID: "AC-1", Order: 1, Action: "a", Expected: "b", Kind: common.StepKindAutomated},
		}},
	})
	s08 := outputStage(common.StageS08, common.AuthoringResult{TestsAdded: []string{a, b}, FilesChanged: []string{a, b}})
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef), ref: prRef, extra: []pipeline.Stage{s06, s08}})
	e.scm.SetFile(commit, a, []byte("package redis\n\nfunc TestRetention_AC1(t *testing.T) {}\n"))
	e.scm.SetFile(commit, b, []byte("package redis\r\n\r\nfunc TestRetention_AC2(t *testing.T) {}\r\n"))
	e.start()
	out := e.report()
	if len(out.Warnings) != 0 {
		t.Errorf("warnings = %v", out.Warnings)
	}

	assets, err := e.library.Port().Search(context.Background(), projectID, "retention")
	if err != nil {
		t.Fatal(err)
	}
	if len(assets) != 2 {
		t.Fatalf("library holds %d assets, want 2: %+v", len(assets), assets)
	}
	for _, asset := range assets {
		if asset.Approval != common.AssetApprovalCandidate || asset.Origin != common.AssetOriginRun || asset.Fingerprint == "" || len(asset.Fingerprint) != 64 {
			t.Errorf("asset %s = %+v", asset.Path, asset)
		}
		p := asset.Provenance
		if p == nil || p.RunID != runID || p.TicketRef != ticketRef || p.StepsRev != 3 || len(p.ACIDs) != 1 {
			t.Errorf("provenance of %s = %+v", asset.Path, p)
		}
		if asset.SkillKey != "redis-inject" {
			t.Errorf("skill = %s", asset.SkillKey)
		}
	}
	if got := count(e.eventTypes(), bus.TypeAssetRegistered); got != 2 {
		t.Errorf("asset.registered published %d times, want 2", got)
	}
	links := e.disp.Links(projectID, ticketRef)
	if len(links) != 2 || links[0].Path != a || strings.Join(links[0].ACIDs, ",") != "AC-1" || strings.Join(links[1].ACIDs, ",") != "AC-2" {
		t.Errorf("inventory links = %+v", links)
	}
}

func TestS11_AC5_anUnreadableAssetIsAWarningNotAFailure(t *testing.T) {
	const path = "tests/x_test.go"
	s06 := outputStage(common.StageS06, common.PlanOutput{
		Plan:  common.TestPlan{Cases: []common.TestCase{{ID: "c1", ACIDs: []string{"AC-1"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Decision: common.DecisionNew, Path: path}}, Estimates: common.PlanEstimates{Cases: 1}},
		Steps: common.TestStepSet{Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi, Steps: []common.Step{{ID: "s1", ACID: "AC-1", Order: 1, Action: "a", Expected: "b", Kind: common.StepKindAutomated}}},
	})
	s08 := outputStage(common.StageS08, common.AuthoringResult{TestsAdded: []string{path, "tests/orphan_test.go"}})
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef), ref: prRef, extra: []pipeline.Stage{s06, s08}})
	e.start()
	out := e.report()
	if len(out.Warnings) == 0 || !strings.Contains(strings.Join(out.Warnings, "\n"), path) {
		t.Errorf("warnings = %v, want one naming %s", out.Warnings, path)
	}
	if e.workState() != common.WorkStateDone || count(e.eventTypes(), bus.TypeRunFinished) != 1 {
		t.Errorf("run did not finish: %s %v", e.workState(), e.eventTypes())
	}
}

func TestS11_AC6_dispositionIsExclusiveForEveryOverall(t *testing.T) {
	tests := []struct {
		overall common.Overall
		queued  bool
		work    common.WorkState
		label   string
		state   string
		kicked  int
	}{
		{common.OverallPass, true, common.WorkStateDone, "qa:pass", "enqueued", 0},
		{common.OverallRisk, true, common.WorkStateDone, "qa:risk", "enqueued", 0},
		{common.OverallFail, false, common.WorkStateKickedBack, "qa:fail", "kicked-back", 1},
		{common.OverallKickedBack, false, common.WorkStateKickedBack, "qa:needs-clarification", "kicked-back", 1},
	}
	for _, tc := range tests {
		t.Run(string(tc.overall), func(t *testing.T) {
			e := newEnv(t, envOpts{verdict: verdictOf(tc.overall), ticket: newTicket(ticketRef)})
			e.start()
			out := e.report()
			if (len(e.mq.Rows()) == 1) != tc.queued || len(e.mq.Rows()) > 1 {
				t.Errorf("manual queue rows = %d, queued want %v", len(e.mq.Rows()), tc.queued)
			}
			kicked := e.workState() == common.WorkStateKickedBack
			if kicked == tc.queued {
				t.Errorf("a run is either kicked back or queued: kicked=%v queued=%v", kicked, tc.queued)
			}
			if e.workState() != tc.work || out.QueueState != tc.state {
				t.Errorf("work=%s queueState=%s, want %s / %s", e.workState(), out.QueueState, tc.work, tc.state)
			}
			if got := len(e.bus.EventsOfType(bus.TypeRunKickedBack)); got != tc.kicked {
				t.Errorf("run.kicked_back published %d times, want %d", got, tc.kicked)
			}
			labels := out.WritePlan.Tracker.Labels
			if len(labels.Add) != 1 || labels.Add[0] != tc.label || len(labels.Remove) != 4 || contains(labels.Remove, tc.label) {
				t.Errorf("labels = %+v, want exactly %s", labels, tc.label)
			}
		})
	}
}

func TestS11_AC6_aRunningVerdictIsNotDisposed(t *testing.T) {
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallRunning), ticket: newTicket(ticketRef)})
	e.start()
	for _, r := range e.store.Results(runID) {
		if r.Stage == common.StageS11 && r.Status == common.StageStatusFail {
			return
		}
	}
	t.Errorf("S11 must fail on a running verdict; rows: %+v", e.store.Results(runID))
}

func TestS11_AC6_savingARenderTwiceKeepsOneRowAndLinkingTwiceOneLink(t *testing.T) {
	ctx := context.Background()
	st := s11dispose.NewMemStore()
	id1, _ := st.SaveRender(ctx, projectID, s11dispose.Render{RunID: runID, Kind: render.KindJiraComment, Body: "one"})
	id2, _ := st.SaveRender(ctx, projectID, s11dispose.Render{RunID: runID, Kind: render.KindJiraComment, Body: "two"})
	if id1 != id2 || len(st.Renders(runID)) != 1 {
		t.Errorf("ids %s/%s rows %d, want one row", id1, id2, len(st.Renders(runID)))
	}
	if r, _ := st.Render(runID, render.KindJiraComment); r.Body != "two" {
		t.Errorf("body = %q, want the latest", r.Body)
	}
	for range 2 {
		_ = st.LinkACs(ctx, projectID, s11dispose.ACLink{Path: "a_test.go", TicketRef: ticketRef, ACIDs: []string{"AC-1"}})
	}
	if l := st.Links(projectID, ticketRef); len(l) != 1 || len(l[0].ACIDs) != 1 {
		t.Errorf("links = %+v", l)
	}
}

func TestS11_AC6_bundleFilesAndLedgerAreFinalised(t *testing.T) {
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef)})
	e.start()
	raw, ok := e.bundle.File(runID, s11dispose.LedgerFile)
	if !ok {
		t.Fatal("ledger.json not written")
	}
	var led map[string]any
	if err := json.Unmarshal(raw, &led); err != nil || led["costUsdMicros"] != float64(2_500_000) || led["overall"] != "pass" {
		t.Errorf("ledger.json = %s (%v)", raw, err)
	}
	raw, ok = e.bundle.File(runID, s11dispose.BundleFile)
	if !ok {
		t.Fatal("bundle.json not written")
	}
	var idx common.Bundle
	if err := json.Unmarshal(raw, &idx); err != nil || idx.Overall != common.OverallPass || idx.Pass != 2 {
		t.Errorf("bundle.json = %s (%v)", raw, err)
	}
	found := false
	for _, f := range idx.Files {
		found = found || f.Name == s11dispose.LedgerFile
	}
	if !found {
		t.Errorf("bundle.json does not list ledger.json: %+v", idx.Files)
	}
}

func TestS11_AC6_aFailingLearnerDoesNotFailTheRun(t *testing.T) {
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef)})
	e.learner.err = errBoom
	e.start()
	out := e.report()
	if !strings.Contains(strings.Join(out.Warnings, "\n"), "learner hook failed") {
		t.Errorf("warnings = %v", out.Warnings)
	}
	if e.workState() != common.WorkStateDone {
		t.Errorf("work state = %s", e.workState())
	}
}

func TestS11_AC6_evidenceLinksAreSignedWhenAnObjectStoreAndTTLAreSet(t *testing.T) {
	e := newEnv(t, envOpts{
		verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef),
		deps: func(d *s11dispose.Deps) { d.EvidenceTTL = 3600e9 },
	})
	const key = "qa/t1/p-hos/FQA-7/pass2/junit/ac1.xml"
	if _, err := e.objects.Put(context.Background(), key, strings.NewReader("<testsuite/>"), -1, "application/xml"); err != nil {
		t.Fatal(err)
	}
	e.start()
	jira, _ := e.disp.Render(runID, render.KindJiraComment)
	if strings.Contains(jira.Body, "?evidence=") {
		t.Errorf("evidence should be signed, got deep links:\n%s", jira.Body)
	}
	if !strings.Contains(jira.Body, "[ac1.xml](") || strings.Contains(jira.Body, "console.example.test/runs/"+runID+"?") {
		t.Errorf("no evidence link:\n%s", jira.Body)
	}
}

func TestS11_newRequiresAStore(t *testing.T) {
	if _, err := s11dispose.New(s11dispose.Deps{}); err == nil {
		t.Error("New without a Store must fail")
	}
	s, err := s11dispose.New(s11dispose.Deps{Store: s11dispose.NewMemStore()})
	if err != nil || s.ID() != common.StageS11 {
		t.Errorf("New = %v, %v", s, err)
	}
}

func TestS11_aMissingVerdictFailsTheStage(t *testing.T) {
	stub := stageFunc{id: common.StageS10, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Status: common.StageStatusSkipped, Reason: "none"}, nil
	}}
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef), extra: []pipeline.Stage{stub}})
	e.start()
	for _, r := range e.store.Results(runID) {
		if r.Stage == common.StageS11 && r.Status == common.StageStatusFail {
			return
		}
	}
	t.Errorf("S11 must fail without an S10 verdict: %+v", e.store.Results(runID))
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var _ = errors.Is

type stageRowsDouble struct{ rows []common.StageResult }

func (d stageRowsDouble) StageResults(context.Context, string, string) ([]common.StageResult, error) {
	return d.rows, nil
}

func TestS11_AC1_persistedStageTimingsRenderTheDuration(t *testing.T) {
	at := func(s string) *common.Timestamp {
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		v := common.NewTimestamp(ts)
		return &v
	}
	rows := stageRowsDouble{rows: []common.StageResult{
		{RunID: runID, Stage: common.StageS00, Status: common.StageStatusOk, StartedAt: at("2026-03-01T10:00:00Z"), EndedAt: at("2026-03-01T10:00:20Z")},
		{RunID: runID, Stage: common.StageS10, Status: common.StageStatusOk, StartedAt: at("2026-03-01T10:02:00Z"), EndedAt: at("2026-03-01T10:02:30Z")},
	}}
	e := newEnv(t, envOpts{
		verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef), ref: prRef,
		deps: func(d *s11dispose.Deps) { d.Stages = rows },
	})
	e.start()
	e.report()

	for _, kind := range []string{render.KindJiraComment, render.KindPRComment} {
		r, ok := e.disp.Render(runID, kind)
		if !ok {
			t.Fatalf("no %s render", kind)
		}
		if !strings.Contains(r.Body, " · PASS · 2m30s · ") {
			t.Errorf("%s header has no duration from the persisted stage timings:\n%s", kind, r.Body)
		}
	}
}

func TestS11_AC1_noStageSourceKeepsTheHeaderWithoutDuration(t *testing.T) {
	e := newEnv(t, envOpts{verdict: verdictOf(common.OverallPass), ticket: newTicket(ticketRef), ref: prRef})
	e.start()
	e.report()

	jira, _ := e.disp.Render(runID, render.KindJiraComment)
	if strings.Contains(jira.Body, "m30s") || !strings.Contains(jira.Body, " · PASS · $") {
		t.Errorf("header should go from the verdict straight to the cost:\n%s", jira.Body)
	}
}
