package models_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestModels_AC1_CompleteValidatesJSONAndLedgersTheCall(t *testing.T) {
	r := newRig(t)
	r.mock.Default(models.MockReply{Text: verdictOK, TokensIn: 1000, TokensOut: 500})

	resp, err := r.router.Complete(r.ctx, judgeRequest(verdictSchema))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if string(resp.JSON) != verdictOK {
		t.Fatalf("resp.JSON = %s, want %s", resp.JSON, verdictOK)
	}
	mustEqual(t, "tokens in", resp.TokensIn, 1000)
	mustEqual(t, "tokens out", resp.TokensOut, 500)
	// 1000 in at 3000/1k + 500 out at 15000/1k = 3000 + 7500.
	mustEqual(t, "cost", resp.CostUsdMicros, int64(10500))
	mustEqual(t, "model", resp.Model, "mock-judge")
	mustEqual(t, "provider", resp.Provider, models.ProviderMock)

	rows := r.ledger.Entries()
	if len(rows) != 1 {
		t.Fatalf("ledger rows = %d, want 1", len(rows))
	}
	row := rows[0]
	mustEqual(t, "kind", row.Kind, "model_call")
	mustEqual(t, "project", row.ProjectID, project)
	mustEqual(t, "run", row.RunID, runID)
	mustEqual(t, "stage", row.Stage, common.StageID("S10"))
	mustEqual(t, "logical model on the row", row.Model, models.QAJudge)
	mustEqual(t, "ticket ref", row.TicketRef, "FQA-7")
	mustEqual(t, "pr ref", row.PRRef, "pr-9")
	mustEqual(t, "row tokens in", row.TokensIn, 1000)
	mustEqual(t, "row tokens out", row.TokensOut, 500)
	mustEqual(t, "row cost", row.CostUsdMicros, int64(10500))

	events := r.bus.EventsOfType(bus.TypeLedgerAppended)
	if len(events) != 1 {
		t.Fatalf("ledger.appended events = %d, want 1", len(events))
	}
	mustEqual(t, "event run", events[0].Data["runId"], any(runID))
	mustEqual(t, "event kind", events[0].Data["kind"], any("model_call"))
	mustEqual(t, "tokens counted in", r.metrics.Value(models.MetricModelTokens, models.QAJudge, "in"), int64(1000))
	mustEqual(t, "tokens counted out", r.metrics.Value(models.MetricModelTokens, models.QAJudge, "out"), int64(500))
	mustEqual(t, "cost counted", r.metrics.Value(models.MetricStageCost, "S10", models.QAJudge), int64(10500))
}

func TestModels_AC1_FencedJSONIsAccepted(t *testing.T) {
	r := newRig(t)
	r.mock.Default(models.MockReply{Text: "```json\n" + verdictOK + "\n```"})
	resp, err := r.router.Complete(r.ctx, judgeRequest(verdictSchema))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "JSON", string(resp.JSON), verdictOK)
}

func TestModels_AC2_InvalidJSONRetriesOnceThenFails(t *testing.T) {
	r := newRig(t)
	r.mock.Default(
		models.MockReply{Text: `{"verdict":42}`, TokensIn: 100, TokensOut: 10},
		models.MockReply{Text: `not json at all`, TokensIn: 120, TokensOut: 12},
	)

	resp, err := r.router.Complete(r.ctx, judgeRequest(verdictSchema))
	if !errors.Is(err, models.ErrInvalidJSON) || !errors.Is(err, ports.ErrInvalidJSON) {
		t.Fatalf("err = %v, want ErrInvalidJSON", err)
	}
	calls := r.mock.Calls()
	if len(calls) != 2 {
		t.Fatalf("provider calls = %d, want exactly 2 (one retry)", len(calls))
	}
	first, second := calls[0], calls[1]
	mustEqual(t, "first call messages", len(first.Messages), 1)
	mustEqual(t, "retry call messages", len(second.Messages), 3)
	last := second.Messages[2]
	mustEqual(t, "retry role", last.Role, "user")
	if !strings.Contains(last.Content, "/verdict") || !strings.Contains(last.Content, "answer.json") {
		t.Fatalf("retry message lacks the validation error: %q", last.Content)
	}
	mustEqual(t, "assistant turn replays the bad answer", second.Messages[1].Content, `{"verdict":42}`)

	rows := r.ledger.Entries()
	if len(rows) != 2 {
		t.Fatalf("ledger rows = %d, want 2 (both attempts)", len(rows))
	}
	mustEqual(t, "second row tokens", rows[1].TokensIn, 120)
	mustEqual(t, "response sums the attempts: tokens in", resp.TokensIn, 220)
	mustEqual(t, "response sums the attempts: tokens out", resp.TokensOut, 22)
}

