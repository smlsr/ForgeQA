package approvals_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	approvalsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

var epoch = time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)

// rig is the approvals routes mounted behind the real auth chain and the live
// route table, over the engine of pkg/lib/approvals on in-memory stores.
type rig struct {
	h      http.Handler
	svc    *approvals.Service
	plans  *approvals.Plans
	reg    *approvals.Registry
	bus    *bus.FakeBus
	clock  *clock.Fake
	runs   *fakes.Runs
	stages *pipeline.MemStore
	run    common.Run
}

type rigOption func(*rigConfig)

type rigConfig struct{ bus bus.Publisher }

func withBus(b bus.Publisher) rigOption { return func(c *rigConfig) { c.bus = b } }

func newRig(t *testing.T, opts ...rigOption) *rig {
	t.Helper()
	var cfg rigConfig
	for _, o := range opts {
		o(&cfg)
	}
	g := &rig{
		reg: approvals.NewRegistry(), bus: bus.NewFakeBus("qa-api"), clock: clock.NewFake(epoch),
		runs: fakes.NewRuns(), stages: pipeline.NewMemStore(),
	}
	var pub bus.Publisher = g.bus
	if cfg.bus != nil {
		pub = cfg.bus
	}
	svc, err := approvals.New(approvals.Deps{Store: approvals.NewMemStore(), Bus: pub, Registry: g.reg, Clock: g.clock})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := approvals.NewPlans(approvals.PlansDeps{
		Runs: g.stages, Store: approvals.NewMemPlanStore(), Approvals: svc, Resumer: approvals.Resumer{Runs: g.runs, Bus: pub}, Clock: g.clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := plans.Register(g.reg); err != nil {
		t.Fatal(err)
	}
	g.svc, g.plans = svc, plans
	g.run = g.newRun(t, "FQA-1", true)

	authAudit := &auth.MemoryAuditor{}
	r := chi.NewRouter()
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(authtest.Unpacker(t)))
		v.Use(auth.Project(authtest.Directory(t), auth.Routes, authAudit))
		v.Use(auth.Require(auth.Routes, authAudit))
		approvalsapi.Mount(v, approvalsapi.Config{Inbox: svc, Plans: plans})
	})
	g.h = r
	return g
}

// newRun starts a run of p-hos parked awaiting its plan. With planned, S05 and
// S06 hold output.
func (g *rig) newRun(t *testing.T, ticket string, planned bool) common.Run {
	t.Helper()
	run, err := g.runs.Start(context.Background(), authtest.ProjectHOS, common.RunRequest{TicketRef: ticket})
	if err != nil {
		t.Fatal(err)
	}
	if err := g.runs.SetStatus(run.ID, common.RunStatusAwaiting); err != nil {
		t.Fatal(err)
	}
	run.Status = common.RunStatusAwaiting
	g.stages.AddRun(run)
	if planned {
		g.addStage(t, run.ID, common.StageS05, inventory())
		g.addStage(t, run.ID, common.StageS06, planOutput())
	}
	return run
}

func (g *rig) addStage(t *testing.T, runID string, stage common.StageID, out any) {
	t.Helper()
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	g.stages.AddResult(common.StageResult{RunID: runID, Stage: stage, Status: common.StageStatusOk, Output: raw})
}

func inventory() map[string]any {
	return map[string]any{
		"coverage": common.CoverageMap{Entries: []common.CoverageEntry{{ACID: "AC-2", Decision: common.DecisionNew, SkillKey: "k6-load"}}},
		"applicability": []common.ApplicabilityDecision{
			{Kind: common.TestKindApi, Applicable: true, Reason: "has routes", Source: common.DecisionSourceRule},
		},
	}
}

func planOutput() common.PlanOutput {
	return common.PlanOutput{
		Steps: common.TestStepSet{Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi, Steps: []common.Step{}},
		Plan: common.TestPlan{
			Cases: []common.TestCase{
				{ID: "C-1", ACIDs: []string{"AC-1"}, Kind: common.TestKindApi, Target: "GET /v1/orders", Steps: []string{"call"}, Expected: []string{"200"}, SkillKey: "gotest-unit", Priority: common.CasePriorityP0, Decision: common.DecisionReuse, ReuseOf: "ta-1"},
				{ID: "C-2", ACIDs: []string{"AC-2"}, Kind: common.TestKindApi, Target: "POST /v1/orders"},
			},
			ExitCriteria: []string{"all P0 cases pass"},
			Estimates:    common.PlanEstimates{Cases: 2},
		},
		Selections: []common.StrategySelection{{CaseID: "C-2", SkillKey: "twoway-voice-e2e", StrategyKey: "risk-based", Score: 0.4}},
	}
}

// request opens an approval of p-hos.
func (g *rig) request(t *testing.T, kind common.ApprovalKind, subject, runID, payload string) common.Approval {
	t.Helper()
	req := common.ApprovalRequest{ProjectID: authtest.ProjectHOS, RunID: runID, Kind: kind, Subject: subject, RequestedBy: "worker"}
	if payload != "" {
		req.Payload = json.RawMessage(payload)
	}
	a, err := g.svc.Request(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (g *rig) runStatus(t *testing.T, ticket string) common.RunStatus {
	t.Helper()
	runs, err := g.runs.History(context.Background(), authtest.ProjectHOS, ticket)
	if err != nil || len(runs) == 0 {
		t.Fatalf("History: %v %v", runs, err)
	}
	return runs[len(runs)-1].Status
}

type reqOpt func(*http.Request)

func as(token string) reqOpt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func project(id string) reqOpt {
	return func(r *http.Request) { r.Header.Set(auth.HeaderProject, id) }
}

func (g *rig) do(method, target, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	return rec
}

func (g *rig) get(token, target string) *httptest.ResponseRecorder {
	return g.do(http.MethodGet, target, "", as(token), project(authtest.ProjectHOS))
}

func (g *rig) post(token, target, body string) *httptest.ResponseRecorder {
	return g.do(http.MethodPost, target, body, as(token), project(authtest.ProjectHOS))
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	body := decode[map[string]string](t, rec, status)
	if body["code"] != code || body["message"] == "" || len(body) != 2 {
		t.Fatalf("error body = %v, want code %q and a message", body, code)
	}
}

type page struct {
	Items      []approvalsapi.Item `json:"items"`
	NextCursor *string             `json:"nextCursor"`
}

func itemIDs(items []approvalsapi.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

// failingBus refuses every publish.
type failingBus struct{}

func (failingBus) Publish(context.Context, bus.Event) error { return context.DeadlineExceeded }
