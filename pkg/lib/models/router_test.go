package models

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func TestModels_AC1_RouteToMockValidatesJSONAndLedgersThePricedCall(t *testing.T) {
	r := newRig(t)
	r.routes.Put(judgeRoute())
	req := judgeRequest()
	r.mock.On(PromptHash(req), MockReply{Text: `{"verdict":"PASS"}`, TokensIn: 1200, TokensOut: 300})

	resp, err := r.router.Complete(r.ctx(), req)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if string(resp.JSON) != `{"verdict":"PASS"}` {
		t.Errorf("resp.JSON = %s", resp.JSON)
	}
	// 1200 in at $1/1k = 1_200_000 micros; 300 out at $2/1k = 600_000.
	if resp.TokensIn != 1200 || resp.TokensOut != 300 || resp.CostUsdMicros != 1_800_000 {
		t.Errorf("tokens/cost = %d/%d/%d", resp.TokensIn, resp.TokensOut, resp.CostUsdMicros)
	}
	if resp.Provider != ProviderMock || resp.Model != "mock-judge" {
		t.Errorf("provider/model = %s/%s", resp.Provider, resp.Model)
	}
	rows := r.ledger.Entries()
	if len(rows) != 1 {
		t.Fatalf("ledger rows = %d, want 1", len(rows))
	}
	got := rows[0]
	if got.Kind != "model_call" || got.ProjectID != testProject || got.RunID != testRun || got.Model != LogicalJudge ||
		got.Stage != common.StageS10 || got.TicketRef != "FQA-1" || got.PRRef != "pr-9" ||
		got.TokensIn != 1200 || got.TokensOut != 300 || got.CostUsdMicros != 1_800_000 {
		t.Errorf("ledger row = %+v", got)
	}
}

func TestModels_AC2_InvalidJSONTwiceRetriesOnceWithTheErrorThenFailsAndLedgersBoth(t *testing.T) {
	r := newRig(t)
	r.routes.Put(judgeRoute())
	req := judgeRequest()
	r.mock.On(PromptHash(req),
		MockReply{Text: `{"verdict":"MAYBE"}`, TokensIn: 100, TokensOut: 10},
		MockReply{Text: `not json at all`, TokensIn: 120, TokensOut: 10})

	resp, err := r.router.Complete(r.ctx(), req)
	if !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("err = %v, want ErrInvalidJSON", err)
	}
	if resp.JSON != nil {
		t.Errorf("resp.JSON = %s, want none", resp.JSON)
	}
	calls := r.mock.Calls()
	if len(calls) != 2 {
		t.Fatalf("provider calls = %d, want exactly 2 (one retry)", len(calls))
	}
	if calls[0].Attempt != 1 || calls[1].Attempt != 2 {
		t.Errorf("attempts = %d,%d", calls[0].Attempt, calls[1].Attempt)
	}
	if len(calls[1].Messages) != len(calls[0].Messages)+2 {
		t.Fatalf("retry has %d messages, first had %d", len(calls[1].Messages), len(calls[0].Messages))
	}
	feedback := calls[1].Messages[len(calls[1].Messages)-1].Content
	if !strings.Contains(feedback, "/verdict") {
		t.Errorf("retry message does not carry the validation error: %q", feedback)
	}
	if rows := r.ledger.Entries(); len(rows) != 2 {
		t.Errorf("ledger rows = %d, want both attempts", len(rows))
	}
	if resp.TokensIn != 220 {
		t.Errorf("response totals = %d tokens in, want both attempts (220)", resp.TokensIn)
	}
}

func TestModels_AC2_ARetryThatAnswersValidJSONSucceeds(t *testing.T) {
	r := newRig(t)
	r.routes.Put(judgeRoute())
	req := judgeRequest()
	r.mock.On(PromptHash(req), MockReply{Text: `{"verdict":1}`}, MockReply{Text: "```json\n{\"verdict\":\"FAIL\"}\n```"})
	resp, err := r.router.Complete(r.ctx(), req)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if string(resp.JSON) != `{"verdict":"FAIL"}` {
		t.Errorf("resp.JSON = %s", resp.JSON)
	}
	if got := len(r.ledger.Entries()); got != 2 {
		t.Errorf("ledger rows = %d, want 2", got)
	}
}

