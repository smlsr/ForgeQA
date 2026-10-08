package steps_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/steps"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

type listBody struct {
	Items      []view  `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func TestSteps_AC1_humanEditIsRevision2WithOneModifiedStep(t *testing.T) {
	e := newEnv(t)
	rec := e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, editBody)
	wantStatus(t, rec, http.StatusCreated)
	var v view
	decode(t, rec, &v)
	if v.Revision != 2 || v.Source != "human" || v.Status != "in_review" || v.TicketRef != ticket || v.RunID != runID {
		t.Fatalf("revision 2: %+v", v)
	}
	if v.Author != "u-qa" {
		t.Errorf("author = %q", v.Author)
	}
	if len(v.Diff.Changes) != 1 || v.Diff.Changes[0].StepID != "st_B" || v.Diff.Changes[0].Change != "changed" {
		t.Fatalf("diff = %+v, want exactly st_B changed", v.Diff.Changes)
	}
	if v.Diff.PreviousRevision == nil || *v.Diff.PreviousRevision != 1 || v.Diff.PreviousID == nil || *v.Diff.PreviousID != e.id(ticket) {
		t.Errorf("diff points at %v %v", v.Diff.PreviousRevision, v.Diff.PreviousID)
	}
	if got := e.view(tokViewer, e.id(ticket)); got.Status != "superseded" {
		t.Errorf("revision 1 is %s, want superseded", got.Status)
	}
	again := e.view(tokViewer, v.ID)
	if len(again.Diff.Changes) != 1 || again.Steps[1].Expected != "The form rejects the amount with a message" {
		t.Errorf("GET of revision 2: %+v", again)
	}
	ev := e.eventData(bus.TypeStepsRevised)
	if len(ev) != 1 || ev[0]["stepSetId"] != v.ID || ev[0]["source"] != "human" || ev[0]["revision"] != float64(2) {
		t.Errorf("steps.revised = %v", ev)
	}
}

func TestSteps_AC1_listShowsEveryRevisionWithStatusSourceAuthor(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, editBody), http.StatusCreated)
	rec := e.do("GET", "/v1/steps?ticketRef="+ticket, tokViewer, "")
	wantStatus(t, rec, http.StatusOK)
	var page listBody
	decode(t, rec, &page)
	if len(page.Items) != 2 || page.NextCursor != nil {
		t.Fatalf("list = %+v", page)
	}
	first, second := page.Items[0], page.Items[1]
	if first.Revision != 1 || first.Status != "superseded" || first.Source != "ai" || first.Author != "ai" || first.StepCount != 3 {
		t.Errorf("revision 1: %+v", first)
	}
	if second.Revision != 2 || second.Status != "in_review" || second.Source != "human" || second.Author != "u-qa" {
		t.Errorf("revision 2: %+v", second)
	}
	wantCode(t, e.do("GET", "/v1/steps", tokViewer, ""), http.StatusBadRequest, "bad_request")
	empty := e.do("GET", "/v1/steps?ticketRef=FQA-999", tokViewer, "")
	wantStatus(t, empty, http.StatusOK)
	if !strings.Contains(empty.Body.String(), `"items":[]`) {
		t.Errorf("an unknown ticket lists %s", empty.Body.String())
	}
}

func TestSteps_AC1_stepIdsStayAndNewStepsGetOne(t *testing.T) {
	e := newEnv(t)
	body := `{"notes":"added a step","steps":[
	 {"id":"st_B","acId":"AC-2","order":9,"action":"Refund more than the total","expected":"The form rejects the amount","kind":"manual"},
	 {"acId":"AC-3","order":9,"action":"Refund twice","expected":"The second refund is refused","kind":"either"}]}`
	rec := e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, body)
	wantStatus(t, rec, http.StatusCreated)
	var v view
	decode(t, rec, &v)
	if len(v.Steps) != 2 || v.Steps[0].ID != "st_B" || v.Steps[0].Order != 1 || v.Steps[1].Order != 2 {
		t.Fatalf("steps = %+v", v.Steps)
	}
	if !strings.HasPrefix(v.Steps[1].ID, "st_") || len(v.Steps[1].ID) < 10 {
		t.Errorf("new step id %q", v.Steps[1].ID)
	}
	if v.Notes != "added a step" {
		t.Errorf("notes = %q", v.Notes)
	}
	got := map[string]string{}
	for _, c := range v.Diff.Changes {
		got[c.StepID] = c.Change
	}
	if got["st_A"] != "removed" || got["st_C"] != "removed" || got[v.Steps[1].ID] != "added" || len(got) != 3 {
		t.Errorf("diff = %v", got)
	}
}

func TestSteps_AC1_invalidBodiesAreRefused(t *testing.T) {
	e := newEnv(t)
	url := "/v1/steps/" + e.id(ticket)
	wantCode(t, e.do("PUT", url, tokQA, `{"steps":[]}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("PUT", url, tokQA, `{"steps":[{"id":"x","acId":"AC-1","action":"a","expected":"b","kind":"sometimes"}]}`), http.StatusBadRequest, "bad_request")
	wantCode(t, e.do("PUT", url, tokQA, `{"steps":[{"id":"x","acId":"AC-1","action":"a","expected":"b","kind":"manual"},{"id":"x","acId":"AC-1","action":"a","expected":"b","kind":"manual"}]}`), http.StatusUnprocessableEntity, "unprocessable")
	msg := wantCode(t, e.do("PUT", url, tokQA, `{"steps":[{"id":"x","acId":"AC-1","action":"a","expected":"","kind":"manual"}]}`), http.StatusUnprocessableEntity, "unprocessable")
	if !strings.Contains(msg, "no expected result") {
		t.Errorf("message = %q", msg)
	}
	wantCode(t, e.do("PUT", url, tokQA, `{"steps":[{"id":"x","acId":"AC-1","action":"a","expected":"b","kind":"manual"}],"extra":1}`), http.StatusBadRequest, "bad_request")
	wantCode(t, e.do("PUT", "/v1/steps/missing", tokQA, editBody), http.StatusNotFound, "not_found")
	if len(e.eventData(bus.TypeStepsRevised)) != 0 {
		t.Error("a refused edit published an event")
	}
	if v := e.view(tokQA, e.id(ticket)); v.Status != "in_review" {
		t.Errorf("a refused edit changed the revision to %s", v.Status)
	}
}

