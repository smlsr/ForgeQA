package approvals_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestPlan_AC1_viewHasCasesWithSkillAndDecisionAndRTMForEveryAC(t *testing.T) {
	g := newRig(t)
	v, err := g.plans.View(context.Background(), projectID, g.run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) != 2 {
		t.Fatalf("cases = %d, want 2", len(v.Cases))
	}
	c1, c2 := v.Cases[0], v.Cases[1]
	if c1.SkillKey != "gotest-unit" || c1.Decision != common.DecisionReuse || c1.AssetID != "ta-1" || c1.StrategyKey != "risk-based" || c1.Priority != common.CasePriorityP0 {
		t.Fatalf("case C-1 = %+v", c1)
	}
	// C-2 carries no skill or decision of its own: the selection and S05 fill them.
	if c2.SkillKey != "twoway-voice-e2e" || c2.Decision != common.DecisionNew || c2.StrategyKey != "risk-based" {
		t.Fatalf("case C-2 = %+v", c2)
	}
	if c2.Steps == nil || c2.Expected == nil || c2.ACIDs == nil {
		t.Fatalf("case arrays must never be null: %+v", c2)
	}
	want := map[string][]string{"AC-1": {"C-1"}, "AC-2": {"C-2"}, "AC-3": {"C-2"}}
	if len(v.RTM) != len(want) {
		t.Fatalf("rtm = %+v", v.RTM)
	}
	for _, e := range v.RTM {
		if !slices.Equal(e.CaseIDs, want[e.ACID]) {
			t.Fatalf("rtm %s = %v, want %v", e.ACID, e.CaseIDs, want[e.ACID])
		}
	}
	if len(v.Applicability) != 2 || len(v.Selections) != 2 || len(v.Gates) != 1 || v.Gates[0].Name != "all P0 cases pass" {
		t.Fatalf("applicability %d selections %d gates %+v", len(v.Applicability), len(v.Selections), v.Gates)
	}
	if v.Estimates.Cases != 2 || v.Estimates.Minutes != 4 {
		t.Fatalf("estimates = %+v", v.Estimates)
	}
	if v.Approval.State != nil || v.Approval.Actor != nil || v.Approval.DecidedAt != nil {
		t.Fatalf("approval before a decision = %+v, want all null", v.Approval)
	}
}

func TestPlan_AC1_beforeStage06TheViewIsEmptyWithANullApproval(t *testing.T) {
	g := newRig(t)
	run, err := g.runs.Start(context.Background(), projectID, common.RunRequest{TicketRef: "FQA-2"})
	if err != nil {
		t.Fatal(err)
	}
	g.stages.AddRun(run)
	v, err := g.plans.View(context.Background(), projectID, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(v)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"cases", "rtm", "applicability", "selections", "gates"} {
		if string(m[k]) != "[]" {
			t.Fatalf("%s = %s, want []", k, m[k])
		}
	}
	var ap map[string]json.RawMessage
	_ = json.Unmarshal(m["approval"], &ap)
	if string(ap["state"]) != "null" {
		t.Fatalf("approval.state = %s, want null", ap["state"])
	}
}