func TestModels_AC3_BudgetStopsTheCallBeforeAnyProviderRequest(t *testing.T) {
	o := observe(t)
	r := newRig(t)
	r.routes.Put(Route{ProjectID: testProject, Logical: LogicalJudge, Provider: ProviderMock, Model: "m",
		PriceOutMicrosPer1k: 2_000_000})
	// 24.99 USD already spent on this run.
	if err := r.ledger.Append(context.Background(), common.LedgerEntry{ProjectID: testProject, RunID: testRun, Kind: "model_call", CostUsdMicros: 24_990_000}); err != nil {
		t.Fatal(err)
	}
	// 10 completion tokens at $2 per 1k = $0.02.
	req := common.ModelRequest{Logical: LogicalJudge, RunID: testRun, MaxTokens: 10, Messages: []common.ModelMessage{{Role: "user", Content: "hi"}}}

	_, err := r.router.Complete(r.ctx(), req)
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("err = %v, want ErrBudgetExceeded", err)
	}
	if n := len(r.mock.Calls()); n != 0 {
		t.Errorf("provider received %d requests, want none", n)
	}
	if n := len(r.ledger.Entries()); n != 1 {
		t.Errorf("ledger rows = %d, want only the seeded one", n)
	}
	if got := o.counter(t, "forgeqa_budget_stops_total", map[string]string{"project_id": testProject}); got != 1 {
		t.Errorf("forgeqa_budget_stops_total = %d, want 1", got)
	}
	if err := r.budget.Check(r.ctx(), testRun); err != nil {
		t.Errorf("plain Check with 24.99 of 25 spent = %v, want nil", err)
	}
}

func TestModels_AC3_AFullRunIsStoppedByPlainCheckAndByTheProjectLimit(t *testing.T) {
	r := newRig(t)
	_ = r.ledger.Append(context.Background(), common.LedgerEntry{ProjectID: testProject, RunID: testRun, Kind: "model_call", CostUsdMicros: DefaultRunBudgetMicros})
	if err := r.budget.Check(r.ctx(), testRun); !errors.Is(err, ErrBudgetExceeded) {
		t.Errorf("Check at the default budget = %v", err)
	}
	if err := r.budget.Check(r.ctx(), ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("Check with no run id = %v, want ErrInvalid", err)
	}
	r.budget.Limit = func(context.Context, string) (int64, bool, error) { return 30_000_000, true, nil }
	if err := r.budget.Check(r.ctx(), testRun); err != nil {
		t.Errorf("Check under a $30 project limit = %v", err)
	}
}

type flaky429 struct {
	Provider
	failures int
	calls    int
}

func (f *flaky429) Complete(ctx context.Context, rt Route, call Call) (Result, error) {
	f.calls++
	if f.calls <= f.failures {
		return Result{}, &rateLimitError{provider: "mock", after: 2 * time.Second}
	}
	return f.Provider.Complete(ctx, rt, call)
}

func TestModels_AC4_RateLimitWaitsForRetryAfterThenRetries(t *testing.T) {
	r := newRig(t, func(o *Options, rr *rig) {
		o.Providers = map[string]Provider{ProviderMock: &flaky429{Provider: rr.mock, failures: 1}}
		rr.routes.Put(judgeRoute())
	})
	resp, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalJudge, RunID: testRun, Messages: []common.ModelMessage{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if resp.Text != "ok" {
		t.Errorf("text = %q", resp.Text)
	}
	sleeps := r.clock.Sleeps()
	if len(sleeps) != 1 || sleeps[0] != 2*time.Second {
		t.Errorf("sleeps = %v, want [2s]", sleeps)
	}
	if n := len(r.ledger.Entries()); n != 1 {
		t.Errorf("ledger rows = %d: a 429 spends nothing", n)
	}
}

func TestModels_AC4_ThreeConsecutiveRateLimitsFailWithErrRateLimited(t *testing.T) {
	var fl *flaky429
	r := newRig(t, func(o *Options, rr *rig) {
		fl = &flaky429{Provider: rr.mock, failures: 99}
		o.Providers = map[string]Provider{ProviderMock: fl}
		rr.routes.Put(judgeRoute())
	})
	_, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalJudge, RunID: testRun, Messages: []common.ModelMessage{{Role: "user", Content: "hi"}}})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	if fl.calls != 3 {
		t.Errorf("provider calls = %d, want 3", fl.calls)
	}
	sleeps := r.clock.Sleeps()
	if len(sleeps) != 2 || sleeps[0] != 2*time.Second || sleeps[1] != 2*time.Second {
		t.Errorf("sleeps = %v, want [2s 2s]", sleeps)
	}
	if n := len(r.ledger.Entries()); n != 0 {
		t.Errorf("ledger rows = %d, want none", n)
	}
}

