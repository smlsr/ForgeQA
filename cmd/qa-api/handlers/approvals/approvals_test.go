package approvals_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"

	approvalsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func planURL(runID string) string { return "/v1/runs/" + runID + "/plan" }

func TestPlan_AC1_aRunWithStage06OutputReturnsCasesRTMAndDecisions(t *testing.T) {
	g := newRig(t)
	rec := g.get(authtest.TokenT1Viewer, planURL(g.run.ID))
	body := decode[struct {
		Cases []struct {
			ID       string   `json:"id"`
			ACIDs    []string `json:"acIds"`
			SkillKey string   `json:"skillKey"`
			Decision string   `json:"decision"`
			AssetID  string   `json:"assetId"`
		} `json:"cases"`
		RTM []struct {
			ACID    string   `json:"acId"`
			CaseIDs []string `json:"caseIds"`
		} `json:"rtm"`
		Applicability []json.RawMessage `json:"applicability"`
		Selections    []json.RawMessage `json:"selections"`
		Gates         []json.RawMessage `json:"gates"`
		Estimates     struct {
			Cases int `json:"cases"`
		} `json:"estimates"`
		Approval struct {
			State *string `json:"state"`
		} `json:"approval"`
	}](t, rec, http.StatusOK)
	if len(body.Cases) != 2 || body.Cases[0].SkillKey != "gotest-unit" || body.Cases[0].Decision != "reuse" || body.Cases[0].AssetID != "ta-1" {
		t.Fatalf("cases = %+v", body.Cases)
	}
	if body.Cases[1].SkillKey != "twoway-voice-e2e" || body.Cases[1].Decision != "new" {
		t.Fatalf("case C-2 = %+v", body.Cases[1])
	}
	acs := map[string]bool{}
	for _, e := range body.RTM {
		if len(e.CaseIDs) < 1 {
			t.Errorf("rtm %s maps to no case", e.ACID)
		}
		acs[e.ACID] = true
	}
	if !acs["AC-1"] || !acs["AC-2"] {
		t.Fatalf("rtm = %+v", body.RTM)
	}
	if len(body.Applicability) != 1 || len(body.Selections) != 1 || len(body.Gates) != 1 || body.Estimates.Cases != 2 {
		t.Fatalf("applicability %d selections %d gates %d estimates %+v", len(body.Applicability), len(body.Selections), len(body.Gates), body.Estimates)
	}
	if body.Approval.State != nil {
		t.Fatalf("approval.state = %v, want null", *body.Approval.State)
	}
}

func TestPlan_AC1_beforeStage06TheAnswerIs200WithEmptyArraysAndNullApproval(t *testing.T) {
	g := newRig(t)
	run := g.newRun(t, "FQA-2", false)
	rec := g.get(authtest.TokenT1QA, planURL(run.ID))
	body := decode[map[string]json.RawMessage](t, rec, http.StatusOK)
	for _, k := range []string{"cases", "rtm", "applicability", "selections", "gates"} {
		if string(body[k]) != "[]" {
			t.Errorf("%s = %s, want []", k, body[k])
		}
	}
	var ap map[string]json.RawMessage
	if err := json.Unmarshal(body["approval"], &ap); err != nil || string(ap["state"]) != "null" {
		t.Fatalf("approval = %s", body["approval"])
	}
}

func TestPlan_AC1_anUnknownRunAndARunOfAnotherProjectAreNotFound(t *testing.T) {
	g := newRig(t)
	wantError(t, g.get(authtest.TokenT1QA, planURL("no-such-run")), http.StatusNotFound, "not_found")
	other := g.do(http.MethodGet, planURL(g.run.ID), "", as(authtest.TokenT1Loom), project(authtest.ProjectLoom))
	wantError(t, other, http.StatusNotFound, "not_found")
	otherTenant := g.do(http.MethodGet, planURL(g.run.ID), "", as(authtest.TokenT2QA), project(authtest.ProjectHOS))
	if otherTenant.Code != http.StatusNotFound {
		t.Fatalf("another tenant: %d %s", otherTenant.Code, otherTenant.Body.String())
	}
	noProject := g.do(http.MethodGet, planURL(g.run.ID), "", as(authtest.TokenT1QA))
	wantError(t, noProject, http.StatusBadRequest, "bad_request")
}

