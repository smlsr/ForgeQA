package approvals_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// allower records the skills it was asked to allow.
type allower struct {
	mu    sync.Mutex
	calls []string
}

func (a *allower) AllowSkill(_ context.Context, project, runID, skill, actor, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, project+"/"+runID+"/"+skill+"/"+actor)
	return nil
}

type riskLog struct{ risks []common.AcceptedRisk }

func (r *riskLog) AcceptRisk(_ context.Context, _, _ string, risk common.AcceptedRisk) error {
	r.risks = append(r.risks, risk)
	return nil
}

type strategyLog struct{ calls []string }

func (s *strategyLog) Decide(_ context.Context, _, id string, approve bool, actor, _ string) error {
	s.calls = append(s.calls, id+"/"+actor+"/"+map[bool]string{true: "approve", false: "reject"}[approve])
	return nil
}

type routeLog struct{ sent []string }

func (r *routeLog) MarkSent(_ context.Context, _, id, _ string) error {
	r.sent = append(r.sent, id)
	return nil
}

func TestApprovals_AC4_costlySkillApprovalResumesTheRunAndRunsItsHandlerOnce(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	skills := &allower{}
	eff := approvals.Effects{Skills: skills, Resumer: approvals.Resumer{Runs: g.runs, Bus: g.bus}}
	if err := eff.Register(g.reg); err != nil {
		t.Fatal(err)
	}
	a := g.request(t, common.ApprovalKindCostlySkill, "twoway-voice-e2e", g.run.ID, "")

	got, err := g.svc.Decide(ctx, a.ID, approve("u-appr"))
	if err != nil {
		t.Fatal(err)
	}
	if got.State != common.ApprovalApproved || got.DecidedBy != "u-appr" || got.DecidedAt == nil {
		t.Fatalf("approval = %+v", got)
	}
	if want := []string{projectID + "/" + g.run.ID + "/twoway-voice-e2e/u-appr"}; !slices.Equal(skills.calls, want) {
		t.Fatalf("AllowSkill calls = %v, want %v", skills.calls, want)
	}
	if status := g.runStatus(t, "FQA-1"); status != common.RunStatusRunning {
		t.Fatalf("run status = %s, want running", status)
	}
	resumed := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(resumed) != 1 || resumed[0].Data["allowedSkill"] != "twoway-voice-e2e" || resumed[0].Data["fromStage"] != "S06" {
		t.Fatalf("run.resumed = %+v", resumed)
	}

	// A repeat finds the approval decided; the handler does not run again.
	if _, err := g.svc.Decide(ctx, a.ID, approve("u-appr")); !errors.Is(err, ports.ErrAlreadyDecided) {
		t.Fatalf("second decision: %v", err)
	}
	if len(skills.calls) != 1 || len(g.bus.EventsOfType(bus.TypeRunResumed)) != 1 {
		t.Fatalf("handler ran again: %v", skills.calls)
	}
}

func TestApprovals_AC4_aRegisteredHandlerRunsExactlyOncePerApprovalEvenWhenCallersRace(t *testing.T) {
	g := newRig(t)
	h := &counter{}
	if err := g.reg.Register(common.ApprovalKindMemory, h.handle); err != nil {
		t.Fatal(err)
	}
	a := g.request(t, common.ApprovalKindMemory, "mem-1", "", "")

	var wg sync.WaitGroup
	var mu sync.Mutex
	var won, lost int
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := g.svc.Decide(context.Background(), a.ID, approve("u-admin"))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				won++
			case errors.Is(err, ports.ErrAlreadyDecided):
				lost++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if won != 1 || lost != 7 || h.count() != 1 {
		t.Fatalf("won %d lost %d handler calls %d, want 1, 7, 1", won, lost, h.count())
	}
	if n := len(g.bus.EventsOfType(bus.TypeApprovalDecided)); n != 1 {
		t.Fatalf("approval.decided published %d times", n)
	}
}

