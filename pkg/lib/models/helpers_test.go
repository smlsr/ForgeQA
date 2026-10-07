package models_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	project   = "p1"
	runID     = "run-1"
	verdictOK = `{"verdict":"PASS"}`
	// verdictSchema asks for an object with a string verdict.
	verdictSchema = `{"type":"object","required":["verdict"],"properties":{"verdict":{"type":"string"}},"additionalProperties":false}`
)

// rig is a router wired to in-memory doubles.
type rig struct {
	router   *models.Router
	mock     *models.MockProvider
	ledger   *models.MemoryLedger
	routes   *models.MemoryRouteStore
	bus      *bus.FakeBus
	metrics  *models.Counters
	clock    *clock.Fake
	logs     *bytes.Buffer
	budget   *models.Budget
	ctx      context.Context
	cfg      models.Config
	provider map[string]models.Provider
}

type rigOption func(*rig, *models.Options)

func withRoutes(rows ...models.Route) rigOption {
	return func(r *rig, _ *models.Options) { r.routes = models.NewMemoryRouteStore(rows...) }
}

func withConfig(cfg models.Config) rigOption { return func(r *rig, _ *models.Options) { r.cfg = cfg } }

func withProvider(name string, p models.Provider) rigOption {
	return func(r *rig, _ *models.Options) { r.provider[name] = p }
}

func withSecrets(s ports.SecretResolver) rigOption {
	return func(_ *rig, o *models.Options) { o.Secrets = s }
}

// judgeRoute is the project route of AC-1: qa-judge on the mock with prices.
func judgeRoute() models.Route {
	return models.Route{
		ProjectID: project, Logical: models.QAJudge, Provider: models.ProviderMock, Model: "mock-judge",
		PriceInMicrosPer1k: 3000, PriceOutMicrosPer1k: 15000,
	}
}

func newRig(t *testing.T, opts ...rigOption) *rig {
	t.Helper()
	r := &rig{
		mock:     models.NewMockProvider(),
		ledger:   &models.MemoryLedger{},
		routes:   models.NewMemoryRouteStore(judgeRoute()),
		bus:      bus.NewFakeBus("qa-worker"),
		metrics:  models.NewCounters(),
		clock:    clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
		logs:     &bytes.Buffer{},
		provider: map[string]models.Provider{},
	}
	r.provider[models.ProviderMock] = r.mock
	o := models.Options{Ledger: r.ledger, Publisher: r.bus, Metrics: r.metrics, Clock: r.clock}
	for _, opt := range opts {
		opt(r, &o)
	}
	r.budget = models.NewBudget(r.ledger, models.FixedLimit(models.DefaultRunBudgetMicros), r.metrics)
	o.Config, o.Routes, o.Providers, o.Budget = r.cfg, r.routes, r.provider, r.budget
	r.router = models.NewRouter(o)

	logger := log.New("qa-worker", "models", log.WithOutput(r.logs), log.WithLevel(zerolog.DebugLevel))
	ctx := log.WithCtx(context.Background(), logger)
	ctx = log.WithReq(ctx, "req-1", "t1", project, runID, "S06")
	r.ctx = models.WithWork(ctx, models.Work{ProjectID: project, TicketRef: "FQA-7", PRRef: "pr-9"})
	return r
}

func judgeRequest(schema string) common.ModelRequest {
	req := common.ModelRequest{
		Logical:  models.QAJudge,
		System:   "You are the judge.",
		Messages: []common.ModelMessage{{Role: "user", Content: "Did the login pass?"}},
		RunID:    runID,
		Stage:    "S10",
	}
	if schema != "" {
		req.JSONSchema = &schema
	}
	return req
}

func mustEqual[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
}