func TestPlan_AC2_reworkWithoutAReasonIs422ReasonRequired(t *testing.T) {
	g := newRig(t)
	for _, body := range []string{`{"decision":"rework"}`, `{"decision":"rework","reason":"  "}`} {
		wantError(t, g.post(authtest.TokenT1Approver, planURL(g.run.ID), body), http.StatusUnprocessableEntity, "reason_required")
	}
	if got := g.runStatus(t, "FQA-1"); got != common.RunStatusAwaiting {
		t.Fatalf("run status = %s, want awaiting", got)
	}
}

func TestPlan_AC2_aSecondDecisionAfterApproveIs409AlreadyDecided(t *testing.T) {
	g := newRig(t)
	decode[approvalsapi.PlanDecision](t, g.post(authtest.TokenT1Approver, planURL(g.run.ID), `{"decision":"approve"}`), http.StatusOK)
	for _, body := range []string{`{"decision":"approve"}`, `{"decision":"rework","reason":"again"}`} {
		wantError(t, g.post(authtest.TokenT1Approver, planURL(g.run.ID), body), http.StatusConflict, "already_decided")
	}
}

func TestPlan_AC2_badBodiesAreRefused(t *testing.T) {
	g := newRig(t)
	wantError(t, g.post(authtest.TokenT1Approver, planURL(g.run.ID), `{"decision":"maybe"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantError(t, g.post(authtest.TokenT1Approver, planURL(g.run.ID), `{}`), http.StatusUnprocessableEntity, "unprocessable")
	long := `{"decision":"rework","reason":"` + repeat("x", 2001) + `"}`
	wantError(t, g.post(authtest.TokenT1Approver, planURL(g.run.ID), long), http.StatusUnprocessableEntity, "unprocessable")
	if rec := g.post(authtest.TokenT1Approver, planURL(g.run.ID), `{"decision":"approve","extra":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: %d %s", rec.Code, rec.Body.String())
	}
	wantError(t, g.post(authtest.TokenT1Approver, planURL("no-such-run"), `{"decision":"approve"}`), http.StatusNotFound, "not_found")
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for range n {
		out = append(out, s...)
	}
	return string(out)
}

func TestPlan_AC3_theApproverApprovesTheRunResumesAndTheBusHearsIt(t *testing.T) {
	g := newRig(t)
	rec := g.post(authtest.TokenT1Approver, planURL(g.run.ID), `{"decision":"approve"}`)
	got := decode[approvalsapi.PlanDecision](t, rec, http.StatusOK)
	if got.RunID != g.run.ID || got.State != "approved" || got.Actor != "u-appr" {
		t.Fatalf("decision = %+v", got)
	}
	if status := g.runStatus(t, "FQA-1"); status != common.RunStatusRunning {
		t.Fatalf("run status = %s, want running", status)
	}
	if n := len(g.bus.EventsOfType(bus.TypeRunResumed)); n != 1 {
		t.Fatalf("run.resumed events = %d", n)
	}
	decided := g.bus.EventsOfType(bus.TypeApprovalDecided)
	if len(decided) != 1 || decided[0].Data["kind"] != "plan" || decided[0].Data["state"] != "approved" {
		t.Fatalf("approval.decided = %+v", decided)
	}
	after := decode[struct {
		Approval struct {
			State string `json:"state"`
			Actor string `json:"actor"`
		} `json:"approval"`
	}](t, g.get(authtest.TokenT1Viewer, planURL(g.run.ID)), http.StatusOK)
	if after.Approval.State != "approved" || after.Approval.Actor != "u-appr" {
		t.Fatalf("approval after = %+v", after.Approval)
	}
	inbox := decode[page](t, g.get(authtest.TokenT1Viewer, "/v1/approvals?kind=plan"), http.StatusOK)
	if len(inbox.Items) != 1 || inbox.Items[0].State != common.ApprovalApproved || inbox.Items[0].Link != "/qa/runs/"+g.run.ID+"/plan" {
		t.Fatalf("inbox = %+v", inbox.Items)
	}
}

func TestPlan_AC3_reworkResumesFromS06WithTheReason(t *testing.T) {
	g := newRig(t)
	rec := g.post(authtest.TokenT1Approver, planURL(g.run.ID), `{"decision":"rework","reason":"AC-3 has no case"}`)
	if got := decode[approvalsapi.PlanDecision](t, rec, http.StatusOK); got.State != "rework" {
		t.Fatalf("decision = %+v", got)
	}
	ev := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(ev) != 1 || ev[0].Data["fromStage"] != "S06" || ev[0].Data["instruction"] != "AC-3 has no case" || ev[0].Data["mode"] != "steps_rework" {
		t.Fatalf("run.resumed = %+v", ev)
	}
}

func TestPlan_AC3_onlyAnApproverMayDecideAndTheRunMustBeWaiting(t *testing.T) {
	g := newRig(t)
	for _, token := range []string{authtest.TokenT1QA, authtest.TokenT1Viewer} {
		wantError(t, g.post(token, planURL(g.run.ID), `{"decision":"approve"}`), http.StatusForbidden, "forbidden")
	}
	if rec := g.do(http.MethodPost, planURL(g.run.ID), `{"decision":"approve"}`, project(authtest.ProjectHOS)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rec.Code)
	}
	g.stages.SetRunStatus(g.run.ID, common.RunStatusRunning)
	wantError(t, g.post(authtest.TokenT1Approver, planURL(g.run.ID), `{"decision":"approve"}`), http.StatusConflict, "conflict")
}

func TestPlan_AC3_aLostEventStillAnswers200(t *testing.T) {
	g := newRig(t, withBus(failingBus{}))
	rec := g.post(authtest.TokenT1Approver, planURL(g.run.ID), `{"decision":"approve"}`)
	if got := decode[approvalsapi.PlanDecision](t, rec, http.StatusOK); got.State != "approved" {
		t.Fatalf("decision = %+v", got)
	}
}

func TestApprovals_AC4_approvingACostlySkillRunsItsHandlerOnceAndResumesTheRun(t *testing.T) {
	g := newRig(t)
	calls := 0
	if err := g.reg.Register(common.ApprovalKindCostlySkill, func(ctx context.Context, d approvals.Decision) error {
		calls++
		return approvals.Resumer{Runs: g.runs, Bus: g.bus}.Resume(ctx, common.Run{ID: d.RunID, ProjectID: d.ProjectID}, common.StageS06, d.Actor, nil)
	}); err != nil {
		t.Fatal(err)
	}
	a := g.request(t, common.ApprovalKindCostlySkill, "twoway-voice-e2e", g.run.ID, "")
	rec := g.post(authtest.TokenT1Approver, "/v1/approvals/"+a.ID, `{"decision":"approve","reason":"needed for AC-3"}`)
	item := decode[approvalsapi.Item](t, rec, http.StatusOK)
	if item.State != common.ApprovalApproved || item.DecidedBy != "u-appr" || item.Reason != "needed for AC-3" || item.Subject != "twoway-voice-e2e" {
		t.Fatalf("item = %+v", item)
	}
	if calls != 1 || g.runStatus(t, "FQA-1") != common.RunStatusRunning {
		t.Fatalf("handler calls %d, run %s", calls, g.runStatus(t, "FQA-1"))
	}
	wantError(t, g.post(authtest.TokenT1Approver, "/v1/approvals/"+a.ID, `{"decision":"approve"}`), http.StatusConflict, "already_decided")
	if calls != 1 {
		t.Fatalf("handler ran %d times", calls)
	}
}

func TestApprovals_AC5_aQAUserCannotDecideARiskAndAnApproverCannotDecideAStrategyProposal(t *testing.T) {
	g := newRig(t)
	risk := g.request(t, common.ApprovalKindRisk, "AC-2", g.run.ID, "")
	strategy := g.request(t, common.ApprovalKindStrategyProposal, "sp-1", "", "")
	wantError(t, g.post(authtest.TokenT1QA, "/v1/approvals/"+risk.ID, `{"decision":"approve","reason":"ok"}`), http.StatusForbidden, "forbidden")
	wantError(t, g.post(authtest.TokenT1Approver, "/v1/approvals/"+strategy.ID, `{"decision":"approve"}`), http.StatusForbidden, "forbidden")
	for _, id := range []string{risk.ID, strategy.ID} {
		if got := decode[approvalsapi.Item](t, g.get(authtest.TokenT1QA, "/v1/approvals/"+id), http.StatusOK); got.State != common.ApprovalPending {
			t.Fatalf("a refused decision changed %s to %s", id, got.State)
		}
	}
}

func TestApprovals_AC5_aTenantAdminMayDecideEveryKind(t *testing.T) {
	g := newRig(t)
	strategy := g.request(t, common.ApprovalKindStrategyProposal, "sp-1", "", "")
	memory := g.request(t, common.ApprovalKindMemory, "m-1", "", "")
	route := g.request(t, common.ApprovalKindRouteRequest, "rr-1", "", "")
	for _, a := range []common.Approval{strategy, memory, route} {
		item := decode[approvalsapi.Item](t, g.post(authtest.TokenT1Admin, "/v1/approvals/"+a.ID, `{"decision":"reject","reason":"not now"}`), http.StatusOK)
		if item.State != common.ApprovalRejected || item.DecidedBy != "u-admin" {
			t.Fatalf("item = %+v", item)
		}
	}
}

func TestApprovals_AC5_everyRouteHasARoleRuleAndTheRolesFit(t *testing.T) {
	g := newRig(t)
	var routes []string
	err := chi.Walk(g.h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		rule, ok := auth.Routes.Lookup(method, route)
		if !ok {
			t.Errorf("%s %s has no line in auth.Routes", method, route)
		}
		if !rule.Project {
			t.Errorf("%s %s is not project scoped", method, route)
		}
		routes = append(routes, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET " + approvalsapi.PlanPath, "POST " + approvalsapi.PlanPath,
		"GET " + approvalsapi.ListPath, "GET " + approvalsapi.ApprovalPath, "POST " + approvalsapi.ApprovalPath,
	}
	slices.Sort(routes)
	slices.Sort(want)
	if !slices.Equal(routes, want) {
		t.Errorf("routes = %v, want %v", routes, want)
	}
	for _, p := range []struct{ method, pattern string }{{"POST", approvalsapi.PlanPath}, {"POST", approvalsapi.ApprovalPath}} {
		rule, _ := auth.Routes.Lookup(p.method, p.pattern)
		if !rule.Allows([]common.Role{common.RoleApprover}) || rule.Allows([]common.Role{common.RoleQa}) || rule.Allows([]common.Role{common.RoleViewer}) {
			t.Errorf("%s %s roles = %v", p.method, p.pattern, rule.Roles)
		}
	}
}

func TestApprovals_AC5_mountOnlyMountsWhatItHasCollaboratorsFor(t *testing.T) {
	g := newRig(t)
	cases := map[string]struct {
		cfg  approvalsapi.Config
		want int
	}{
		"empty": {approvalsapi.Config{}, 0},
		"inbox": {approvalsapi.Config{Inbox: g.svc}, 3},
		"plans": {approvalsapi.Config{Plans: g.plans}, 2},
	}
	for name, c := range cases {
		r := chi.NewRouter()
		approvalsapi.Mount(r, c.cfg)
		n := 0
		_ = chi.Walk(r, func(string, string, http.Handler, ...func(http.Handler) http.Handler) error { n++; return nil })
		if n != c.want {
			t.Errorf("%s: mounted %d routes, want %d", name, n, c.want)
		}
	}
}

func TestApprovals_AC6_theInboxListsFiltersAndPaginatesWithSummaryAndLink(t *testing.T) {
	g := newRig(t)
	a := g.request(t, common.ApprovalKindMemory, "m-1", "", "")
	g.clock.Advance(1_000_000_000)
	b := g.request(t, common.ApprovalKindStrategyProposal, "sp-1", "", `{"title":"weight perf"}`)
	g.clock.Advance(1_000_000_000)
	c := g.request(t, common.ApprovalKindRisk, "AC-2", g.run.ID, `{"ticketRef":"FQA-1"}`)

	all := decode[page](t, g.get(authtest.TokenT1Viewer, "/v1/approvals"), http.StatusOK)
	if !slices.Equal(itemIDs(all.Items), []string{c.ID, b.ID, a.ID}) || all.NextCursor != nil {
		t.Fatalf("all = %v next %v", itemIDs(all.Items), all.NextCursor)
	}
	sp := all.Items[1]
	if sp.Link != "/qa/strategies/proposals/sp-1" || sp.Summary == "" || sp.ExpiresAt == nil || sp.RequestedBy != "worker" {
		t.Fatalf("strategy proposal item = %+v", sp)
	}

	kind := decode[page](t, g.get(authtest.TokenT1Viewer, "/v1/approvals?kind=memory"), http.StatusOK)
	if !slices.Equal(itemIDs(kind.Items), []string{a.ID}) {
		t.Fatalf("kind filter = %v", itemIDs(kind.Items))
	}
	if _, err := g.svc.Decide(context.Background(), a.ID, common.ApprovalDecision{Approve: true, Actor: "u-admin"}); err != nil {
		t.Fatal(err)
	}
	pending := decode[page](t, g.get(authtest.TokenT1Viewer, "/v1/approvals?state=pending"), http.StatusOK)
	if !slices.Equal(itemIDs(pending.Items), []string{c.ID, b.ID}) {
		t.Fatalf("pending = %v", itemIDs(pending.Items))
	}

	first := decode[page](t, g.get(authtest.TokenT1Viewer, "/v1/approvals?limit=2"), http.StatusOK)
	if len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page = %v next %v", itemIDs(first.Items), first.NextCursor)
	}
	second := decode[page](t, g.get(authtest.TokenT1Viewer, "/v1/approvals?limit=2&cursor="+*first.NextCursor), http.StatusOK)
	if !slices.Equal(itemIDs(second.Items), []string{a.ID}) || second.NextCursor != nil {
		t.Fatalf("second page = %v next %v", itemIDs(second.Items), second.NextCursor)
	}
	empty := decode[page](t, g.get(authtest.TokenT1Viewer, "/v1/approvals?kind=steps"), http.StatusOK)
	if len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("empty = %+v", empty)
	}

	for _, bad := range []string{"?kind=nope", "?state=nope", "?cursor=nope", "?limit=0"} {
		wantError(t, g.get(authtest.TokenT1Viewer, "/v1/approvals"+bad), http.StatusBadRequest, "bad_request")
	}
	loom := g.do(http.MethodGet, "/v1/approvals", "", as(authtest.TokenT1Loom), project(authtest.ProjectLoom))
	if got := decode[page](t, loom, http.StatusOK); len(got.Items) != 0 {
		t.Fatalf("p-loom sees %d approvals of p-hos", len(got.Items))
	}
}