func TestApprovals_AC4_aHandlerThatFailsLeavesTheApprovalPendingAndPublishesNothing(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	h := &counter{err: errors.New("jira down")}
	if err := g.reg.Register(common.ApprovalKindRisk, h.handle); err != nil {
		t.Fatal(err)
	}
	a := g.request(t, common.ApprovalKindRisk, "AC-2", g.run.ID, "")

	_, err := g.svc.Decide(ctx, a.ID, approve("u-appr"))
	if err == nil || !strings.Contains(err.Error(), "jira down") {
		t.Fatalf("err = %v, want the handler error", err)
	}
	if _, err := g.svc.Await(ctx, a.ID); !errors.Is(err, ports.ErrAwaiting) {
		t.Fatalf("approval must be pending again, got %v", err)
	}
	if slices.Contains(g.eventTypes(), bus.TypeApprovalDecided) {
		t.Fatalf("no approval.decided for a failed effect: %v", g.eventTypes())
	}
	h.setErr(nil)
	if _, err := g.svc.Decide(ctx, a.ID, approve("u-appr")); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if h.count() != 2 {
		t.Fatalf("handler calls = %d, want the failed one and the retry", h.count())
	}
}

func TestApprovals_AC4_rejectionIsStoredWithItsReasonAndHandedToTheHandler(t *testing.T) {
	g := newRig(t)
	h := &counter{}
	if err := g.reg.Register(common.ApprovalKindSteps, h.handle); err != nil {
		t.Fatal(err)
	}
	a := g.request(t, common.ApprovalKindSteps, "ss-1", g.run.ID, `{"revision":2}`)
	got, err := g.svc.Decide(context.Background(), a.ID, reject("u-appr", "step 3 is vague"))
	if err != nil {
		t.Fatal(err)
	}
	if got.State != common.ApprovalRejected || got.Reason != "step 3 is vague" {
		t.Fatalf("approval = %+v", got)
	}
	if h.count() != 1 || h.calls[0].Approve || h.calls[0].Reason != "step 3 is vague" || string(h.calls[0].Payload) != `{"revision":2}` {
		t.Fatalf("handler saw %+v", h.calls)
	}
}