func TestModels_AC5_PromptTextNeverReachesLogsSpansOrBusEvents(t *testing.T) {
	const sentinel = "PROMPT-SECRET-XYZ"
	o := observe(t)
	r := newRig(t)
	r.routes.Put(judgeRoute())
	req := judgeRequest()
	req.System = "system " + sentinel
	req.Messages = []common.ModelMessage{{Role: "user", Content: "user " + sentinel}}
	r.mock.On(PromptHash(req), MockReply{Text: `{"verdict":"PASS"}`})
	if _, err := r.router.Complete(r.ctx(), req); err != nil {
		t.Fatal(err)
	}

	// A failing call goes through RecordFailure, which logs the error.
	bad := judgeRequest()
	bad.Messages = []common.ModelMessage{{Role: "user", Content: "again " + sentinel}}
	r.mock.On(PromptHash(bad), MockReply{Text: sentinel + " is not json"})
	if _, err := r.router.Complete(r.ctx(), bad); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("err = %v", err)
	} else if strings.Contains(err.Error(), sentinel) {
		t.Errorf("error text carries the sentinel: %v", err)
	}

	if r.logs.Len() == 0 {
		t.Fatal("router logged nothing; the check below would pass vacuously")
	}
	if strings.Contains(r.logs.String(), sentinel) {
		t.Errorf("sentinel in logs: %s", r.logs.String())
	}
	spans := o.spans.GetSpans()
	if len(spans) == 0 {
		t.Fatal("no spans recorded")
	}
	for _, sp := range spans {
		blob, _ := json.Marshal(sp)
		if strings.Contains(string(blob), sentinel) {
			t.Errorf("sentinel in span %s: %s", sp.Name, blob)
		}
	}
	events := r.bus.EventsOfType(bus.TypeLedgerAppended)
	if len(events) != 3 {
		t.Fatalf("ledger events = %d, want 3", len(events))
	}
	blob, _ := json.Marshal(events)
	if strings.Contains(string(blob), sentinel) {
		t.Errorf("sentinel in bus events: %s", blob)
	}
}

func TestModels_AC6_ResolutionOrderIsProjectThenPlatformThenEnv(t *testing.T) {
	r := newRig(t, func(o *Options, _ *rig) {
		o.Config = Config{Provider: ProviderMock}
		o.Providers = nil
	})
	ctx := context.Background()
	res := r.router.Resolver()

	rt, err := res.Resolve(ctx, testProject, LogicalJudge)
	if err != nil || rt.Source != SourceEnv || rt.Provider != ProviderMock || rt.Model != LogicalJudge {
		t.Fatalf("env default = %+v, %v", rt, err)
	}
	r.routes.Put(Route{Logical: LogicalJudge, Provider: ProviderOpenAI, Model: "platform-model"})
	if rt, _ = res.Resolve(ctx, testProject, LogicalJudge); rt.Source != SourcePlatform || rt.Model != "platform-model" {
		t.Errorf("platform default = %+v", rt)
	}
	r.routes.Put(Route{ProjectID: testProject, Logical: LogicalJudge, Provider: ProviderAnthropic, Model: "project-model"})
	if rt, _ = res.Resolve(ctx, testProject, LogicalJudge); rt.Source != SourceProject || rt.Model != "project-model" {
		t.Errorf("project route = %+v", rt)
	}
	if rt, _ = res.Resolve(ctx, "p-other", LogicalJudge); rt.Source != SourcePlatform {
		t.Errorf("another project must not see the project row: %+v", rt)
	}
	if _, err := (Resolver{Store: NewMemoryRoutes()}).Resolve(ctx, testProject, LogicalJudge); !errors.Is(err, ErrNoRoute) {
		t.Errorf("no route anywhere = %v, want ErrNoRoute", err)
	}
	if _, err := res.Resolve(ctx, testProject, "gpt-4"); !errors.Is(err, ErrInvalid) {
		t.Errorf("vendor model name = %v, want ErrInvalid", err)
	}
}