func TestPlan_AC1_viewReportsTheDecisionOnceMade(t *testing.T) {
	g := newRig(t)
	if _, err := g.plans.Decide(context.Background(), projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"}); err != nil {
		t.Fatal(err)
	}
	v, err := g.plans.View(context.Background(), projectID, g.run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Approval.State == nil || *v.Approval.State != approvals.PlanApproved || *v.Approval.Actor != "u-appr" || v.Approval.DecidedAt == nil {
		t.Fatalf("approval = %+v", v.Approval)
	}
}

func TestPlan_AC1_anUnknownRunOrARunOfAnotherProjectIsNotFound(t *testing.T) {
	g := newRig(t)
	if _, err := g.plans.View(context.Background(), projectID, "no-such-run"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown run: %v", err)
	}
	if _, err := g.plans.View(context.Background(), "p-loom", g.run.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("other project: %v", err)
	}
	if _, err := g.plans.Decide(context.Background(), "p-loom", g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u"}); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("decide in other project: %v", err)
	}
}

func TestPlan_AC1_aBrokenStageOutputIsAnError(t *testing.T) {
	g := newRig(t)
	run := common.Run{ID: "run-broken", ProjectID: projectID, Status: common.RunStatusAwaiting}
	g.stages.AddRun(run)
	g.stages.AddResult(common.StageResult{RunID: run.ID, Stage: common.StageS06, Status: common.StageStatusOk, Output: json.RawMessage(`{"plan":`)})
	if _, err := g.plans.View(context.Background(), projectID, run.ID); err == nil {
		t.Fatal("want an error for an output that is not JSON")
	}
}

func TestPlan_AC2_reworkWithoutAReasonIsRefusedAndStoresNothing(t *testing.T) {
	g := newRig(t)
	_, err := g.plans.Decide(context.Background(), projectID, g.run.ID, approvals.PlanDecision{Actor: "u-appr", Reason: "   "})
	if !errors.Is(err, approvals.ErrReasonRequired) {
		t.Fatalf("err = %v, want ErrReasonRequired", err)
	}
	if _, ok, _ := g.pstore.Get(context.Background(), g.run.ID); ok {
		t.Fatal("a refused decision must not be stored")
	}
	if got := g.runStatus(t, "FQA-1"); got != common.RunStatusAwaiting {
		t.Fatalf("run status = %s, want awaiting", got)
	}
}

func (g *rig) awaitAgain(t *testing.T) {
	t.Helper()
	if err := g.runs.SetStatus(g.run.ID, common.RunStatusAwaiting); err != nil {
		t.Fatal(err)
	}
	g.stages.SetRunStatus(g.run.ID, common.RunStatusAwaiting)
}

func TestPlan_AC2_aReworkedPlanAwaitingAgainCanBeReworkedThenApproved(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	if _, err := g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Actor: "u-appr", Reason: "cover AC-3"}); err != nil {
		t.Fatal(err)
	}
	if got := g.runStatus(t, "FQA-1"); got != common.RunStatusRunning {
		t.Fatalf("run status after rework = %s, want running", got)
	}

	g.awaitAgain(t)
	pa, err := g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Actor: "u-appr", Reason: "still missing AC-4"})
	if errors.Is(err, ports.ErrAlreadyDecided) {
		t.Fatalf("a rework must not make the next decision already_decided: %v", err)
	}
	if err != nil || pa.State != approvals.PlanRework {
		t.Fatalf("second rework = %+v, %v", pa, err)
	}

	g.awaitAgain(t)
	pa, err = g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"})
	if errors.Is(err, ports.ErrAlreadyDecided) {
		t.Fatalf("approve after rework is already_decided: %v", err)
	}
	if err != nil || pa.State != approvals.PlanApproved {
		t.Fatalf("approve after rework = %+v, %v", pa, err)
	}
	stored, ok, _ := g.pstore.Get(ctx, g.run.ID)
	if !ok || stored.State != approvals.PlanApproved {
		t.Fatalf("stored plan approval = %+v %v, want approved", stored, ok)
	}
	if got := g.runStatus(t, "FQA-1"); got != common.RunStatusRunning {
		t.Fatalf("run status = %s, want running", got)
	}
	resumed := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(resumed) != 3 || resumed[2].Data["fromStage"] != "S07" {
		t.Fatalf("run.resumed = %+v", resumed)
	}

	g.awaitAgain(t)
	if _, err := g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"}); !errors.Is(err, ports.ErrAlreadyDecided) {
		t.Fatalf("decision after approval: err = %v, want ErrAlreadyDecided", err)
	}
}

func TestPlan_AC2_aSecondDecisionAfterApproveIsAlreadyDecided(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	if _, err := g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"}); err != nil {
		t.Fatal(err)
	}
	for _, d := range []approvals.PlanDecision{
		{Approve: true, Actor: "u-appr"},
		{Approve: false, Actor: "u-appr", Reason: "changed my mind"},
	} {
		if _, err := g.plans.Decide(ctx, projectID, g.run.ID, d); !errors.Is(err, ports.ErrAlreadyDecided) {
			t.Fatalf("second decision %+v: err = %v, want ErrAlreadyDecided", d, err)
		}
	}
	if n := len(g.bus.EventsOfType(bus.TypeRunResumed)); n != 1 {
		t.Fatalf("run.resumed published %d times, want once", n)
	}
}

