package s11dispose_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s11dispose"
)

func requireOne(t *testing.T, r result, typ string) bus.CloudEvent {
	t.Helper()
	evs := r.events(typ)
	if len(evs) != 1 {
		t.Fatalf("%s published %d times, want 1", typ, len(evs))
	}
	return evs[0]
}

func requireNone(t *testing.T, r result, typ string) {
	t.Helper()
	if n := len(r.events(typ)); n != 0 {
		t.Errorf("%s published %d times, want 0", typ, n)
	}
}

func TestS11_AC1_PassRendersPlansQueuesAndFinishes(t *testing.T) {
	r := run(t, scenario{
		verdict: verdictOf(common.OverallPass), commit: commitSHA, prURL: prURL, history: staticHistory{1},
		learner: &recLearner{},
	})
	if row := r.stageRow(t); row.Status != common.StageStatusOk {
		t.Fatalf("S11 row = %s %s", row.Status, row.Output)
	}

	if got := r.renders.Kinds(pipelinetest.RunID); !slices.Equal(got, []string{"jira_comment", "pr_comment", "verdict_json"}) {
		t.Fatalf("render kinds = %v", got)
	}
	jira, _ := r.renders.Body(pipelinetest.RunID, "jira_comment")
	for _, want := range []string{
		"<!-- forge:qa:FQA-12 -->", "### Acceptance criteria", "| AC-1 | PASS |", "### Gates", "| coverageChangedPct |",
		"### Pass history", "| 1 | FAIL |", "| 2 | PASS |", "Label: `qa:pass`",
	} {
		if !strings.Contains(jira, want) {
			t.Errorf("jira comment lacks %q:\n%s", want, jira)
		}
	}
	for _, l := range render.ExclusiveLabels {
		if want := l == render.LabelPass; strings.Contains(jira, "`"+l+"`") != want {
			t.Errorf("label %s in comment = %v, want %v", l, !want, want)
		}
	}
	if pr, _ := r.renders.Body(pipelinetest.RunID, "pr_comment"); !strings.Contains(pr, "<!-- forge:qa:FQA-12:pr -->") {
		t.Errorf("pr comment lacks its marker:\n%s", pr)
	}
	vj, _ := r.renders.Body(pipelinetest.RunID, "verdict_json")
	if !strings.Contains(vj, `"overall": "pass"`) {
		t.Errorf("verdict_json = %s", vj)
	}

	rep := r.report(t)
	tr := rep.WritePlan.Tracker
	if tr == nil || tr.Key != ticketKey || tr.Labels.Set != "qa:pass" || tr.Comment.Marker != "forge:qa:FQA-12" || tr.Transition != "qaPassed" {
		t.Fatalf("tracker plan = %+v", tr)
	}
	if tr.Fields["qaStatus"] != "Pass" || tr.Fields["qaRunId"] != pipelinetest.RunID || tr.Fields["qaEvidence"] != console+"/qa/runs/"+pipelinetest.RunID {
		t.Errorf("fields = %v", tr.Fields)
	}
	if scm := rep.WritePlan.SCM; scm == nil || scm.Check == nil || scm.Check.State != "success" || scm.Check.Name != "forge-qa" || scm.Check.SHA != commitSHA || scm.Comment == nil || scm.Comment.PRURL != prURL {
		t.Errorf("scm plan = %+v", rep.WritePlan.SCM)
	}
	if rep.WritePlan.WouldWrite || len(rep.WouldWrite) != 0 {
		t.Errorf("a linked run is marked would-write: %+v", rep.WouldWrite)
	}
	if rep.QueueState != "enqueued" || rep.QueueID == "" || len(rep.RenderIDs) != 3 || rep.Labels[0] != "qa:pass" {
		t.Errorf("report = %+v", rep)
	}

	items := r.queue.Items()
	if len(items) != 1 || items[0].Overall != common.OverallPass || items[0].RunID != pipelinetest.RunID {
		t.Fatalf("manual queue = %+v, want one pass item", items)
	}
	enq := requireOne(t, r, bus.TypeQueueEnqueued)
	if enq.Data["queueId"] != rep.QueueID || enq.Data["overall"] != "pass" || enq.Data["slaDueAt"] == "" {
		t.Errorf("queue.enqueued = %v", enq.Data)
	}
	fin := requireOne(t, r, bus.TypeRunFinished)
	if fin.Data["overall"] != "pass" || fin.Data["prRef"] != prURL {
		t.Errorf("run.finished = %v", fin.Data)
	}
	requireNone(t, r, bus.TypeRunKickedBack)
	if r.h.Store.Locked(pipelinetest.ProjectID, ticketKey) {
		t.Error("the ticket lock is still held")
	}
	if got := r.h.WorkState(t); got != common.WorkStateDone {
		t.Errorf("work state = %s, want done", got)
	}
	if _, ok := r.bundle.File(pipelinetest.RunID, s11dispose.BundleIndexFile); !ok {
		t.Error("bundle.json was not written")
	}
	if len(r.learner.runs) != 1 || r.learner.runs[0] != pipelinetest.RunID+":pass" {
		t.Errorf("learner calls = %v", r.learner.runs)
	}
	var closed bool
	for _, e := range r.ledger.Entries() {
		if e.Stage == common.StageS11 && e.RunID == pipelinetest.RunID && e.TicketRef == ticketKey && e.PRRef == prURL {
			closed = true
		}
	}
	if !closed {
		t.Errorf("no S11 ledger entry in %+v", r.ledger.Entries())
	}
}