func TestApprovals_AC4_kindHandlersApplyTheirEffects(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	steps, memory, tracker := fakes.NewSteps(), fakes.NewMemory(), fakes.NewTracker().OnGetIssue("FQA-1", common.RawIssue{Key: "FQA-1"})
	risks, strategies, routes := &riskLog{}, &strategyLog{}, &routeLog{}
	eff := approvals.Effects{Steps: steps, Risks: risks, Tracker: tracker, Strategies: strategies, Memory: memory, Routes: routes}
	if err := eff.Register(g.reg); err != nil {
		t.Fatal(err)
	}
	if kinds := g.reg.Kinds(); !slices.Equal(kinds, []common.ApprovalKind{common.ApprovalKindPlan, common.ApprovalKindSteps, common.ApprovalKindRisk, common.ApprovalKindStrategyProposal, common.ApprovalKindMemory, common.ApprovalKindRouteRequest}) {
		t.Fatalf("registered kinds = %v", kinds)
	}

	set, err := steps.Generate(ctx, g.run, common.TestPlan{Cases: []common.TestCase{{ID: "C-1", ACIDs: []string{"AC-1"}, Steps: []string{"call"}, Expected: []string{"200"}}}}, common.CodeBrief{})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := memory.Propose(ctx, common.MemoryEntry{ProjectID: projectID, Section: common.MemorySection("qa_answers"), Body: "make run starts the stack"})
	if err != nil {
		t.Fatal(err)
	}

	decide := func(kind common.ApprovalKind, subject, payload string, d common.ApprovalDecision) {
		t.Helper()
		a := g.request(t, kind, subject, g.run.ID, payload)
		if _, err := g.svc.Decide(ctx, a.ID, d); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	decide(common.ApprovalKindSteps, set.ID, "", approve("u-appr"))
	decide(common.ApprovalKindRisk, "AC-2", `{"ticketRef":"FQA-1"}`, approve("u-appr"))
	decide(common.ApprovalKindStrategyProposal, "sp-1", "", approve("u-admin"))
	decide(common.ApprovalKindMemory, entry.ID, "", approve("u-admin"))
	decide(common.ApprovalKindRouteRequest, "rr-1", "", approve("u-admin"))

	if len(steps.CallsTo("Accept")) != 1 || steps.CallsTo("Accept")[0].Args[0] != set.ID {
		t.Fatalf("steps.Accept calls = %+v", steps.CallsTo("Accept"))
	}
	if len(risks.risks) != 1 || risks.risks[0] != (common.AcceptedRisk{ACID: "AC-2", Reason: "looks right", Actor: "u-appr"}) {
		t.Fatalf("accepted risks = %+v", risks.risks)
	}
	comments := tracker.CallsTo("UpsertComment")
	if len(comments) != 1 || comments[0].Args[0] != "FQA-1" || comments[0].Args[1] != "forge-qa:accepted-risk:AC-2" {
		t.Fatalf("jira comments = %+v", comments)
	}
	if !slices.Equal(strategies.calls, []string{"sp-1/u-admin/approve"}) {
		t.Fatalf("strategies = %v", strategies.calls)
	}
	if c := memory.CallsTo("Confirm"); len(c) != 1 || c[0].Args[0] != entry.ID {
		t.Fatalf("memory.Confirm calls = %+v", c)
	}
	if !slices.Equal(routes.sent, []string{"rr-1"}) {
		t.Fatalf("route requests sent = %v", routes.sent)
	}
}

func TestApprovals_AC4_rejectionEffectsAndMissingReasons(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	memory, steps, risks, routes, strategies := fakes.NewMemory(), fakes.NewSteps(), &riskLog{}, &routeLog{}, &strategyLog{}
	eff := approvals.Effects{Steps: steps, Risks: risks, Memory: memory, Routes: routes, Strategies: strategies}
	if err := eff.Register(g.reg); err != nil {
		t.Fatal(err)
	}
	entry, err := memory.Propose(ctx, common.MemoryEntry{ProjectID: projectID, Section: common.MemorySection("qa_answers"), Body: "x"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kind    common.ApprovalKind
		subject string
	}{
		{common.ApprovalKindMemory, entry.ID}, {common.ApprovalKindSteps, "ss-1"},
		{common.ApprovalKindRisk, "AC-9"}, {common.ApprovalKindRouteRequest, "rr-2"}, {common.ApprovalKindStrategyProposal, "sp-2"},
	} {
		a := g.request(t, c.kind, c.subject, g.run.ID, "")
		if _, err := g.svc.Decide(ctx, a.ID, reject("u-admin", "")); err != nil {
			t.Fatalf("%s: %v", c.kind, err)
		}
	}
	if len(memory.CallsTo("MarkStale")) != 1 || len(memory.CallsTo("Confirm")) != 0 {
		t.Fatalf("memory calls: %+v", memory.Calls())
	}
	if len(steps.CallsTo("Accept")) != 0 || len(risks.risks) != 0 || len(routes.sent) != 0 {
		t.Fatalf("a rejection must not accept, record or send: %v %v %v", steps.Calls(), risks.risks, routes.sent)
	}
	if !slices.Equal(strategies.calls, []string{"sp-2/u-admin/reject"}) {
		t.Fatalf("strategies = %v", strategies.calls)
	}

	a := g.request(t, common.ApprovalKindRisk, "AC-3", g.run.ID, "")
	_, err = g.svc.Decide(ctx, a.ID, common.ApprovalDecision{Approve: true, Actor: "u-appr"})
	if !errors.Is(err, approvals.ErrReasonRequired) {
		t.Fatalf("accepting a risk without a reason: %v", err)
	}
	b := g.request(t, common.ApprovalKindRisk, "AC-4", "", "")
	if _, err := g.svc.Decide(ctx, b.ID, approve("u-appr")); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("a risk approval without a run: %v", err)
	}
}

func TestApprovals_AC4_aKindWithoutAHandlerIsStillRecorded(t *testing.T) {
	g := newRig(t)
	a := g.request(t, common.ApprovalKindRouteRequest, "rr-1", "", "")
	got, err := g.svc.Decide(context.Background(), a.ID, approve("u-admin"))
	if err != nil || got.State != common.ApprovalApproved {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestApprovals_AC4_requestValidatesAndPublishesApprovalRequested(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	bad := []common.ApprovalRequest{
		{Kind: common.ApprovalKindRisk, Subject: "AC-1"},
		{ProjectID: projectID, Kind: common.ApprovalKind("nope"), Subject: "x"},
		{ProjectID: projectID, Kind: common.ApprovalKindRisk},
	}
	for _, req := range bad {
		if _, err := g.svc.Request(ctx, req); !errors.Is(err, ports.ErrInvalid) {
			t.Fatalf("Request(%+v): %v", req, err)
		}
	}
	a, err := g.svc.Request(ctx, common.ApprovalRequest{ProjectID: projectID, RunID: g.run.ID, Kind: common.ApprovalKindRisk, Subject: "AC-1"})
	if err != nil {
		t.Fatal(err)
	}
	if a.State != common.ApprovalPending || a.RequestedBy != "system" || a.CreatedAt == nil || a.ID == "" {
		t.Fatalf("approval = %+v", a)
	}
	ev := g.bus.EventsOfType(bus.TypeApprovalRequested)
	if len(ev) != 1 || ev[0].Data["approvalId"] != a.ID || ev[0].Data["kind"] != "risk" || ev[0].Data["runId"] != g.run.ID || ev[0].Data["subject"] != "AC-1" {
		t.Fatalf("approval.requested = %+v", ev)
	}
}

func TestApprovals_AC4_decideValidatesAndReportsUnknownIDs(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	if _, err := g.svc.Decide(ctx, "nope", approve("u")); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	if _, err := g.svc.Await(ctx, "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("await unknown id: %v", err)
	}
	a := g.request(t, common.ApprovalKindMemory, "m", "", "")
	if _, err := g.svc.Decide(ctx, a.ID, common.ApprovalDecision{Approve: true}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("no actor: %v", err)
	}
	if got, err := g.svc.Await(ctx, a.ID); !errors.Is(err, ports.ErrAwaiting) || got.ID != a.ID {
		t.Fatalf("await pending: %+v %v", got, err)
	}
	if _, err := g.svc.Decide(ctx, a.ID, approve("u")); err != nil {
		t.Fatal(err)
	}
	if got, err := g.svc.Await(ctx, a.ID); err != nil || got.State != common.ApprovalApproved {
		t.Fatalf("await decided: %+v %v", got, err)
	}
}

func TestApprovals_AC4_aLostDecidedEventKeepsTheDecision(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	svc, err := approvals.New(approvals.Deps{Store: g.store, Bus: failingBus{}, Registry: approvals.NewRegistry(), Clock: g.clock})
	if err != nil {
		t.Fatal(err)
	}
	a, err := svc.Request(ctx, common.ApprovalRequest{ProjectID: projectID, Kind: common.ApprovalKindMemory, Subject: "m"})
	if !errors.Is(err, approvals.ErrPublish) || a.ID == "" {
		t.Fatalf("Request: %+v %v", a, err)
	}
	got, err := svc.Decide(ctx, a.ID, approve("u"))
	if !errors.Is(err, approvals.ErrPublish) || got.State != common.ApprovalApproved {
		t.Fatalf("Decide: %+v %v", got, err)
	}
}

func TestApprovals_AC5_roleSetsPerKind(t *testing.T) {
	approverKinds := []common.ApprovalKind{common.ApprovalKindPlan, common.ApprovalKindSteps, common.ApprovalKindRisk, common.ApprovalKindCostlySkill}
	adminKinds := []common.ApprovalKind{common.ApprovalKindStrategyProposal, common.ApprovalKindMemory, common.ApprovalKindRouteRequest}
	for _, k := range approverKinds {
		for role, want := range map[common.Role]bool{
			common.RoleViewer: false, common.RoleQa: false, common.RoleApprover: true,
			common.RoleProjectAdmin: true, common.RoleTenantAdmin: true, common.RolePlatformAdmin: true,
		} {
			if got := approvals.MayDecide(k, []common.Role{role}); got != want {
				t.Errorf("MayDecide(%s, %s) = %v, want %v", k, role, got, want)
			}
		}
	}
	for _, k := range adminKinds {
		for role, want := range map[common.Role]bool{
			common.RoleViewer: false, common.RoleQa: false, common.RoleApprover: false,
			common.RoleProjectAdmin: true, common.RoleTenantAdmin: true, common.RolePlatformAdmin: true,
		} {
			if got := approvals.MayDecide(k, []common.Role{role}); got != want {
				t.Errorf("MayDecide(%s, %s) = %v, want %v", k, role, got, want)
			}
		}
	}
	if approvals.MayDecide(common.ApprovalKindRisk, nil) {
		t.Error("a caller without roles may decide nothing")
	}
	if !approvals.MayDecide(common.ApprovalKindMemory, []common.Role{common.RoleQa, common.RoleProjectAdmin}) {
		t.Error("any one sufficient role is enough")
	}
}

func TestApprovals_AC6_expirySweepExpiresApprovalsPastTheirTTL(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	h := &counter{}
	if err := g.reg.Register(common.ApprovalKindMemory, h.handle); err != nil {
		t.Fatal(err)
	}
	old := g.request(t, common.ApprovalKindMemory, "m-old", "", "")
	g.clock.Advance(48 * time.Hour)
	fresh := g.request(t, common.ApprovalKindMemory, "m-fresh", "", "")
	g.clock.Advance(25 * time.Hour) // old is 73 hours old, fresh 25.

	n, err := g.svc.Sweep(ctx)
	if err != nil || n != 1 {
		t.Fatalf("Sweep = %d, %v; want 1", n, err)
	}
	if got, _ := g.svc.Await(ctx, old.ID); got.State != common.ApprovalExpired {
		t.Fatalf("old = %+v", got)
	}
	if _, err := g.svc.Await(ctx, fresh.ID); !errors.Is(err, ports.ErrAwaiting) {
		t.Fatalf("fresh must stay pending: %v", err)
	}
	decided := g.bus.EventsOfType(bus.TypeApprovalDecided)
	if len(decided) != 1 || decided[0].Data["state"] != "expired" || decided[0].Data["approvalId"] != old.ID || decided[0].Data["actor"] != "system" {
		t.Fatalf("approval.decided = %+v", decided)
	}
	if _, err := g.svc.Decide(ctx, old.ID, approve("u")); !errors.Is(err, ports.ErrAlreadyDecided) {
		t.Fatalf("deciding an expired approval: %v", err)
	}
	if h.count() != 0 {
		t.Fatal("an expiry must not run the kind handler")
	}
	if n, err := g.svc.Sweep(ctx); err != nil || n != 0 {
		t.Fatalf("second sweep = %d, %v", n, err)
	}
}

func TestApprovals_AC6_aLateDecisionFindsTheApprovalExpiredWithoutASweep(t *testing.T) {
	g := newRig(t)
	h := &counter{}
	if err := g.reg.Register(common.ApprovalKindMemory, h.handle); err != nil {
		t.Fatal(err)
	}
	a := g.request(t, common.ApprovalKindMemory, "m", "", "")
	g.clock.Advance(73 * time.Hour)
	if _, err := g.svc.Decide(context.Background(), a.ID, approve("u")); !errors.Is(err, ports.ErrAlreadyDecided) {
		t.Fatalf("err = %v, want ErrAlreadyDecided", err)
	}
	if got, _ := g.svc.Get(context.Background(), a.ID); got.State != common.ApprovalExpired || h.count() != 0 {
		t.Fatalf("approval = %+v, handler calls %d", got.Approval, h.count())
	}
}

func TestApprovals_AC6_ttlComesFromTheSettingsOfTheProject(t *testing.T) {
	g := newRig(t, withSettings(func(_ context.Context, project string) (approvals.Settings, error) {
		return approvals.Settings{TTL: time.Hour}, nil
	}))
	a := g.request(t, common.ApprovalKindMemory, "m", "", "")
	rec, err := g.svc.Get(context.Background(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := rec.ExpiresAt.Sub(a.CreatedAt.Time); got != time.Hour {
		t.Fatalf("ttl = %s, want 1h", got)
	}
	h := newRig(t)
	b := h.request(t, common.ApprovalKindMemory, "m", "", "")
	rec, _ = h.svc.Get(context.Background(), b.ID)
	if got := rec.ExpiresAt.Sub(b.CreatedAt.Time); got != approvals.DefaultTTL || approvals.DefaultTTL != 72*time.Hour {
		t.Fatalf("default ttl = %s, want 72h", got)
	}
}

func TestApprovals_AC6_aSettingsFailureFailsTheRequest(t *testing.T) {
	g := newRig(t, withSettings(func(context.Context, string) (approvals.Settings, error) {
		return approvals.Settings{}, errors.New("config down")
	}))
	_, err := g.svc.Request(context.Background(), common.ApprovalRequest{ProjectID: projectID, Kind: common.ApprovalKindMemory, Subject: "m"})
	if err == nil || !strings.Contains(err.Error(), "config down") {
		t.Fatalf("err = %v", err)
	}
}

func TestApprovals_AC6_listFiltersByKindStateAndRunNewestFirst(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	a := g.request(t, common.ApprovalKindMemory, "m-1", "", "")
	g.clock.Advance(time.Minute)
	b := g.request(t, common.ApprovalKindRisk, "AC-1", g.run.ID, "")
	g.clock.Advance(time.Minute)
	c := g.request(t, common.ApprovalKindMemory, "m-2", "", "")
	if _, err := g.svc.Decide(ctx, a.ID, approve("u")); err != nil {
		t.Fatal(err)
	}
	ids := func(f approvals.Filter) []string {
		recs, err := g.svc.List(ctx, projectID, f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range recs {
			out = append(out, r.ID)
		}
		return out
	}
	if got := ids(approvals.Filter{}); !slices.Equal(got, []string{c.ID, b.ID, a.ID}) {
		t.Fatalf("all = %v", got)
	}
	if got := ids(approvals.Filter{Kind: common.ApprovalKindMemory}); !slices.Equal(got, []string{c.ID, a.ID}) {
		t.Fatalf("memory = %v", got)
	}
	if got := ids(approvals.Filter{State: common.ApprovalPending}); !slices.Equal(got, []string{c.ID, b.ID}) {
		t.Fatalf("pending = %v", got)
	}
	if got := ids(approvals.Filter{RunID: g.run.ID}); !slices.Equal(got, []string{b.ID}) {
		t.Fatalf("run = %v", got)
	}
	if recs, _ := g.svc.List(ctx, "p-loom", approvals.Filter{}); len(recs) != 0 {
		t.Fatalf("another project sees %d approvals", len(recs))
	}
}

func TestApprovals_AC6_registryRefusesBadRegistrations(t *testing.T) {
	r := approvals.NewRegistry()
	h := (&counter{}).handle
	if err := r.Register(common.ApprovalKind("nope"), h); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("unknown kind: %v", err)
	}
	if err := r.Register(common.ApprovalKindRisk, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("nil handler: %v", err)
	}
	if err := r.Register(common.ApprovalKindRisk, h); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(common.ApprovalKindRisk, h); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("second handler: %v", err)
	}
	if r.Lookup(common.ApprovalKindRisk) == nil || r.Lookup(common.ApprovalKindMemory) != nil {
		t.Fatal("Lookup")
	}
}

func TestApprovals_AC6_packageRegisterUsesTheDefaultRegistryAndPanicsOnADuplicate(t *testing.T) {
	approvals.Register(common.ApprovalKindRouteRequest, (&counter{}).handle)
	if approvals.Default.Lookup(common.ApprovalKindRouteRequest) == nil {
		t.Fatal("Register did not reach Default")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a duplicate registration must panic")
		}
	}()
	approvals.Register(common.ApprovalKindRouteRequest, (&counter{}).handle)
}

func TestApprovals_AC6_summaryAndDeepLinkPerKind(t *testing.T) {
	cases := []struct {
		kind    common.ApprovalKind
		subject string
		run     string
		payload string
		link    string
		text    string
	}{
		{common.ApprovalKindPlan, "r1", "r1", "", "/qa/runs/r1/plan", "test plan of run r1"},
		{common.ApprovalKindSteps, "ss 1", "r1", "", "/qa/steps?stepSet=ss+1", "revision ss 1"},
		{common.ApprovalKindRisk, "AC-2", "r1", `{"ticketRef":"FQA-1"}`, "/qa/runs/r1", "risk on criterion AC-2 of FQA-1 in run r1"},
		{common.ApprovalKindCostlySkill, "twoway-voice-e2e", "r1", "", "/qa/runs/r1/plan", "costly skill twoway-voice-e2e for run r1"},
		{common.ApprovalKindStrategyProposal, "sp-1", "", `{"title":"weight perf"}`, "/qa/strategies/proposals/sp-1", "proposal sp-1: weight perf"},
		{common.ApprovalKindMemory, "m-1", "", `{"section":"qa_answers"}`, "/qa/memory?entry=m-1", "entry m-1 in section qa_answers"},
		{common.ApprovalKindRouteRequest, "rr-1", "", `[1]`, "/qa/voice?routeRequest=rr-1", "route request rr-1"},
		{common.ApprovalKindRisk, "AC-2", "", "", "/qa/approvals", "criterion AC-2"},
	}
	for _, c := range cases {
		rec := approvals.Record{Approval: common.Approval{ID: "a", Kind: c.kind, Subject: c.subject, RunID: c.run}}
		if c.payload != "" {
			rec.Payload = json.RawMessage(c.payload)
		}
		s := approvals.Summarize(rec)
		if s.Link != c.link || !strings.Contains(s.Text, c.text) {
			t.Errorf("%s: summary %+v, want link %q and text containing %q", c.kind, s, c.link, c.text)
		}
	}
	unknown := approvals.Summarize(approvals.Record{Approval: common.Approval{Kind: common.ApprovalKind("x"), Subject: "s"}})
	if unknown.Text != "x s" || unknown.Link != "/qa/approvals" {
		t.Errorf("unknown kind: %+v", unknown)
	}
}

type failingStrategies struct{}

func (failingStrategies) Decide(context.Context, string, string, bool, string, string) error {
	return errors.New("strategies unavailable")
}

func TestApprovals_AC4_costlySkillHonoursAFromStageInThePayloadAndEffectErrorsReopen(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	eff := approvals.Effects{
		Skills: &allower{}, Resumer: approvals.Resumer{Runs: g.runs, Bus: g.bus}, Strategies: failingStrategies{},
	}
	if err := eff.Register(g.reg); err != nil {
		t.Fatal(err)
	}
	a := g.request(t, common.ApprovalKindCostlySkill, "twoway-voice-e2e", g.run.ID, `{"fromStage":"S07"}`)
	if _, err := g.svc.Decide(ctx, a.ID, approve("u-appr")); err != nil {
		t.Fatal(err)
	}
	if ev := g.bus.EventsOfType(bus.TypeRunResumed); len(ev) != 1 || ev[0].Data["fromStage"] != "S07" {
		t.Fatalf("run.resumed = %+v", ev)
	}

	b := g.request(t, common.ApprovalKindStrategyProposal, "sp-1", "", "")
	if _, err := g.svc.Decide(ctx, b.ID, approve("u-admin")); err == nil || !strings.Contains(err.Error(), "strategies unavailable") {
		t.Fatalf("err = %v", err)
	}
	if _, err := g.svc.Await(ctx, b.ID); !errors.Is(err, ports.ErrAwaiting) {
		t.Fatalf("proposal must be pending again: %v", err)
	}

	c := g.request(t, common.ApprovalKindCostlySkill, "k6-load", "", "")
	if _, err := g.svc.Decide(ctx, c.ID, approve("u-appr")); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("a costly skill approval without a run: %v", err)
	}
}