func TestPlan_AC3_approveStoresTheDecisionResumesTheRunAndPublishes(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	pa, err := g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"})
	if err != nil {
		t.Fatal(err)
	}
	if pa.State != approvals.PlanApproved || pa.Actor != "u-appr" || pa.DecidedAt.IsZero() {
		t.Fatalf("plan approval = %+v", pa)
	}
	if got := g.runStatus(t, "FQA-1"); got != common.RunStatusRunning {
		t.Fatalf("run status = %s, want running", got)
	}
	resumed := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(resumed) != 1 || resumed[0].Data["runId"] != g.run.ID || resumed[0].Data["fromStage"] != "S07" || resumed[0].Data["actor"] != "u-appr" {
		t.Fatalf("run.resumed = %+v", resumed)
	}
	decided := g.bus.EventsOfType(bus.TypeApprovalDecided)
	if len(decided) != 1 || decided[0].Data["kind"] != "plan" || decided[0].Data["state"] != "approved" || decided[0].Data["actor"] != "u-appr" {
		t.Fatalf("approval.decided = %+v", decided)
	}
	want := []string{bus.TypeApprovalRequested, bus.TypeRunResumed, bus.TypeApprovalDecided}
	if got := g.eventTypes(); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
}

func TestPlan_AC3_approveUsesThePendingInboxApprovalOfTheRun(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	a := g.request(t, common.ApprovalKindPlan, g.run.ID, g.run.ID, "")
	if _, err := g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"}); err != nil {
		t.Fatal(err)
	}
	got, err := g.svc.Await(ctx, a.ID)
	if err != nil || got.State != common.ApprovalApproved || got.DecidedBy != "u-appr" {
		t.Fatalf("inbox approval = %+v, %v", got, err)
	}
	if n := len(g.bus.EventsOfType(bus.TypeApprovalRequested)); n != 1 {
		t.Fatalf("approval.requested = %d, want the one the worker made", n)
	}
}

func TestPlan_AC3_approvingFromTheInboxResumesTheRunToo(t *testing.T) {
	g := newRig(t)
	a := g.request(t, common.ApprovalKindPlan, g.run.ID, g.run.ID, "")
	if _, err := g.svc.Decide(context.Background(), a.ID, approve("u-appr")); err != nil {
		t.Fatal(err)
	}
	if got := g.runStatus(t, "FQA-1"); got != common.RunStatusRunning {
		t.Fatalf("run status = %s, want running", got)
	}
	pa, ok, _ := g.pstore.Get(context.Background(), g.run.ID)
	if !ok || pa.State != approvals.PlanApproved {
		t.Fatalf("plan approval = %+v %v", pa, ok)
	}
}

func TestPlan_AC3_rejectingFromTheInboxNeedsAReasonAndLeavesItPending(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	a := g.request(t, common.ApprovalKindPlan, g.run.ID, g.run.ID, "")
	_, err := g.svc.Decide(ctx, a.ID, common.ApprovalDecision{Actor: "u-appr"})
	if !errors.Is(err, approvals.ErrReasonRequired) {
		t.Fatalf("err = %v, want ErrReasonRequired", err)
	}
	if _, err := g.svc.Await(ctx, a.ID); !errors.Is(err, ports.ErrAwaiting) {
		t.Fatalf("approval must stay pending, got %v", err)
	}
	if _, err := g.svc.Decide(ctx, a.ID, reject("u-appr", "cover AC-3")); err != nil {
		t.Fatal(err)
	}
}

func TestPlan_AC3_reworkResumesFromS06WithTheReasonAsTheInstruction(t *testing.T) {
	g := newRig(t)
	pa, err := g.plans.Decide(context.Background(), projectID, g.run.ID, approvals.PlanDecision{Actor: "u-appr", Reason: "cover AC-3 with a voice case"})
	if err != nil {
		t.Fatal(err)
	}
	if pa.State != approvals.PlanRework {
		t.Fatalf("state = %s, want rework", pa.State)
	}
	ev := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(ev) != 1 || ev[0].Data["fromStage"] != "S06" || ev[0].Data["mode"] != "steps_rework" || ev[0].Data["instruction"] != "cover AC-3 with a voice case" {
		t.Fatalf("run.resumed = %+v", ev)
	}
	decided := g.bus.EventsOfType(bus.TypeApprovalDecided)
	if len(decided) != 1 || decided[0].Data["state"] != "rejected" {
		t.Fatalf("approval.decided = %+v", decided)
	}
}