func TestSteps_AC1_aSupersededRevisionCannotBeEdited(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, editBody), http.StatusCreated)
	msg := wantCode(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, editBody), http.StatusConflict, "conflict")
	if !strings.Contains(msg, "latest revision") {
		t.Errorf("message = %q", msg)
	}
}

func TestSteps_AC2_anAcceptedRevisionIsImmutable(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tokApprover, ""), http.StatusOK)

	msg := wantCode(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, editBody), http.StatusConflict, steps.CodeImmutable)
	if !strings.Contains(msg, "replan") {
		t.Errorf("PUT message = %q", msg)
	}
	msg = wantCode(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/rework", tokQA, `{"instruction":"split AC-2"}`), http.StatusConflict, steps.CodeImmutable)
	if !strings.Contains(msg, "replan") {
		t.Errorf("rework message = %q", msg)
	}
	wantCode(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/reject", tokApprover, `{"reason":"too late"}`), http.StatusConflict, steps.CodeImmutable)
	if len(e.runs.Calls()) != 0 {
		t.Error("a refused rework started a run")
	}
	if got := e.view(tokViewer, e.id(ticket)); got.Status != "accepted" || len(got.Steps) != 3 {
		t.Errorf("accepted revision changed: %+v", got)
	}
}

func TestSteps_AC3_reworkStartsAStepsReworkRunFromS06(t *testing.T) {
	e := newEnv(t)
	body := `{"instruction":"split AC-2 into positive and negative steps and add the ES locale","scope":{"acIds":["AC-2"]}}`
	rec := e.do("POST", "/v1/steps/"+e.id(ticket)+"/rework", tokQA, body)
	wantStatus(t, rec, http.StatusAccepted)
	var out struct {
		RunID     string `json:"runId"`
		Mode      string `json:"mode"`
		FromStage string `json:"fromStage"`
		Options   struct {
			Instruction       string `json:"instruction"`
			PreviousStepSetID string `json:"previousStepSetId"`
			Scope             struct {
				ACIDs   []string `json:"acIds"`
				StepIDs []string `json:"stepIds"`
			} `json:"scope"`
		} `json:"options"`
	}
	decode(t, rec, &out)
	if out.RunID == "" || out.Mode != "steps_rework" || out.FromStage != "S06" {
		t.Fatalf("response = %+v", out)
	}
	if !strings.HasPrefix(out.Options.Instruction, "split AC-2") || out.Options.PreviousStepSetID != e.id(ticket) ||
		len(out.Options.Scope.ACIDs) != 1 || out.Options.Scope.ACIDs[0] != "AC-2" || out.Options.Scope.StepIDs == nil {
		t.Errorf("options = %+v", out.Options)
	}
	hist, err := e.runs.History(context.Background(), project, ticket)
	if err != nil || len(hist) != 1 {
		t.Fatalf("history: %v %v", hist, err)
	}
	if hist[0].ID != out.RunID || hist[0].Mode != common.RunModeStepsRework || hist[0].FromStage != common.StageS06 || hist[0].TicketRef != ticket {
		t.Errorf("run = %+v", hist[0])
	}
}

type recordingStarter struct{ got []steps.ReworkOptions }

func (r *recordingStarter) Start(ctx context.Context, projectID string, req common.RunRequest, opts steps.ReworkOptions) (common.Run, error) {
	r.got = append(r.got, opts)
	return common.Run{ID: "run-9", ProjectID: projectID, TicketRef: req.TicketRef, Mode: req.Mode, FromStage: req.FromStage, Status: common.RunStatusRunning}, nil
}

func TestSteps_AC3_theStarterReceivesTheInstructionScopeAndPreviousSet(t *testing.T) {
	rec := &recordingStarter{}
	e := newEnv(t, func(c *steps.Config) { c.Runs = rec })
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/rework", tokQA,
		`{"instruction":"  tighten the wording ","scope":{"stepIds":["st_A"]}}`), http.StatusAccepted)
	if len(rec.got) != 1 {
		t.Fatalf("starts = %d", len(rec.got))
	}
	o := rec.got[0]
	if o.Instruction != "tighten the wording" || o.PreviousStepSetID != e.id(ticket) || len(o.Scope.StepIDs) != 1 || o.Scope.ACIDs == nil {
		t.Errorf("options = %+v", o)
	}
}