func TestModels_AC6_PricingRoundsUpAndNeverUndercharges(t *testing.T) {
	rt := Route{PriceInMicrosPer1k: 3_000, PriceOutMicrosPer1k: 15_000}
	cases := []struct {
		in, out int
		want    int64
	}{{0, 0, 0}, {1, 0, 3}, {1000, 1000, 18_000}, {1001, 1, 3_003 + 15}, {333, 0, 999}, {334, 0, 1_002}}
	for _, c := range cases {
		if got := priceMicros(rt, c.in, c.out); got != c.want {
			t.Errorf("priceMicros(%d,%d) = %d, want %d", c.in, c.out, got, c.want)
		}
	}
	if got := priceMicros(Route{}, 5000, 5000); got != 0 {
		t.Errorf("unpriced route costs %d", got)
	}
}

func TestModels_AC6_DefaultsForTemperatureAndMaxTokens(t *testing.T) {
	r := newRig(t)
	r.routes.Put(Route{ProjectID: testProject, Logical: LogicalJudge, Provider: ProviderMock, Model: "m"})
	r.routes.Put(Route{ProjectID: testProject, Logical: LogicalAuthor, Provider: ProviderMock, Model: "m"})
	tmp := 0.7
	r.routes.Put(Route{ProjectID: testProject, Logical: LogicalAnalyst, Provider: ProviderMock, Model: "m", Temperature: &tmp, MaxTokens: 777})
	msgs := []common.ModelMessage{{Role: "user", Content: "x"}}
	for _, l := range []string{LogicalJudge, LogicalAuthor, LogicalAnalyst} {
		if _, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: l, Messages: msgs}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalAnalyst, Messages: msgs, Temperature: 0.1, MaxTokens: 5}); err != nil {
		t.Fatal(err)
	}
	calls := r.mock.Calls()
	want := []struct {
		temp float64
		max  int
	}{{0, 4096}, {0.2, 4096}, {0.7, 777}, {0.1, 5}}
	for i, w := range want {
		if calls[i].Temperature != w.temp || calls[i].MaxTokens != w.max {
			t.Errorf("call %d temperature/maxTokens = %v/%d, want %v/%d", i, calls[i].Temperature, calls[i].MaxTokens, w.temp, w.max)
		}
	}
}

func TestModels_AC6_JSONModeAppendsTheSchemaForProvidersWithoutANativeMode(t *testing.T) {
	r := newRig(t)
	r.routes.Put(judgeRoute())
	req := judgeRequest()
	req.System = ""
	r.mock.On(PromptHash(req), MockReply{Text: `{"verdict":"PASS"}`})
	if _, err := r.router.Complete(r.ctx(), req); err != nil {
		t.Fatal(err)
	}
	c := r.mock.Calls()[0]
	if !c.JSONMode || c.Schema != "" || !strings.Contains(c.System, `"verdict"`) {
		t.Errorf("call = JSONMode %v schema %q system %q", c.JSONMode, c.Schema, c.System)
	}
}