func TestPlan_AC3_reworkModeReplanRestartsFromS03(t *testing.T) {
	g := newRig(t, withSettings(func(context.Context, string) (approvals.Settings, error) {
		return approvals.Settings{ReworkMode: common.RunModeReplan}, nil
	}))
	if _, err := g.plans.Decide(context.Background(), projectID, g.run.ID, approvals.PlanDecision{Actor: "u-appr", Reason: "wrong scope"}); err != nil {
		t.Fatal(err)
	}
	ev := g.bus.EventsOfType(bus.TypeRunResumed)
	if len(ev) != 1 || ev[0].Data["fromStage"] != "S03" || ev[0].Data["mode"] != "replan" {
		t.Fatalf("run.resumed = %+v", ev)
	}
}

func TestPlan_AC3_aRunThatIsNotWaitingForItsPlanIsAConflict(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	d := approvals.PlanDecision{Approve: true, Actor: "u-appr"}

	g.stages.SetRunStatus(g.run.ID, common.RunStatusRunning)
	if _, err := g.plans.Decide(ctx, projectID, g.run.ID, d); !errors.Is(err, ports.ErrInvalidState) {
		t.Fatalf("running run: %v", err)
	}
	g.stages.SetRunStatus(g.run.ID, common.RunStatusAwaiting)

	g.addStage(t, g.run.ID, common.StageS07, common.StageStatusOk, struct{}{})
	if _, err := g.plans.Decide(ctx, projectID, g.run.ID, d); !errors.Is(err, ports.ErrInvalidState) {
		t.Fatalf("run past S06: %v", err)
	}

	g.stages.AddRun(common.Run{ID: "run-early", ProjectID: projectID, Status: common.RunStatusAwaiting})
	if _, err := g.plans.Decide(ctx, projectID, "run-early", d); !errors.Is(err, ports.ErrInvalidState) {
		t.Fatalf("run before S06: %v", err)
	}
	if len(g.bus.Events()) != 0 {
		t.Fatalf("a refused decision must publish nothing: %v", g.eventTypes())
	}
}

func TestPlan_AC3_aRunThatCannotResumeKeepsThePlanUndecided(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	g.runs.FailWith("Resume", errors.New("worker unreachable"))
	if _, err := g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"}); err == nil {
		t.Fatal("want the resume error")
	}
	if _, ok, _ := g.pstore.Get(ctx, g.run.ID); ok {
		t.Fatal("the decision must be undone when the run did not resume")
	}
	if types := g.eventTypes(); slices.Contains(types, bus.TypeApprovalDecided) {
		t.Fatalf("no approval.decided without an effect: %v", types)
	}
	g.runs.ClearFailures()
	if _, err := g.plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"}); err != nil {
		t.Fatalf("the decision can be repeated: %v", err)
	}
}

func TestPlan_AC3_aLostEventKeepsTheDecision(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	svc, err := approvals.New(approvals.Deps{Store: g.store, Bus: failingBus{}, Registry: approvals.NewRegistry(), Clock: g.clock})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := approvals.NewPlans(approvals.PlansDeps{Runs: g.stages, Store: g.pstore, Approvals: svc, Resumer: approvals.Resumer{Runs: g.runs, Bus: failingBus{}}, Clock: g.clock})
	if err != nil {
		t.Fatal(err)
	}
	if err := plans.Register(svc.Registry()); err != nil {
		t.Fatal(err)
	}
	pa, err := plans.Decide(ctx, projectID, g.run.ID, approvals.PlanDecision{Approve: true, Actor: "u-appr"})
	if !errors.Is(err, approvals.ErrPublish) {
		t.Fatalf("err = %v, want ErrPublish", err)
	}
	if pa.State != approvals.PlanApproved || g.runStatus(t, "FQA-1") != common.RunStatusRunning {
		t.Fatalf("decision lost: %+v, run %s", pa, g.runStatus(t, "FQA-1"))
	}
}

func TestPlan_AC3_decideNeedsAnActorAndWiringNeedsItsCollaborators(t *testing.T) {
	g := newRig(t)
	if _, err := g.plans.Decide(context.Background(), projectID, g.run.ID, approvals.PlanDecision{Approve: true}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("no actor: %v", err)
	}
	if _, err := approvals.NewPlans(approvals.PlansDeps{}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("empty deps: %v", err)
	}
	if _, err := approvals.New(approvals.Deps{}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("empty deps: %v", err)
	}
}