func TestSteps_AC3_reworkIsRefusedWhenARunHoldsTheTicketOrTheBodyIsBad(t *testing.T) {
	e := newEnv(t)
	url := "/v1/steps/" + e.id(ticket) + "/rework"
	wantCode(t, e.do("POST", url, tokQA, `{"instruction":"   "}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", url, tokQA, `{"instruction":"`+strings.Repeat("x", 4001)+`"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", url, tokQA, `{"instruction":"`+strings.Repeat("x", 4000)+`","scope":{"acIds":["AC-9"]}}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", url, tokQA, `{"instruction":"x","scope":{"stepIds":["st_nope"]}}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", url, tokQA, `{"instruction":"x","tenantless":true}`), http.StatusBadRequest, "bad_request")
	if len(e.runs.Calls()) != 0 {
		t.Fatal("a refused rework started a run")
	}
	wantStatus(t, e.do("POST", url, tokQA, `{"instruction":"first"}`), http.StatusAccepted)
	msg := wantCode(t, e.do("POST", url, tokQA, `{"instruction":"second"}`), http.StatusConflict, steps.CodeLocked)
	if !strings.Contains(msg, ticket) {
		t.Errorf("message = %q", msg)
	}
}

func TestSteps_AC3_reworkHonoursTheIdempotencyKey(t *testing.T) {
	e := newEnv(t)
	url := "/v1/steps/" + e.id(ticket) + "/rework"
	first := e.do("POST", url, tokQA, `{"instruction":"split"}`, "Idempotency-Key", "k-1")
	wantStatus(t, first, http.StatusAccepted)
	again := e.do("POST", url, tokQA, `{"instruction":"split"}`, "Idempotency-Key", "k-1")
	wantStatus(t, again, http.StatusAccepted)
	var a, b struct {
		RunID string `json:"runId"`
	}
	decode(t, first, &a)
	decode(t, again, &b)
	if a.RunID == "" || a.RunID != b.RunID {
		t.Errorf("run ids %q and %q", a.RunID, b.RunID)
	}
}

func TestSteps_AC3_reworkWithoutARunEngineIs501(t *testing.T) {
	e := newEnv(t, func(c *steps.Config) { c.Runs = nil })
	wantCode(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/rework", tokQA, `{"instruction":"x"}`), http.StatusNotImplemented, steps.CodeNotImplemented)
}

func TestSteps_AC4_approverAcceptsPublishesAndUnlocksPhaseC(t *testing.T) {
	e := newEnv(t)
	phaseC := `{"ticketRef":"` + ticket + `","phase":"C"}`
	wantCode(t, e.do("POST", "/v1/phases/run", tokQA, phaseC), http.StatusConflict, "phase_locked")

	rec := e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tokApprover, "")
	wantStatus(t, rec, http.StatusOK)
	var v view
	decode(t, rec, &v)
	if v.Status != "accepted" || v.AcceptedBy != "u-appr" {
		t.Fatalf("accepted = %+v", v)
	}
	ev := e.eventData(bus.TypeStepsAccepted)
	if len(ev) != 1 {
		t.Fatalf("steps.accepted events = %v", ev)
	}
	want := map[string]any{"stepSetId": e.id(ticket), "runId": runID, "ticketRef": ticket, "revision": float64(1), "actor": "u-appr"}
	for k, w := range want {
		if ev[0][k] != w {
			t.Errorf("event %s = %v, want %v", k, ev[0][k], w)
		}
	}
	wantStatus(t, e.do("POST", "/v1/phases/run", tokQA, phaseC), http.StatusAccepted)
}

func TestSteps_AC4_onlyAnApproverMayAcceptOrReject(t *testing.T) {
	e := newEnv(t)
	for _, tok := range []string{tokQA, tokViewer} {
		wantCode(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tok, ""), http.StatusForbidden, "forbidden")
		wantCode(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/reject", tok, `{"reason":"no"}`), http.StatusForbidden, "forbidden")
	}
	wantCode(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokApprover, editBody), http.StatusForbidden, "forbidden")
	wantCode(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokViewer, editBody), http.StatusForbidden, "forbidden")
	if len(e.bus.Events()) != 0 || e.gate.calls != 0 {
		t.Error("a refused call had an effect")
	}
}

func TestSteps_AC4_acceptSupersedesEarlierRevisionsAndIsIdempotent(t *testing.T) {
	e := newEnv(t)
	var v2 view
	decode(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, editBody), &v2)
	wantStatus(t, e.do("POST", "/v1/steps/"+v2.ID+"/accept", tokApprover, ""), http.StatusOK)

	if got := e.view(tokViewer, e.id(ticket)); got.Status != "superseded" {
		t.Errorf("revision 1 is %s", got.Status)
	}
	again := e.do("POST", "/v1/steps/"+v2.ID+"/accept", tokApprover, "")
	wantStatus(t, again, http.StatusOK)
	var got view
	decode(t, again, &got)
	if got.Status != "accepted" || got.Revision != 2 {
		t.Errorf("second accept = %+v", got)
	}
	wantCode(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tokApprover, ""), http.StatusConflict, "conflict")
}

func TestSteps_AC4_aPlanApprovalProjectDoesNotUnlockPhaseCOnAccept(t *testing.T) {
	e := newEnv(t)
	e.config.Set(project, common.ProjectConfig{Pipeline: &common.PipelineConfig{PlanApproval: true}}, nil)
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tokApprover, ""), http.StatusOK)
	if e.gate.calls != 0 {
		t.Error("phase C was unlocked although pipeline.planApproval is on")
	}
	if len(e.eventData(bus.TypeStepsAccepted)) != 1 {
		t.Error("steps.accepted was not published")
	}
}

func TestSteps_AC4_aStepSetThatFailsValidationCannotBeAccepted(t *testing.T) {
	e := newEnv(t)
	bad := e.id("FQA-bad")
	e.store.Seed(steps.Revision{
		ProjectID: project, CreatedAt: e.now,
		Set: common.TestStepSet{ID: bad, RunID: runID, TicketRef: "FQA-bad", Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi,
			Steps: []common.Step{step("st_X", "AC-1", 1, "", "")}},
	})
	msg := wantCode(t, e.do("POST", "/v1/steps/"+bad+"/accept", tokApprover, ""), http.StatusUnprocessableEntity, "unprocessable")
	if !strings.Contains(msg, "no action") {
		t.Errorf("message = %q", msg)
	}
	if len(e.bus.Events()) != 0 {
		t.Error("an event was published")
	}
}

func TestSteps_AC4_aTicketlessAcceptWritesAWouldWriteEntryInsteadOfJira(t *testing.T) {
	e := newEnv(t)
	e.tickets["TL-1"] = true
	e.seed("TL-1", "run-tl")
	e.config.Set(project, common.ProjectConfig{Jira: &common.JiraConfig{StepsTarget: common.StepsTargetAttachment}}, nil)
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id("TL-1")+"/accept", tokApprover, ""), http.StatusOK)

	raw, ok := e.bundle.File("run-tl", "events.jsonl")
	if !ok || !strings.Contains(string(raw), `"would_write"`) || !strings.Contains(string(raw), `"target":"attachment"`) || !strings.Contains(string(raw), `"stepSetId":"`+e.id("TL-1")+`"`) {
		t.Fatalf("bundle events = %q", raw)
	}
	ev := e.eventData(bus.TypeStepsAccepted)
	if len(ev) != 1 || ev[0]["ticketless"] != true {
		t.Errorf("accepted event = %v", ev)
	}
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id("TL-1")+"/accept", tokApprover, ""), http.StatusOK)
	if len(e.eventData(bus.TypeStepsAccepted)) != 1 {
		t.Error("a repeated ticketless accept published again")
	}
	if got, _ := e.bundle.File("run-tl", "events.jsonl"); strings.Count(string(got), "would_write") != 1 {
		t.Errorf("would-write entries: %q", got)
	}

	linked := e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tokApprover, "")
	wantStatus(t, linked, http.StatusOK)
	if _, ok := e.bundle.File(runID, "events.jsonl"); ok {
		t.Error("a Jira-linked accept wrote a would-write entry")
	}
}

func TestSteps_AC4_aLostAcceptEventIsPublishedAgainByARepeatedAccept(t *testing.T) {
	failing := &flakyPublisher{FakeBus: bus.NewFakeBus("qa-api"), fail: true}
	e := newEnv(t, func(c *steps.Config) { c.Publisher = failing })
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tokApprover, ""), http.StatusOK)
	if len(failing.EventsOfType(bus.TypeStepsAccepted)) != 0 {
		t.Fatal("the failing publisher recorded an event")
	}
	failing.fail = false
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tokApprover, ""), http.StatusOK)
	if len(failing.EventsOfType(bus.TypeStepsAccepted)) != 1 {
		t.Error("the repeated accept did not publish")
	}
}

type flakyPublisher struct {
	*bus.FakeBus
	fail bool
}

func (f *flakyPublisher) Publish(ctx context.Context, evt bus.Event) error {
	if f.fail {
		return errors.New("bus down")
	}
	return f.FakeBus.Publish(ctx, evt)
}

func TestSteps_AC5_wholeSetAndStepCommentsAreResolvedByTheNextAIRevision(t *testing.T) {
	e := newEnv(t)
	url := "/v1/steps/" + e.id(ticket) + "/comments"
	wantCode(t, e.do("POST", url, tokQA, `{"body":"   "}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", url, tokQA, `{"body":"x","stepId":"st_nope"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", url, tokViewer, `{"body":"x"}`), http.StatusForbidden, "forbidden")

	rec := e.do("POST", url, tokQA, `{"body":"Add the ES locale"}`)
	wantStatus(t, rec, http.StatusCreated)
	var whole comment
	decode(t, rec, &whole)
	if whole.StepID != nil || whole.Author != "u-qa" || whole.StepSetID != e.id(ticket) || whole.ResolvedByRevision != nil {
		t.Errorf("whole-set comment = %+v", whole)
	}
	e.now = e.now.Add(time.Minute)
	rec = e.do("POST", url, tokQA, `{"stepId":"st_B","body":"Name the error message"}`)
	wantStatus(t, rec, http.StatusCreated)

	v := e.view(tokViewer, e.id(ticket))
	if len(v.Comments) != 2 {
		t.Fatalf("comments = %+v", v.Comments)
	}
	if v.Comments[0].StepID != nil || v.Comments[1].StepID == nil || *v.Comments[1].StepID != "st_B" {
		t.Errorf("stepId null vs set: %+v", v.Comments)
	}
	if v.Comments[0].ResolvedByRevision != nil || v.Comments[1].ResolvedByRevision != nil {
		t.Error("a comment is resolved before an AI revision")
	}

	e.aiRevision(2, "ai_rework")
	v = e.view(tokViewer, e.id(ticket))
	for _, c := range v.Comments {
		if c.ResolvedByRevision == nil || *c.ResolvedByRevision != 2 {
			t.Errorf("comment %s resolvedByRevision = %v, want 2", c.ID, c.ResolvedByRevision)
		}
	}
	list := e.do("GET", url, tokViewer, "")
	wantStatus(t, list, http.StatusOK)
	var page struct {
		Items []comment `json:"items"`
	}
	decode(t, list, &page)
	if len(page.Items) != 2 || page.Items[0].ResolvedByRevision == nil {
		t.Errorf("GET comments = %+v", page.Items)
	}
}

// aiRevision stores revision n written by the AI and announces it as the worker
// does, which is what resolves the comments of the older revisions.
func (e *env) aiRevision(n int, source string) {
	e.t.Helper()
	id := e.id(ticket) + "-ai"
	e.store.Seed(steps.Revision{
		ProjectID: project, Author: "ai", CreatedAt: e.now,
		Set: common.TestStepSet{ID: id, RunID: "run-2", TicketRef: ticket, Revision: n, Status: common.StepSetStatusInReview, Source: common.StepSource(source),
			Steps: []common.Step{step("st_A", "AC-1", 1, "Open the refund form", "The form shows the order total")}},
	})
	err := e.bus.Publish(context.Background(), bus.Event{Type: bus.TypeStepsRevised, Data: map[string]any{
		"stepSetId": id, "runId": "run-2", "ticketRef": ticket, "revision": n, "source": source, "projectId": project,
	}})
	if err != nil {
		e.t.Fatal(err)
	}
}

func TestSteps_AC5_aHumanRevisionResolvesNothingAndOpenCommentsCarryForward(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/comments", tokQA, `{"body":"Keep AC-1 first"}`), http.StatusCreated)
	var v2 view
	decode(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, editBody), &v2)
	if len(v2.Comments) != 1 || v2.Comments[0].ResolvedByRevision != nil || v2.Comments[0].StepSetID != e.id(ticket) {
		t.Fatalf("open comment on revision 2 = %+v", v2.Comments)
	}
	e.aiRevision(3, "ai")
	got := e.view(tokViewer, v2.ID)
	if len(got.Comments) != 0 {
		t.Errorf("a resolved comment of revision 1 still shows on revision 2: %+v", got.Comments)
	}
	if first := e.view(tokViewer, e.id(ticket)); len(first.Comments) != 1 || *first.Comments[0].ResolvedByRevision != 3 {
		t.Errorf("revision 1 comments = %+v", first.Comments)
	}
}