func TestModels_AC6_NamedSchemasValidateAgainstSchemasDirectory(t *testing.T) {
	r := newRig(t)
	r.routes.Put(Route{ProjectID: testProject, Logical: LogicalPlanner, Provider: ProviderMock, Model: "m"})
	name := "thresholds"
	req := common.ModelRequest{Logical: LogicalPlanner, RunID: testRun, JSONSchema: &name, Messages: []common.ModelMessage{{Role: "user", Content: "x"}}}
	r.mock.On(PromptHash(req), MockReply{Text: `{"not":"a thresholds file"}`}, MockReply{Text: `[]`})
	if _, err := r.router.Complete(r.ctx(), req); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("err = %v, want ErrInvalidJSON", err)
	}
	unknown := "no-such-schema"
	req.JSONSchema = &unknown
	if _, err := r.router.Complete(r.ctx(), req); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown schema = %v, want ErrInvalid", err)
	}
	broken := `{"type": 12}`
	req.JSONSchema = &broken
	if _, err := r.router.Complete(r.ctx(), req); !errors.Is(err, ErrInvalid) {
		t.Fatalf("broken schema = %v, want ErrInvalid", err)
	}
}

func TestModels_AC6_RequestsWithoutProjectRouteOrMessagesAreRefused(t *testing.T) {
	r := newRig(t)
	msgs := []common.ModelMessage{{Role: "user", Content: "x"}}
	if _, err := r.router.Complete(context.Background(), common.ModelRequest{Logical: LogicalJudge, Messages: msgs}); !errors.Is(err, ErrInvalid) {
		t.Errorf("no project = %v", err)
	}
	if _, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalJudge}); !errors.Is(err, ErrInvalid) {
		t.Errorf("no messages = %v", err)
	}
	if _, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalJudge, Messages: msgs}); !errors.Is(err, ErrNoRoute) {
		t.Errorf("no route = %v", err)
	}
	r.routes.Put(Route{ProjectID: testProject, Logical: LogicalJudge, Provider: ProviderOpenAI, Model: "m"})
	r.router.providers = map[string]Provider{}
	if _, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalJudge, Messages: msgs}); !errors.Is(err, ErrNoRoute) {
		t.Errorf("unconfigured provider = %v", err)
	}
	if _, err := New(Options{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("New without a ledger = %v", err)
	}
}

func TestModels_AC6_ProjectComesFromLogFieldsWhenNoScopeIsSet(t *testing.T) {
	r := newRig(t)
	r.routes.Put(judgeRoute())
	ctx := logWithProject(context.Background(), testProject, testRun)
	if _, err := r.router.Complete(ctx, common.ModelRequest{Logical: LogicalJudge, Messages: []common.ModelMessage{{Role: "user", Content: "x"}}}); err != nil {
		t.Fatal(err)
	}
	if rows := r.ledger.Entries(); len(rows) != 1 || rows[0].ProjectID != testProject || rows[0].RunID != testRun {
		t.Errorf("ledger = %+v", rows)
	}
}

func TestModels_AC6_EmbedReturnsVectorsAndLedgersTheCall(t *testing.T) {
	r := newRig(t)
	r.routes.Put(Route{ProjectID: testProject, Logical: LogicalEmbed, Provider: ProviderMock, Model: "embed", PriceInMicrosPer1k: 100_000})
	vecs, err := r.router.Embed(r.ctx(), LogicalEmbed, []string{"alpha", "beta"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 2 || len(vecs[0]) != MockDims || len(vecs[1]) != MockDims {
		t.Fatalf("vectors = %v", vecs)
	}
	again, _ := r.router.Embed(r.ctx(), LogicalEmbed, []string{"alpha"})
	for i := range vecs[0] {
		if vecs[0][i] != again[0][i] {
			t.Fatal("embeddings are not deterministic")
		}
	}
	rows := r.ledger.Entries()
	if len(rows) != 2 || rows[0].Kind != KindModelCall || rows[0].Model != LogicalEmbed || rows[0].TokensIn == 0 || rows[0].CostUsdMicros == 0 {
		t.Errorf("ledger = %+v", rows)
	}
	if _, err := r.router.Embed(r.ctx(), LogicalEmbed, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("no texts = %v", err)
	}
}

func TestModels_AC6_LedgerEventCarriesCostButNoTokenCountsOrText(t *testing.T) {
	r := newRig(t)
	r.routes.Put(judgeRoute())
	req := judgeRequest()
	r.mock.On(PromptHash(req), MockReply{Text: `{"verdict":"PASS"}`, TokensIn: 10, TokensOut: 5})
	if _, err := r.router.Complete(r.ctx(), req); err != nil {
		t.Fatal(err)
	}
	evts := r.bus.EventsOfType(bus.TypeLedgerAppended)
	if len(evts) != 1 {
		t.Fatalf("events = %d", len(evts))
	}
	d := evts[0].Data
	if d["projectId"] != testProject || d["runId"] != testRun || d["kind"] != "model_call" || d["model"] != LogicalJudge {
		t.Errorf("event data = %v", d)
	}
	if n, _ := d["costUsdMicros"].(json.Number); n.String() != "20000" {
		t.Errorf("costUsdMicros = %v", d["costUsdMicros"])
	}
}

type failingSink struct{}

func (failingSink) Append(context.Context, common.LedgerEntry) error { return errors.New("db down") }

func TestModels_AC6_ALedgerFailureFailsTheCall(t *testing.T) {
	r := newRig(t, func(o *Options, _ *rig) { o.Ledger = failingSink{} })
	r.routes.Put(judgeRoute())
	_, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalJudge, Messages: []common.ModelMessage{{Role: "user", Content: "x"}}})
	if err == nil || !strings.Contains(err.Error(), "ledger append") {
		t.Errorf("err = %v", err)
	}
}