func TestModels_AC2_SecondAttemptMayRecover(t *testing.T) {
	r := newRig(t)
	r.mock.Default(models.MockReply{Text: `{"verdict":1}`}, models.MockReply{Text: verdictOK})
	resp, err := r.router.Complete(r.ctx, judgeRequest(verdictSchema))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "JSON", string(resp.JSON), verdictOK)
	mustEqual(t, "ledger rows", len(r.ledger.Entries()), 2)
}

func TestModels_AC2_NoSchemaMeansNoRetry(t *testing.T) {
	r := newRig(t)
	r.mock.Default(models.MockReply{Text: "free text"})
	resp, err := r.router.Complete(r.ctx, judgeRequest(""))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "text", resp.Text, "free text")
	if len(resp.JSON) != 0 {
		t.Fatalf("JSON = %s, want empty without a schema", resp.JSON)
	}
	mustEqual(t, "provider calls", len(r.mock.Calls()), 1)
}

func TestModels_AC2_BrokenSchemaIsRefusedBeforeTheProvider(t *testing.T) {
	r := newRig(t)
	for _, bad := range []string{`{not json`, `{"type":"nonsense"}`} {
		_, err := r.router.Complete(r.ctx, judgeRequest(bad))
		if !errors.Is(err, ports.ErrInvalid) {
			t.Fatalf("schema %q: err = %v, want ErrInvalid", bad, err)
		}
	}
	mustEqual(t, "provider calls", len(r.mock.Calls()), 0)
}

func TestModels_AC3_BudgetStopsBeforeTheProviderIsCalled(t *testing.T) {
	route := judgeRoute()
	route.PriceInMicrosPer1k = 0
	route.PriceOutMicrosPer1k = 20_000 // 1000 output tokens = 0.02 USD
	r := newRig(t, withRoutes(route))
	r.mock.Default(models.MockReply{Text: "ok"})
	seed := common.LedgerEntry{ProjectID: project, RunID: runID, Kind: models.KindModelCall, CostUsdMicros: 24_990_000}
	if err := r.ledger.Append(r.ctx, seed); err != nil {
		t.Fatal(err)
	}
	req := judgeRequest("")
	req.MaxTokens = 1000

	_, err := r.router.Complete(r.ctx, req)
	if !errors.Is(err, models.ErrBudgetExceeded) || !errors.Is(err, ports.ErrBudgetExceeded) {
		t.Fatalf("err = %v, want ErrBudgetExceeded", err)
	}
	mustEqual(t, "provider calls", len(r.mock.Calls()), 0)
	mustEqual(t, "ledger rows (the seed only)", len(r.ledger.Entries()), 1)
	mustEqual(t, "forgeqa_budget_stops_total", r.metrics.Value(models.MetricBudgetStops, project), int64(1))
	mustEqual(t, "ledger events", len(r.bus.EventsOfType(bus.TypeLedgerAppended)), 0)
}

func TestModels_AC3_ACallThatFitsExactlyRuns(t *testing.T) {
	route := judgeRoute()
	route.PriceInMicrosPer1k = 0
	route.PriceOutMicrosPer1k = 10_000 // 0.01 USD for 1000 tokens: 24.99 + 0.01 = 25.00, not over
	r := newRig(t, withRoutes(route))
	r.mock.Default(models.MockReply{Text: "ok"})
	_ = r.ledger.Append(r.ctx, common.LedgerEntry{ProjectID: project, RunID: runID, Kind: models.KindModelCall, CostUsdMicros: 24_990_000})
	req := judgeRequest("")
	req.MaxTokens = 1000
	if _, err := r.router.Complete(r.ctx, req); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "budget stops", r.metrics.Value(models.MetricBudgetStops, project), int64(0))
}