func TestS11_AC2_FailKicksBackAndNeverQueues(t *testing.T) {
	r := run(t, scenario{verdict: verdictOf(common.OverallFail), commit: commitSHA, prURL: prURL})
	if row := r.stageRow(t); row.Status != common.StageStatusOk {
		t.Fatalf("S11 row = %s %s", row.Status, row.Output)
	}
	if n := len(r.queue.Items()); n != 0 {
		t.Fatalf("manual queue has %d rows for a FAIL, want 0 (Q6)", n)
	}
	if got := r.h.WorkState(t); got != common.WorkStateKickedBack {
		t.Errorf("work state = %s, want kicked-back", got)
	}
	rep := r.report(t)
	tr := rep.WritePlan.Tracker
	if tr == nil || tr.Labels.Set != "qa:fail" || !slices.Equal(tr.Labels.Remove, []string{"qa:pass", "qa:risk", "qa:queued-manual", "qa:needs-clarification"}) {
		t.Fatalf("label plan = %+v", tr)
	}
	if tr.Transition != "qaFailed" || tr.Fields["qaStatus"] != "Fail" {
		t.Errorf("tracker plan = %+v", tr)
	}
	if scm := rep.WritePlan.SCM; scm == nil || scm.Check == nil || scm.Check.State != "failure" {
		t.Errorf("check = %+v, want failure", rep.WritePlan.SCM)
	}
	if rep.QueueState != "kicked-back" || rep.QueueID != "" {
		t.Errorf("queue state = %q id %q", rep.QueueState, rep.QueueID)
	}
	kb := requireOne(t, r, bus.TypeRunKickedBack)
	if kb.Data["ticketRef"] != ticketKey || kb.Data["reason"] != "verdict_fail" || !slices.Equal(toStrings(kb.Data["missing"]), []string{"AC-2"}) {
		t.Errorf("run.kicked_back = %v", kb.Data)
	}
	requireNone(t, r, bus.TypeQueueEnqueued)
	if fin := requireOne(t, r, bus.TypeRunFinished); fin.Data["overall"] != "fail" {
		t.Errorf("run.finished = %v", fin.Data)
	}
	if r.h.Store.Locked(pipelinetest.ProjectID, ticketKey) {
		t.Error("the ticket lock is still held")
	}
}

func toStrings(v any) []string {
	var out []string
	switch l := v.(type) {
	case []string:
		return l
	case []any:
		for _, x := range l {
			out = append(out, x.(string))
		}
	}
	return out
}

func skipConfig() common.ProjectConfig {
	return common.ProjectConfig{ManualQueue: &common.ManualQueueConfig{SkipWhen: s11dispose.SkipWhenPassAndNoRisk}}
}