func TestApprovals_AC6_oneApprovalIsReadableAndAnotherProjectGets404(t *testing.T) {
	g := newRig(t)
	a := g.request(t, common.ApprovalKindRisk, "AC-2", g.run.ID, `{"ticketRef":"FQA-1"}`)
	item := decode[approvalsapi.Item](t, g.get(authtest.TokenT1Viewer, "/v1/approvals/"+a.ID), http.StatusOK)
	if item.ID != a.ID || item.Kind != common.ApprovalKindRisk || item.Link != "/qa/runs/"+g.run.ID {
		t.Fatalf("item = %+v", item)
	}
	wantError(t, g.get(authtest.TokenT1Viewer, "/v1/approvals/nope"), http.StatusNotFound, "not_found")
	other := g.do(http.MethodGet, "/v1/approvals/"+a.ID, "", as(authtest.TokenT1Loom), project(authtest.ProjectLoom))
	wantError(t, other, http.StatusNotFound, "not_found")
	post := g.do(http.MethodPost, "/v1/approvals/"+a.ID, `{"decision":"approve","reason":"x"}`, as(authtest.TokenT1Admin), project(authtest.ProjectLoom))
	wantError(t, post, http.StatusNotFound, "not_found")
}

func TestApprovals_AC6_decisionBodiesAreValidated(t *testing.T) {
	g := newRig(t)
	a := g.request(t, common.ApprovalKindMemory, "m-1", "", "")
	url := "/v1/approvals/" + a.ID
	wantError(t, g.post(authtest.TokenT1Admin, url, `{"decision":"rework"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantError(t, g.post(authtest.TokenT1Admin, url, `{}`), http.StatusUnprocessableEntity, "unprocessable")
	wantError(t, g.post(authtest.TokenT1Admin, url, `{"decision":"approve","reason":"`+repeat("x", 2001)+`"}`), http.StatusUnprocessableEntity, "unprocessable")
	if rec := g.post(authtest.TokenT1Admin, url, `{"decision":"approve","extra":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: %d %s", rec.Code, rec.Body.String())
	}
	if got := decode[approvalsapi.Item](t, g.get(authtest.TokenT1Admin, url), http.StatusOK); got.State != common.ApprovalPending {
		t.Fatalf("state = %s, want pending", got.State)
	}
}

func TestApprovals_AC6_rejectingAPlanFromTheInboxNeedsAReasonAndSendsTheRunBack(t *testing.T) {
	g := newRig(t)
	a := g.request(t, common.ApprovalKindPlan, g.run.ID, g.run.ID, "")
	url := "/v1/approvals/" + a.ID
	wantError(t, g.post(authtest.TokenT1Approver, url, `{"decision":"reject"}`), http.StatusUnprocessableEntity, "reason_required")
	item := decode[approvalsapi.Item](t, g.post(authtest.TokenT1Approver, url, `{"decision":"reject","reason":"cover AC-3"}`), http.StatusOK)
	if item.State != common.ApprovalRejected || item.Reason != "cover AC-3" {
		t.Fatalf("item = %+v", item)
	}
	ev := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(ev) != 1 || ev[0].Data["fromStage"] != "S06" {
		t.Fatalf("run.resumed = %+v", ev)
	}
}

func TestApprovals_AC6_aFailedHandlerIsAnErrorAndTheApprovalStaysPending(t *testing.T) {
	g := newRig(t)
	if err := g.reg.Register(common.ApprovalKindMemory, func(context.Context, approvals.Decision) error { return errors.New("boom") }); err != nil {
		t.Fatal(err)
	}
	a := g.request(t, common.ApprovalKindMemory, "m-1", "", "")
	rec := g.post(authtest.TokenT1Admin, "/v1/approvals/"+a.ID, `{"decision":"approve"}`)
	wantError(t, rec, http.StatusInternalServerError, "internal")
	if got := decode[approvalsapi.Item](t, g.get(authtest.TokenT1Admin, "/v1/approvals/"+a.ID), http.StatusOK); got.State != common.ApprovalPending {
		t.Fatalf("state = %s, want pending", got.State)
	}
}

func TestApprovals_AC6_aLostDecidedEventStillAnswers200WithTheStoredState(t *testing.T) {
	g := newRig(t, withBus(failingBus{}))
	a, err := g.svc.Request(context.Background(), common.ApprovalRequest{ProjectID: authtest.ProjectHOS, Kind: common.ApprovalKindMemory, Subject: "m-1"})
	if err == nil || a.ID == "" {
		t.Fatalf("Request: %+v %v", a, err)
	}
	item := decode[approvalsapi.Item](t, g.post(authtest.TokenT1Admin, "/v1/approvals/"+a.ID, `{"decision":"approve"}`), http.StatusOK)
	if item.State != common.ApprovalApproved {
		t.Fatalf("item = %+v", item)
	}
}