func TestModels_AC3_JSONRetryIsCheckedAgainstTheBudgetToo(t *testing.T) {
	route := judgeRoute()
	route.PriceInMicrosPer1k = 0
	route.PriceOutMicrosPer1k = 10_000
	r := newRig(t, withRoutes(route))
	r.mock.Default(models.MockReply{Text: `{"verdict":1}`, TokensOut: 1000})
	_ = r.ledger.Append(r.ctx, common.LedgerEntry{ProjectID: project, RunID: runID, Kind: models.KindModelCall, CostUsdMicros: 24_985_000})
	req := judgeRequest(verdictSchema)
	req.MaxTokens = 1000

	_, err := r.router.Complete(r.ctx, req)
	if !errors.Is(err, models.ErrBudgetExceeded) {
		t.Fatalf("err = %v, want the retry to hit ErrBudgetExceeded", err)
	}
	mustEqual(t, "provider calls (first attempt only)", len(r.mock.Calls()), 1)
}

func TestModels_AC3_ACallOutsideARunIsNotBudgeted(t *testing.T) {
	r := newRig(t)
	_ = r.ledger.Append(r.ctx, common.LedgerEntry{ProjectID: project, RunID: runID, Kind: models.KindModelCall, CostUsdMicros: 30_000_000})
	r.mock.Default(models.MockReply{Text: "ok"})
	req := judgeRequest("")
	req.RunID = ""
	ctx := models.WithWork(context.Background(), models.Work{ProjectID: project})
	if _, err := r.router.Complete(ctx, req); err != nil {
		t.Fatalf("Complete: %v", err)
	}
}

func TestModels_AC4_RateLimitHonoursRetryAfter(t *testing.T) {
	r := newRig(t)
	limited := &models.StatusError{Provider: "mock", Status: 429, RetryAfter: 2 * time.Second}
	r.mock.Default(models.MockReply{Err: limited}, models.MockReply{Text: "fine"})

	resp, err := r.router.Complete(r.ctx, judgeRequest(""))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "text", resp.Text, "fine")
	mustEqual(t, "provider calls", len(r.mock.Calls()), 2)
	sleeps := r.clock.Sleeps()
	if len(sleeps) != 1 || sleeps[0] != 2*time.Second {
		t.Fatalf("waits = %v, want [2s] from Retry-After", sleeps)
	}
	mustEqual(t, "ledger rows (the 429 cost nothing)", len(r.ledger.Entries()), 1)
}

func TestModels_AC4_ThreeRateLimitsFail(t *testing.T) {
	r := newRig(t)
	limited := &models.StatusError{Provider: "mock", Status: 429, RetryAfter: 2 * time.Second}
	r.mock.Default(models.MockReply{Err: limited})

	_, err := r.router.Complete(r.ctx, judgeRequest(""))
	if !errors.Is(err, models.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	mustEqual(t, "provider calls", len(r.mock.Calls()), 3)
	sleeps := r.clock.Sleeps()
	if len(sleeps) != 2 || sleeps[0] != 2*time.Second || sleeps[1] != 2*time.Second {
		t.Fatalf("waits = %v, want [2s 2s]", sleeps)
	}
	mustEqual(t, "ledger rows", len(r.ledger.Entries()), 0)
}

func TestModels_AC4_ServerErrorsRetryThenSurface(t *testing.T) {
	r := newRig(t)
	r.mock.Default(models.MockReply{Err: &models.StatusError{Provider: "mock", Status: 503}})
	_, err := r.router.Complete(r.ctx, judgeRequest(""))
	if !errors.Is(err, models.ErrProvider) || errors.Is(err, models.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrProvider", err)
	}
	mustEqual(t, "provider calls", len(r.mock.Calls()), 3)
}

func TestModels_AC4_ClientErrorsAreNotRetried(t *testing.T) {
	r := newRig(t)
	r.mock.Default(models.MockReply{Err: &models.StatusError{Provider: "mock", Status: 400}})
	_, err := r.router.Complete(r.ctx, judgeRequest(""))
	if !errors.Is(err, models.ErrProvider) {
		t.Fatalf("err = %v, want ErrProvider", err)
	}
	mustEqual(t, "provider calls", len(r.mock.Calls()), 1)
	mustEqual(t, "waits", len(r.clock.Sleeps()), 0)
}

func TestModels_Complete_NeedsAProjectOnTheContext(t *testing.T) {
	r := newRig(t)
	r.mock.Default(models.MockReply{Text: "x"})
	_, err := r.router.Complete(context.Background(), judgeRequest(""))
	if !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	_, err = r.router.Complete(r.ctx, common.ModelRequest{Logical: models.QAJudge})
	if !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("no messages: err = %v, want ErrInvalid", err)
	}
	mustEqual(t, "provider calls", len(r.mock.Calls()), 0)
}