func TestS11_AC3_RiskQueuesAndSkipWhenSkipsCleanPass(t *testing.T) {
	risk := run(t, scenario{verdict: verdictOf(common.OverallRisk), project: skipConfig()})
	items := risk.queue.Items()
	if len(items) != 1 || items[0].Overall != common.OverallRisk {
		t.Fatalf("risk with skipWhen: queue = %+v, want one risk row", items)
	}
	if tr := risk.report(t).WritePlan.Tracker; tr == nil || tr.Labels.Set != "qa:risk" || tr.Transition != "qaRisk" {
		t.Errorf("risk plan = %+v", tr)
	}
	requireOne(t, risk, bus.TypeQueueEnqueued)

	clean := run(t, scenario{verdict: verdictOf(common.OverallPass), project: skipConfig()})
	if n := len(clean.queue.Items()); n != 0 {
		t.Fatalf("a clean pass entered the queue: %d rows", n)
	}
	rep := clean.report(t)
	if rep.WritePlan.Tracker.Labels.Set != "qa:pass" || rep.QueueState != "skipped" {
		t.Errorf("clean pass: label %q queue %q", rep.WritePlan.Tracker.Labels.Set, rep.QueueState)
	}
	requireNone(t, clean, bus.TypeQueueEnqueued)
	requireOne(t, clean, bus.TypeRunFinished)

	mixed := verdictOf(common.OverallPass)
	mixed.PerAC[1].Status = common.AcStatusRisk
	queued := run(t, scenario{verdict: mixed, project: skipConfig()})
	if n := len(queued.queue.Items()); n != 1 {
		t.Errorf("a pass with a RISK criterion: %d rows, want 1", n)
	}

	noSkip := run(t, scenario{verdict: verdictOf(common.OverallPass)})
	if n := len(noSkip.queue.Items()); n != 1 {
		t.Errorf("a pass without skipWhen: %d rows, want 1", n)
	}
}

func TestS11_AC4_TicketlessPlansWouldWriteOnly(t *testing.T) {
	r := run(t, scenario{verdict: verdictOf(common.OverallPass), ticketless: true, commit: commitSHA})
	rep := r.report(t)
	if !rep.WritePlan.WouldWrite {
		t.Error("the plan is not marked wouldWrite")
	}
	if rep.WritePlan.Tracker != nil || rep.WritePlan.SCM != nil {
		t.Errorf("a ticketless run plans calls: tracker %+v scm %+v", rep.WritePlan.Tracker, rep.WritePlan.SCM)
	}
	if len(rep.WouldWrite) == 0 || !strings.HasPrefix(rep.WouldWrite[0], "tracker.comment forge:qa:"+ticketTemp) {
		t.Errorf("wouldWrite = %v", rep.WouldWrite)
	}
	if len(rep.Labels) != 0 || len(rep.Transitions) != 0 {
		t.Errorf("ticketless report claims labels %v transitions %v", rep.Labels, rep.Transitions)
	}
	jira, _ := r.renders.Body(pipelinetest.RunID, "jira_comment")
	if !strings.Contains(jira, "**Would write.**") {
		t.Errorf("the comment has no would-write notice:\n%s", jira)
	}

	withPR := run(t, scenario{verdict: verdictOf(common.OverallPass), ticketless: true, prURL: prURL})
	scm := withPR.report(t).WritePlan.SCM
	if scm == nil || scm.Comment == nil || scm.Comment.PRURL != prURL || scm.Check != nil {
		t.Errorf("ticketless with a pull request: scm = %+v, want only the comment", scm)
	}
	if withPR.report(t).WritePlan.Tracker != nil {
		t.Error("tracker planned for a ticketless run with a pull request")
	}
}

func TestS11_AC5_RegistersAuthoredTestsAsCandidates(t *testing.T) {
	plan := &common.PlanOutput{
		Plan: common.TestPlan{Cases: []common.TestCase{
			{ID: "c1", ACIDs: []string{"AC-1"}, Kind: "api", SkillKey: "api-contract", Path: testPathA},
			{ID: "c2", ACIDs: []string{"AC-2"}, Kind: "api", SkillKey: "api-contract", Path: testPathB},
		}},
		Steps: common.TestStepSet{Revision: 3},
	}
	r := run(t, scenario{
		verdict: verdictOf(common.OverallPass), tests: []string{testPathA, testPathB, testPathA}, plan: plan,
		content: map[string][]byte{testPathA: []byte("package api\n// ac1\n"), testPathB: []byte("package api\n// ac2\n")},
	})
	recs, err := r.libs.List(context.Background(), pipelinetest.ProjectID)
	if err != nil || len(recs) != 2 {
		t.Fatalf("library holds %d assets (%v), want 2", len(recs), err)
	}
	for _, rec := range recs {
		a := rec.Asset
		if a.Approval != common.AssetApprovalCandidate || a.Fingerprint == "" || a.Provenance == nil {
			t.Fatalf("asset = %+v, want a candidate with provenance and a fingerprint", a)
		}
		p := a.Provenance
		if p.RunID != pipelinetest.RunID || p.TicketRef != ticketKey || p.StepsRev != 3 || len(p.ACIDs) != 1 {
			t.Errorf("provenance = %+v", p)
		}
		if a.SkillKey != "api-contract" {
			t.Errorf("skill = %s", a.SkillKey)
		}
	}
	if recs[0].Asset.Fingerprint == recs[1].Asset.Fingerprint {
		t.Error("two different files share a fingerprint")
	}
	if n := len(r.events(bus.TypeAssetRegistered)); n != 2 {
		t.Errorf("asset.registered published %d times, want 2", n)
	}
	rep := r.report(t)
	if len(rep.Assets) != 2 || len(rep.AssetErrors) != 0 {
		t.Errorf("report assets = %+v errors %v", rep.Assets, rep.AssetErrors)
	}
	if got := r.inv.ACs(pipelinetest.ProjectID, testPathA); !slices.Equal(got, []string{"FQA-12|AC-1"}) {
		t.Errorf("inventory ac map of %s = %v", testPathA, got)
	}
	if got := r.inv.ACs(pipelinetest.ProjectID, testPathB); !slices.Equal(got, []string{"FQA-12|AC-2"}) {
		t.Errorf("inventory ac map of %s = %v", testPathB, got)
	}
}