func TestSteps_AC5_theRevisedHandlerSkipsEventsItCannotUse(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/comments", tokQA, `{"body":"x"}`), http.StatusCreated)
	for _, data := range []map[string]any{
		{"stepSetId": "s", "runId": "r", "ticketRef": ticket, "revision": 2, "source": "human", "projectId": project},
		{"stepSetId": "s", "runId": "r", "ticketRef": ticket, "revision": 2, "source": "ai_rework"},
	} {
		if err := e.bus.Publish(context.Background(), bus.Event{Type: bus.TypeStepsRevised, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	if v := e.view(tokViewer, e.id(ticket)); v.Comments[0].ResolvedByRevision != nil {
		t.Error("an event without project or from a human resolved a comment")
	}
}

func TestSteps_AC6_rejectStoresTheReasonAndShowsItOnTheWorkbench(t *testing.T) {
	e := newEnv(t)
	url := "/v1/steps/" + e.id(ticket) + "/reject"
	wantCode(t, e.do("POST", url, tokApprover, `{"reason":"  "}`), http.StatusUnprocessableEntity, "unprocessable")
	rec := e.do("POST", url, tokApprover, `{"reason":"AC-3 has no negative step"}`)
	wantStatus(t, rec, http.StatusOK)
	var v view
	decode(t, rec, &v)
	if v.Status != "rejected" || v.RejectionReason != "AC-3 has no negative step" {
		t.Fatalf("rejected = %+v", v)
	}
	got := e.view(tokViewer, e.id(ticket))
	if got.Status != "rejected" || got.RejectionReason != "AC-3 has no negative step" || len(got.Comments) != 1 || got.Comments[0].Author != "u-appr" || got.Comments[0].StepID != nil {
		t.Errorf("GET after reject = %+v", got)
	}
	wantCode(t, e.do("POST", url, tokApprover, `{"reason":"again"}`), http.StatusConflict, "conflict")
	wantCode(t, e.do("PUT", "/v1/steps/"+e.id(ticket), tokQA, editBody), http.StatusConflict, "conflict")
	wantCode(t, e.do("POST", "/v1/steps/"+e.id(ticket)+"/accept", tokApprover, ""), http.StatusConflict, "conflict")
	if len(e.bus.Events()) != 0 {
		t.Error("a rejection published an event")
	}
}

func TestSteps_AC6_aStepSetOfAnotherProjectOrTenantIsNotFound(t *testing.T) {
	e := newEnv(t)
	e.store.Seed(steps.Revision{
		ProjectID: "p-other", CreatedAt: e.now,
		Set: common.TestStepSet{ID: "foreign", RunID: "r", TicketRef: ticket, Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi,
			Steps: []common.Step{step("st_F", "AC-1", 1, "a", "b")}},
	})
	wantCode(t, e.do("GET", "/v1/steps/foreign", tokQA, ""), http.StatusNotFound, "not_found")
	wantCode(t, e.do("POST", "/v1/steps/foreign/accept", tokApprover, ""), http.StatusNotFound, "not_found")
	rec := e.do("GET", "/v1/steps?ticketRef="+ticket, tokQA, "")
	if strings.Contains(rec.Body.String(), "foreign") {
		t.Errorf("list leaks another project: %s", rec.Body.String())
	}
	if rec := e.do("GET", "/v1/steps/"+e.id(ticket), tokOther, ""); rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
		t.Errorf("another tenant read the set: %d", rec.Code)
	}
}

func TestSteps_AC6_aConfigThatIsNotReadyMountsNothing(t *testing.T) {
	for name, mutate := range map[string]func(*steps.Config){
		"no store":     func(c *steps.Config) { c.Store = nil },
		"no engine":    func(c *steps.Config) { c.Steps = nil },
		"no publisher": func(c *steps.Config) { c.Publisher = nil },
	} {
		e := newEnv(t, mutate)
		if e.api != nil {
			t.Errorf("%s: Mount returned an API", name)
		}
		if rec := e.do("GET", "/v1/steps?ticketRef="+ticket, tokQA, ""); rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: GET /v1/steps = %d", name, rec.Code)
		}
	}
}

func TestSteps_AC6_everyRouteHasARoleRule(t *testing.T) {
	routes := map[string]string{
		"GET " + steps.ListPath: "", "GET " + steps.SetPath: "", "PUT " + steps.SetPath: "", "GET " + steps.CommentsPath: "",
		"POST " + steps.CommentsPath: "", "POST " + steps.ReworkPath: "", "POST " + steps.AcceptPath: "", "POST " + steps.RejectPath: "",
	}
	for key := range routes {
		parts := strings.SplitN(key, " ", 2)
		rule, ok := auth.Routes.Lookup(parts[0], parts[1])
		if !ok || !rule.Project {
			t.Errorf("%s has no project scoped role rule", key)
		}
	}
}