func TestModels_Complete_LedgerFailureSurfaces(t *testing.T) {
	r := newRig(t, func(_ *rig, o *models.Options) { o.Ledger = failingLedger{} })
	r.mock.Default(models.MockReply{Text: "x"})
	if _, err := r.router.Complete(r.ctx, judgeRequest("")); err == nil || !strings.Contains(err.Error(), "ledger") {
		t.Fatalf("err = %v, want a ledger error", err)
	}
}

type failingLedger struct{}

func (failingLedger) Append(context.Context, common.LedgerEntry) error { return errors.New("db down") }

func TestModels_Complete_RequestDefaults(t *testing.T) {
	route := judgeRoute()
	route.MaxTokens = 800
	r := newRig(t, withRoutes(route))
	r.mock.Default(models.MockReply{Text: "x"})

	req := judgeRequest("")
	if _, err := r.router.Complete(r.ctx, req); err != nil {
		t.Fatal(err)
	}
	req.MaxTokens = 5000
	req.Temperature = 0.7
	if _, err := r.router.Complete(r.ctx, req); err != nil {
		t.Fatal(err)
	}
	calls := r.mock.Calls()
	mustEqual(t, "route default max tokens", calls[0].MaxTokens, 800)
	if calls[0].Temperature == nil || *calls[0].Temperature != 0 {
		t.Fatalf("judge temperature = %v, want 0 by default", calls[0].Temperature)
	}
	mustEqual(t, "request cap bounded by the route", calls[1].MaxTokens, 800)
	if calls[1].Temperature == nil || *calls[1].Temperature != 0.7 {
		t.Fatalf("temperature = %v, want the request's 0.7", calls[1].Temperature)
	}
	mustEqual(t, "vendor model", calls[0].Model, "mock-judge")
	mustEqual(t, "logical", calls[0].Logical, models.QAJudge)
}

func TestModels_Embed_LedgersAndReturnsVectors(t *testing.T) {
	embed := models.Route{ProjectID: project, Logical: models.QAEmbed, Provider: models.ProviderMock, Model: "mock-embed", PriceInMicrosPer1k: 100}
	r := newRig(t, withRoutes(embed))
	vecs, err := r.router.Embed(r.ctx, models.QAEmbed, []string{"alpha", "beta"})
	if err != nil {
		t.Fatalf("Embed: %v", err)
	}
	mustEqual(t, "vectors", len(vecs), 2)
	mustEqual(t, "dims", len(vecs[0]), models.MockEmbedDims)
	rows := r.ledger.Entries()
	mustEqual(t, "ledger rows", len(rows), 1)
	mustEqual(t, "kind", rows[0].Kind, "model_call")
	mustEqual(t, "model", rows[0].Model, models.QAEmbed)
	if rows[0].TokensIn == 0 {
		t.Fatalf("embedding row has no tokens: %+v", rows[0])
	}
	if _, err := r.router.Embed(r.ctx, models.QAEmbed, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("no texts: err = %v, want ErrInvalid", err)
	}
}

func TestModels_Complete_ErrorsNameNoPromptText(t *testing.T) {
	r := newRig(t, withRoutes())
	_, err := r.router.Complete(r.ctx, judgeRequest(""))
	if !errors.Is(err, models.ErrNoRoute) {
		t.Fatalf("err = %v, want ErrNoRoute", err)
	}
}