func TestS11_AC5_AnUnreadableTestIsReportedAndTheRunStillFinishes(t *testing.T) {
	r := run(t, scenario{
		verdict: verdictOf(common.OverallPass), tests: []string{testPathA, testPathB},
		content: map[string][]byte{testPathA: []byte("package api\n")},
	})
	if row := r.stageRow(t); row.Status != common.StageStatusOk {
		t.Fatalf("S11 row = %s %s", row.Status, row.Output)
	}
	rep := r.report(t)
	if len(rep.Assets) != 1 || len(rep.AssetErrors) != 1 || !strings.HasPrefix(rep.AssetErrors[0], testPathB) {
		t.Errorf("assets %+v errors %v", rep.Assets, rep.AssetErrors)
	}
	if rep.Assets[0].Path != testPathA || rep.Assets[0].AssetID == "" {
		t.Errorf("asset = %+v", rep.Assets[0])
	}
	if got := r.inv.ACs(pipelinetest.ProjectID, testPathB); got != nil {
		t.Errorf("ac links = %v, want none for a test without a plan case", got)
	}
	if r.inv.Files() != 2 {
		t.Errorf("inventory holds %d files, want both", r.inv.Files())
	}
	requireOne(t, r, bus.TypeRunFinished)
}

func TestS11_AC6_DispositionIsExclusiveForEveryOverall(t *testing.T) {
	for _, tc := range []struct {
		overall common.Overall
		queued  bool
		label   string
	}{
		{common.OverallPass, true, "qa:pass"},
		{common.OverallRisk, true, "qa:risk"},
		{common.OverallFail, false, "qa:fail"},
		{common.OverallKickedBack, false, "qa:needs-clarification"},
	} {
		t.Run(string(tc.overall), func(t *testing.T) {
			v := verdictOf(tc.overall)
			if tc.overall == common.OverallKickedBack {
				v.PerAC = nil
			}
			r := run(t, scenario{verdict: v, commit: commitSHA})
			if row := r.stageRow(t); row.Status != common.StageStatusOk {
				t.Fatalf("S11 row = %s %s", row.Status, row.Output)
			}
			rows := len(r.queue.Items())
			kicked := r.h.WorkState(t) == common.WorkStateKickedBack
			if tc.queued != (rows == 1) || tc.queued == kicked || rows > 1 {
				t.Errorf("manual rows %d, kicked-back %v: not exclusive for %s", rows, kicked, tc.overall)
			}
			if got := len(r.events(bus.TypeRunKickedBack)); (got == 1) != kicked || got > 1 {
				t.Errorf("run.kicked_back published %d times, kicked-back %v", got, kicked)
			}
			if got := len(r.events(bus.TypeQueueEnqueued)); got != rows {
				t.Errorf("queue.enqueued %d times for %d rows", got, rows)
			}
			lp := r.report(t).WritePlan.Tracker.Labels
			if lp.Set != tc.label || slices.Contains(lp.Remove, lp.Set) || len(lp.Remove)+1 != len(render.ExclusiveLabels) {
				t.Errorf("label plan = %+v, want set %s and the other four removed", lp, tc.label)
			}
			requireOne(t, r, bus.TypeRunFinished)
			if r.h.Store.Locked(pipelinetest.ProjectID, ticketKey) {
				t.Error("the ticket lock is still held")
			}
		})
	}
}

