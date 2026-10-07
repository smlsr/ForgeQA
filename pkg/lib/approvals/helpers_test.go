package approvals_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const projectID = "p-hos"

var epoch = time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)

// rig is the inbox and the plan service over in-memory stores and the fakes.
type rig struct {
	svc    *approvals.Service
	plans  *approvals.Plans
	store  *approvals.MemStore
	pstore *approvals.MemPlanStore
	reg    *approvals.Registry
	bus    *bus.FakeBus
	clock  *clock.Fake
	runs   *fakes.Runs
	stages *pipeline.MemStore
	run    common.Run
}

type rigOption func(*rigConfig)

type rigConfig struct{ settings approvals.SettingsFunc }

func withSettings(f approvals.SettingsFunc) rigOption {
	return func(c *rigConfig) { c.settings = f }
}

func newRig(t *testing.T, opts ...rigOption) *rig {
	t.Helper()
	var cfg rigConfig
	for _, o := range opts {
		o(&cfg)
	}
	g := &rig{
		store: approvals.NewMemStore(), pstore: approvals.NewMemPlanStore(), reg: approvals.NewRegistry(),
		bus: bus.NewFakeBus("qa-api"), clock: clock.NewFake(epoch), runs: fakes.NewRuns(), stages: pipeline.NewMemStore(),
	}
	svc, err := approvals.New(approvals.Deps{Store: g.store, Bus: g.bus, Registry: g.reg, Settings: cfg.settings, Clock: g.clock})
	if err != nil {
		t.Fatalf("approvals.New: %v", err)
	}
	g.svc = svc
	plans, err := approvals.NewPlans(approvals.PlansDeps{
		Runs: g.stages, Store: g.pstore, Approvals: svc, Resumer: approvals.Resumer{Runs: g.runs, Bus: g.bus},
		Settings: cfg.settings, Clock: g.clock,
	})
	if err != nil {
		t.Fatalf("approvals.NewPlans: %v", err)
	}
	g.plans = plans
	if err := plans.Register(g.reg); err != nil {
		t.Fatal(err)
	}
	g.run = g.newRun(t, "FQA-1")
	return g
}

// newRun starts a run of the ticket and parks it awaiting its plan approval: S05
// and S06 are stored, S07 is not.
func (g *rig) newRun(t *testing.T, ticket string) common.Run {
	t.Helper()
	run, err := g.runs.Start(context.Background(), projectID, common.RunRequest{TicketRef: ticket})
	if err != nil {
		t.Fatal(err)
	}
	if err := g.runs.SetStatus(run.ID, common.RunStatusAwaiting); err != nil {
		t.Fatal(err)
	}
	run.Status = common.RunStatusAwaiting
	g.stages.AddRun(run)
	g.addStage(t, run.ID, common.StageS05, common.StageStatusOk, inventory())
	g.addStage(t, run.ID, common.StageS06, common.StageStatusOk, planOutput())
	return run
}

func (g *rig) addStage(t *testing.T, runID string, stage common.StageID, status common.StageStatus, out any) {
	t.Helper()
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	g.stages.AddResult(common.StageResult{RunID: runID, Stage: stage, Status: status, Output: raw})
}

func inventory() common.InventoryOutput {
	return common.InventoryOutput{
		Coverage: common.CoverageMap{Entries: []common.CoverageEntry{
			{ACID: "AC-1", Decision: common.DecisionReuse, AssetID: "ta-1", SkillKey: "gotest-unit"},
			{ACID: "AC-2", Decision: common.DecisionNew, SkillKey: "k6-load"},
		}},
		Applicability: []common.ApplicabilityDecision{
			{Kind: common.TestKindApi, Applicable: true, Reason: "has routes", Source: common.DecisionSourceRule},
			{Kind: common.TestKindVoice, Applicable: false, Reason: "not applicable - no voice surfaces", Source: common.DecisionSourceRule},
		},
	}
}

func planOutput() common.PlanOutput {
	return common.PlanOutput{
		Steps: common.TestStepSet{Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi, Steps: []common.Step{}},
		Plan: common.TestPlan{
			Cases: []common.TestCase{
				{ID: "C-1", ACIDs: []string{"AC-1"}, Kind: common.TestKindApi, Target: "GET /v1/orders", Steps: []string{"call"}, Expected: []string{"200"}, SkillKey: "gotest-unit", Priority: common.CasePriorityP0, Decision: common.DecisionReuse, ReuseOf: "ta-1"},
				{ID: "C-2", ACIDs: []string{"AC-2", "AC-3"}, Kind: common.TestKindApi, Target: "POST /v1/orders"},
			},
			RTM:          []common.RTMEntry{{ACID: "AC-1", CaseIDs: []string{"C-1"}}},
			ExitCriteria: []string{"all P0 cases pass"},
			Estimates:    common.PlanEstimates{Cases: 2, Minutes: 4},
		},
		Selections: []common.StrategySelection{
			{CaseID: "C-1", SkillKey: "gotest-unit", StrategyKey: "risk-based", Score: 0.9},
			{CaseID: "C-2", SkillKey: "twoway-voice-e2e", StrategyKey: "risk-based", Score: 0.4},
		},
	}
}

func (g *rig) request(t *testing.T, kind common.ApprovalKind, subject, runID string, payload string) common.Approval {
	t.Helper()
	req := common.ApprovalRequest{ProjectID: projectID, RunID: runID, Kind: kind, Subject: subject, RequestedBy: "worker"}
	if payload != "" {
		req.Payload = json.RawMessage(payload)
	}
	a, err := g.svc.Request(context.Background(), req)
	if err != nil {
		t.Fatalf("Request: %v", err)
	}
	return a
}

func approve(actor string) common.ApprovalDecision {
	return common.ApprovalDecision{Approve: true, Actor: actor, Reason: "looks right"}
}

func reject(actor, reason string) common.ApprovalDecision {
	return common.ApprovalDecision{Approve: false, Actor: actor, Reason: reason}
}

// eventTypes lists the types published so far, in order.
func (g *rig) eventTypes() []string {
	var out []string
	for _, e := range g.bus.Events() {
		out = append(out, e.Type)
	}
	return out
}

func (g *rig) runStatus(t *testing.T, ticket string) common.RunStatus {
	t.Helper()
	runs, err := g.runs.History(context.Background(), projectID, ticket)
	if err != nil || len(runs) == 0 {
		t.Fatalf("History: %v %v", runs, err)
	}
	return runs[len(runs)-1].Status
}

// counter is a Handler that counts its calls and can be scripted to fail.
type counter struct {
	mu    sync.Mutex
	calls []approvals.Decision
	err   error
}

func (c *counter) handle(_ context.Context, d approvals.Decision) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, d)
	return c.err
}

func (c *counter) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.calls)
}

func (c *counter) setErr(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}

// failingBus refuses every publish.
type failingBus struct{}

func (failingBus) Publish(context.Context, bus.Event) error { return errors.New("sidecar down") }