func TestModels_AC6_ProbeReportsLatencyPerLogicalWithoutLedgerOrBudget(t *testing.T) {
	r := newRig(t, func(o *Options, _ *rig) { o.Config = Config{Provider: ProviderMock} })
	r.routes.Put(judgeRoute())
	out := r.router.ProbeAll(r.ctx(), testProject)
	if len(out) != len(Logicals) {
		t.Fatalf("probe results = %d, want %d", len(out), len(Logicals))
	}
	for _, p := range out {
		if !p.OK || p.Provider != ProviderMock {
			t.Errorf("probe %+v", p)
		}
	}
	if n := len(r.ledger.Entries()); n != 0 {
		t.Errorf("probe wrote %d ledger rows", n)
	}
	if n := len(r.bus.Events()); n != 0 {
		t.Errorf("probe published %d events", n)
	}
	if calls := r.mock.Calls(); calls[0].MaxTokens != 1 {
		t.Errorf("probe max tokens = %d, want 1", calls[0].MaxTokens)
	}
}

func TestModels_AC6_ReadyCheckFailsWhenThePlannerProbeFails(t *testing.T) {
	r := newRig(t, func(o *Options, _ *rig) { o.Config = Config{Provider: ProviderMock} })
	if err := r.router.ReadyCheck()(context.Background()); err != nil {
		t.Errorf("healthy ready check = %v", err)
	}
	r.mock.On(PromptHash(common.ModelRequest{Logical: LogicalPlanner, Messages: []common.ModelMessage{{Role: "user", Content: "ping"}}}),
		MockReply{Err: &statusError{provider: "mock", status: 503}})
	if err := r.router.ReadyCheck()(context.Background()); err == nil || !strings.Contains(err.Error(), "provider_unavailable") {
		t.Errorf("failing ready check = %v", err)
	}
	empty := newRig(t)
	if err := empty.router.ReadyCheck()(context.Background()); err == nil {
		t.Error("ready check with no route must fail")
	}
}

func TestModels_AC6_DebugDumpWritesOnlyInDev(t *testing.T) {
	for env, wantFiles := range map[string]int{"dev": 1, "prod": 0} {
		dir := t.TempDir()
		r := newRig(t, func(o *Options, _ *rig) { o.Config = Config{DebugDumpDir: dir, Env: env} })
		r.routes.Put(judgeRoute())
		if _, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalJudge, Messages: []common.ModelMessage{{Role: "user", Content: "DUMP-ME"}}}); err != nil {
			t.Fatal(err)
		}
		entries, _ := readDir(dir)
		if len(entries) != wantFiles {
			t.Errorf("QA_ENV=%s: %d dump files, want %d", env, len(entries), wantFiles)
		}
	}
}