func TestS11_ProjectMappingsAndNotificationsFeedThePlan(t *testing.T) {
	project := common.ProjectConfig{
		Jira: &common.JiraConfig{
			Fields:      map[string]string{"qaStatus": "customfield_10100", "qaPass": "customfield_10101"},
			Transitions: map[string]string{"qaFailed": "QA Failed"},
		},
		ManualQueue: &common.ManualQueueConfig{SLAHours: 48},
		Notifications: []common.Notification{
			{Channel: "slack", Events: []string{"run.finished", "run.kicked_back"}, TargetRef: "slack-eng", Enabled: true},
			{Channel: "teams", Events: []string{"run.finished"}, TargetRef: "teams-off", Enabled: false},
			{Channel: "email", Events: []string{"queue.enqueued"}, TargetRef: "mail", Enabled: true},
		},
	}
	r := run(t, scenario{verdict: verdictOf(common.OverallFail), project: project})
	plan := r.report(t).WritePlan
	if plan.Tracker.Transition != "QA Failed" || plan.Tracker.Fields["customfield_10100"] != "Fail" || plan.Tracker.Fields["customfield_10101"] != float64(2) {
		t.Errorf("tracker plan = %+v", plan.Tracker)
	}
	var got []string
	for _, n := range plan.Notifications {
		got = append(got, n.Channel+":"+n.Event+":"+n.TargetRef)
		if !strings.Contains(n.Text, "FQA-12") || strings.Contains(n.Text, "slack-eng") {
			t.Errorf("notification text = %q", n.Text)
		}
	}
	if !slices.Equal(got, []string{"slack:run.finished:slack-eng", "slack:run.kicked_back:slack-eng"}) {
		t.Errorf("notifications = %v", got)
	}

	pass := run(t, scenario{verdict: verdictOf(common.OverallPass), project: project})
	var pgot []string
	for _, n := range pass.report(t).WritePlan.Notifications {
		pgot = append(pgot, n.Channel+":"+n.Event)
	}
	if !slices.Equal(pgot, []string{"slack:run.finished", "email:queue.enqueued"}) {
		t.Errorf("pass notifications = %v", pgot)
	}
	enq := requireOne(t, pass, bus.TypeQueueEnqueued)
	if enq.Data["slaDueAt"] == nil {
		t.Errorf("queue.enqueued = %v", enq.Data)
	}
}

func TestS11_LearnerFailureDoesNotFailTheRun(t *testing.T) {
	l := &recLearner{fails: errors.New("learner down")}
	r := run(t, scenario{verdict: verdictOf(common.OverallPass), learner: l})
	if row := r.stageRow(t); row.Status != common.StageStatusOk {
		t.Fatalf("S11 row = %s", row.Status)
	}
	if len(l.runs) != 1 {
		t.Errorf("learner calls = %v", l.runs)
	}
}

func TestS11_NoVerdictFailsTheStage(t *testing.T) {
	r := run(t, scenario{noVerdict: true})
	row := r.stageRow(t)
	if row.Status != common.StageStatusFail || !strings.Contains(string(row.Output), pipeline.ReasonStageError) {
		t.Fatalf("S11 row = %s %s, want fail", row.Status, row.Output)
	}
	if n := len(r.renders.Kinds(pipelinetest.RunID)); n != 0 {
		t.Errorf("%d renders stored without a verdict", n)
	}
	if n := len(r.queue.Items()); n != 0 {
		t.Errorf("%d queue rows without a verdict", n)
	}
}

func TestS11_NewNeedsTheRenderStore(t *testing.T) {
	if _, err := s11dispose.New(s11dispose.Config{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("New without Renders: %v, want ErrInvalid", err)
	}
	s, err := s11dispose.New(s11dispose.Config{Renders: s11dispose.NewMemRenderStore()})
	if err != nil || s.ID() != common.StageS11 {
		t.Errorf("New = %v, %v", s, err)
	}
}

func TestS11_RendersAreIdempotentPerRunAndKind(t *testing.T) {
	store := s11dispose.NewMemRenderStore()
	a, err := store.Put(context.Background(), "p", "r", "jira_comment", "one")
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.Put(context.Background(), "p", "r", "jira_comment", "two")
	if err != nil || a != b {
		t.Fatalf("second Put id %q vs %q (%v), want the same row", b, a, err)
	}
	if body, _ := store.Body("r", "jira_comment"); body != "two" {
		t.Errorf("body = %q, want the replacement", body)
	}
}
