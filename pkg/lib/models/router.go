package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/attribute"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

const (
	defaultMaxTokens   = 4096
	defaultAttempts    = 3
	retryBaseDelay     = 250 * time.Millisecond
	jsonRetryAttempts  = 2
	spanModule         = "worker"
	defaultLoggerName  = "qa-worker"
	devEnv             = "dev"
	noStageLabel       = "none"
	defaultTemperature = 0.2
)

// BudgetChecker is the budget gate the router calls before every provider call.
// *Budget implements it.
type BudgetChecker interface {
	CheckEstimate(ctx context.Context, runID string, estimateMicros int64) error
}

// Options builds a Router.
type Options struct {
	Config Config
	// Routes serves project and platform rows. Nil means env defaults only.
	Routes RouteStore
	// Providers adds to or replaces the adapters of DefaultProviders.
	Providers map[string]Provider
	// Secrets resolves QA_MODEL_API_KEY_REF for the default adapters.
	Secrets ports.SecretResolver
	// Ledger records every provider call. Required.
	Ledger LedgerSink
	// Budget gates every provider call. Nil disables the gate.
	Budget BudgetChecker
	// Clock paces retries. Nil means clock.Real.
	Clock clock.Clock
	// Logger is the process logger. The zero value logs nothing.
	Logger zerolog.Logger
	// MaxAttempts bounds provider tries per call (429 and 5xx). Zero means 3.
	MaxAttempts int
}

// Router implements ports.Models.
type Router struct {
	cfg         Config
	resolver    Resolver
	providers   map[string]Provider
	ledger      LedgerSink
	budget      BudgetChecker
	clock       clock.Clock
	logger      zerolog.Logger
	maxAttempts int
	schemas     schemaCache
}

var _ ports.Models = (*Router)(nil)

// New returns a Router. It fails when no ledger is given.
func New(opts Options) (*Router, error) {
	if opts.Ledger == nil {
		return nil, fmt.Errorf("%w: models.New needs a ledger sink", ErrInvalid)
	}
	clk := opts.Clock
	if clk == nil {
		clk = clock.Real{}
	}
	providers := DefaultProviders(opts.Config, opts.Secrets, nil, clk)
	for name, p := range opts.Providers {
		providers[name] = p
	}
	attempts := opts.MaxAttempts
	if attempts <= 0 {
		attempts = defaultAttempts
	}
	return &Router{
		cfg:         opts.Config,
		resolver:    Resolver{Store: opts.Routes, Defaults: Defaults{Provider: opts.Config.Provider}},
		providers:   providers,
		ledger:      opts.Ledger,
		budget:      opts.Budget,
		clock:       clk,
		logger:      opts.Logger,
		maxAttempts: attempts,
	}, nil
}

// Resolver returns the route resolver, for the routes API.
func (r *Router) Resolver() Resolver { return r.resolver }

func (r *Router) log(ctx context.Context) zerolog.Logger {
	f := qalog.ReqFields(ctx)
	sc := ScopeFrom(ctx)
	return r.logger.With().Str("service", defaultLoggerName).Str("module", "models").
		Str("req_id", f.ReqID).Str("tenant_id", f.TenantID).Str("project_id", sc.ProjectID).Str("run_id", sc.RunID).Logger()
}

func (r *Router) provider(rt Route) (Provider, error) {
	p, ok := r.providers[rt.Provider]
	if !ok {
		return nil, fmt.Errorf("%w: provider %q is not configured", ErrNoRoute, rt.Provider)
	}
	return p, nil
}

// Complete implements ports.Models. Every provider call is budget-checked
// before it is made and ledgered after it answers. When req.JSONSchema is set
// the reply is validated; one failure retries once with the validation error
// appended, a second returns ErrInvalidJSON. The response totals the tokens
// and cost of every attempt, which is what the run was charged.
func (r *Router) Complete(ctx context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	if req.Logical == "" || len(req.Messages) == 0 {
		return common.ModelResponse{}, fmt.Errorf("%w: logical model and messages are required", ErrInvalid)
	}
	sc := ScopeFrom(ctx)
	if sc.ProjectID == "" {
		return common.ModelResponse{}, fmt.Errorf("%w: no project in context (models.WithScope)", ErrInvalid)
	}
	if req.RunID != "" {
		sc.RunID = req.RunID
	}
	ctx = WithScope(ctx, sc)

	ctx, span := otel.StartSpan(otel.WithBudget(ctx), spanModule, "models.complete",
		attribute.String("project_id", sc.ProjectID), attribute.String("stage", string(req.Stage)))
	defer span.End()

	resp, err := r.complete(ctx, sc, req)
	if err != nil {
		otel.RecordFailure(span, err, errorCode(err))
	}
	return resp, err
}

func (r *Router) complete(ctx context.Context, sc Scope, req common.ModelRequest) (common.ModelResponse, error) {
	rt, err := r.resolver.Resolve(ctx, sc.ProjectID, req.Logical)
	if err != nil {
		return common.ModelResponse{}, err
	}
	prov, err := r.provider(rt)
	if err != nil {
		return common.ModelResponse{}, err
	}
	var schema *jsonSchema
	if req.JSONSchema != nil {
		if schema, err = r.schemas.prepare(*req.JSONSchema); err != nil {
			return common.ModelResponse{}, err
		}
	}

	call := Call{
		Model: rt.Model, System: req.System, Messages: append([]common.ModelMessage(nil), req.Messages...),
		MaxTokens: maxTokens(req, rt), Temperature: temperature(req, rt), PromptHash: PromptHash(req),
	}
	if schema != nil {
		call.JSONMode = true
		if prov.NativeJSON() && schema.native {
			call.Schema = schema.text
		} else {
			call.System = strings.TrimSpace(call.System + "\n\n" + schema.instruction())
		}
	}

	resp := common.ModelResponse{Model: rt.Model, Provider: rt.Provider}
	attempts := 1
	if schema != nil {
		attempts = jsonRetryAttempts
	}
	var invalid error
	for attempt := 1; attempt <= attempts; attempt++ {
		call.Attempt = attempt
		res, wall, err := r.callProvider(ctx, sc, rt, prov, call)
		if err != nil {
			return resp, err
		}
		tin, tout, cost := res.TokensIn, res.TokensOut, priceMicros(rt, res.TokensIn, res.TokensOut)
		resp.TokensIn += tin
		resp.TokensOut += tout
		resp.CostUsdMicros += cost
		resp.LatencyMs += wall.Milliseconds()
		resp.Text = res.Text
		r.dump(ctx, req.Logical, attempt, call, res)
		if err := r.record(ctx, sc, req, rt, tin, tout, cost, wall); err != nil {
			return resp, err
		}
		if schema == nil {
			return resp, nil
		}
		doc, verr := schema.parse(res.Text)
		if verr == nil {
			resp.JSON = doc
			return resp, nil
		}
		invalid = verr
		call.Messages = append(call.Messages,
			common.ModelMessage{Role: "assistant", Content: res.Text},
			common.ModelMessage{Role: "user", Content: "That reply failed JSON validation: " + verr.Error() +
				"\nReply again with only the corrected JSON document."})
	}
	return resp, fmt.Errorf("%w: %s after %d attempts: %v", ErrInvalidJSON, req.Logical, attempts, invalid)
}

// callProvider budget-checks, then calls the provider with retry on 429 and 5xx.
func (r *Router) callProvider(ctx context.Context, sc Scope, rt Route, prov Provider, call Call) (Result, time.Duration, error) {
	if err := r.checkBudget(ctx, sc, rt, call); err != nil {
		return Result{}, 0, err
	}
	var res Result
	start := r.clock.Now()
	err := r.withRetry(ctx, func(ctx context.Context) (err error) {
		res, err = prov.Complete(ctx, rt, call)
		return err
	})
	if err != nil {
		return Result{}, 0, err
	}
	return res, r.clock.Now().Sub(start), nil
}

func (r *Router) checkBudget(ctx context.Context, sc Scope, rt Route, call Call) error {
	if r.budget == nil || sc.RunID == "" {
		return nil
	}
	return r.budget.CheckEstimate(ctx, sc.RunID, estimateMicros(rt, call))
}

func (r *Router) withRetry(ctx context.Context, fn func(context.Context) error) error {
	return retry.Do(ctx, retry.Config{
		MaxAttempts: r.maxAttempts, BaseDelay: retryBaseDelay, Clock: r.clock, RetryIf: retryable,
	}, func(ctx context.Context) error {
		err := fn(ctx)
		var rl *rateLimitError
		if errors.As(err, &rl) {
			return retry.AfterError(err, rl.after)
		}
		return err
	})
}

// record ledgers one provider call and updates the token and cost counters.
func (r *Router) record(ctx context.Context, sc Scope, req common.ModelRequest, rt Route, tin, tout int, cost int64, wall time.Duration) error {
	entry := common.LedgerEntry{
		ProjectID: sc.ProjectID, RunID: sc.RunID, Kind: KindModelCall, Stage: req.Stage, Model: rt.Logical,
		SkillKey: sc.SkillKey, TicketRef: sc.TicketRef, PRRef: sc.PRRef,
		TokensIn: tin, TokensOut: tout, CostUsdMicros: cost, WallMs: wall.Milliseconds(),
	}
	if err := r.ledger.Append(ctx, entry); err != nil {
		return fmt.Errorf("models: ledger append: %w", err)
	}
	r.count(ctx, rt.Logical, string(req.Stage), tin, tout, cost)
	lg := r.log(ctx)
	lg.Info().Str("logical", rt.Logical).Str("provider", rt.Provider).Str("model", rt.Model).
		Str("stage", string(req.Stage)).Int("tokens_in", tin).Int("tokens_out", tout).
		Int64("cost_usd_micros", cost).Int64("wall_ms", wall.Milliseconds()).Msg("model_call")
	return nil
}

func (r *Router) count(ctx context.Context, logical, stage string, tin, tout int, cost int64) {
	otel.Counter("forgeqa_model_tokens_total").Add(ctx, int64(tin), otel.Labels{"model": logical, "direction": "in"})
	otel.Counter("forgeqa_model_tokens_total").Add(ctx, int64(tout), otel.Labels{"model": logical, "direction": "out"})
	if stage == "" {
		stage = noStageLabel
	}
	otel.Counter("forgeqa_stage_cost_usd_micros").Add(ctx, cost, otel.Labels{"stage": stage, "model": logical})
}

// Embed implements ports.Models. The call is budget-checked and ledgered like a completion.
func (r *Router) Embed(ctx context.Context, logical string, texts []string) ([][]float32, error) {
	if logical == "" || len(texts) == 0 {
		return nil, fmt.Errorf("%w: logical model and texts are required", ErrInvalid)
	}
	sc := ScopeFrom(ctx)
	if sc.ProjectID == "" {
		return nil, fmt.Errorf("%w: no project in context (models.WithScope)", ErrInvalid)
	}
	ctx, span := otel.StartSpan(otel.WithBudget(ctx), spanModule, "models.embed", attribute.String("project_id", sc.ProjectID))
	defer span.End()
	vecs, err := r.embed(ctx, sc, logical, texts)
	if err != nil {
		otel.RecordFailure(span, err, errorCode(err))
	}
	return vecs, err
}

func (r *Router) embed(ctx context.Context, sc Scope, logical string, texts []string) ([][]float32, error) {
	rt, err := r.resolver.Resolve(ctx, sc.ProjectID, logical)
	if err != nil {
		return nil, err
	}
	prov, err := r.provider(rt)
	if err != nil {
		return nil, err
	}
	if r.budget != nil && sc.RunID != "" {
		if err := r.budget.CheckEstimate(ctx, sc.RunID, priceMicros(rt, charTokens(len(strings.Join(texts, ""))), 0)); err != nil {
			return nil, err
		}
	}
	var res EmbedResult
	start := r.clock.Now()
	if err := r.withRetry(ctx, func(ctx context.Context) (err error) {
		res, err = prov.Embed(ctx, rt, texts)
		return err
	}); err != nil {
		return nil, err
	}
	wall := r.clock.Now().Sub(start)
	dim := len(res.Vectors[0])
	for _, v := range res.Vectors {
		if len(v) != dim || dim == 0 {
			return nil, fmt.Errorf("%w: %s returned vectors of different dimensions", ErrProviderUnavailable, rt.Provider)
		}
	}
	cost := priceMicros(rt, res.TokensIn, 0)
	if err := r.record(ctx, sc, common.ModelRequest{Logical: logical}, rt, res.TokensIn, 0, cost, wall); err != nil {
		return nil, err
	}
	return res.Vectors, nil
}

// dump writes the request and reply of one attempt to QA_MODEL_DEBUG_DUMP.
// Only QA_ENV=dev honours it: prompt and completion bodies stay off every
// other disk, log, span and bus event.
func (r *Router) dump(ctx context.Context, logical string, attempt int, call Call, res Result) {
	if r.cfg.DebugDumpDir == "" || r.cfg.Env != devEnv {
		return
	}
	body, err := json.MarshalIndent(map[string]any{
		"logical": logical, "attempt": attempt, "system": call.System, "messages": call.Messages, "reply": res.Text,
	}, "", "  ")
	if err == nil {
		err = os.MkdirAll(r.cfg.DebugDumpDir, 0o700)
	}
	if err == nil {
		name := fmt.Sprintf("%d-%s-%d.json", r.clock.Now().UnixNano(), logical, attempt)
		err = os.WriteFile(filepath.Join(r.cfg.DebugDumpDir, name), body, 0o600)
	}
	if err != nil {
		lg := r.log(ctx)
		lg.Warn().Str("logical", logical).Msg("model_debug_dump_failed")
	}
}

func maxTokens(req common.ModelRequest, rt Route) int {
	switch {
	case req.MaxTokens > 0:
		return req.MaxTokens
	case rt.MaxTokens > 0:
		return rt.MaxTokens
	}
	return defaultMaxTokens
}

func temperature(req common.ModelRequest, rt Route) float64 {
	switch {
	case req.Temperature != 0:
		return req.Temperature
	case rt.Temperature != nil:
		return *rt.Temperature
	case rt.Logical == LogicalJudge || rt.Logical == LogicalPlanner:
		return 0
	}
	return defaultTemperature
}

// per1k returns ceil(tokens * pricePer1k / 1000) so a call is never under-charged.
func per1k(tokens int, pricePer1k int64) int64 {
	if tokens <= 0 || pricePer1k <= 0 {
		return 0
	}
	return (int64(tokens)*pricePer1k + 999) / 1000
}

func priceMicros(rt Route, tin, tout int) int64 {
	return per1k(tin, rt.PriceInMicrosPer1k) + per1k(tout, rt.PriceOutMicrosPer1k)
}

// charTokens estimates tokens at about four characters each.
func charTokens(chars int) int { return chars/4 + 1 }

// estimateMicros prices a call before it is made: the prompt at about four
// characters per token plus the whole completion allowance.
func estimateMicros(rt Route, call Call) int64 {
	chars := len(call.System)
	for _, m := range call.Messages {
		chars += len(m.Content)
	}
	out := call.MaxTokens
	if out <= 0 {
		out = defaultMaxTokens
	}
	return priceMicros(rt, charTokens(chars), out)
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrBudgetExceeded):
		return "budget_exceeded"
	case errors.Is(err, ErrInvalidJSON):
		return "invalid_json"
	case errors.Is(err, ErrRateLimited):
		return "rate_limited"
	case errors.Is(err, ErrProviderUnavailable):
		return "provider_unavailable"
	case errors.Is(err, ErrProviderRejected):
		return "provider_rejected"
	case errors.Is(err, ErrNoRoute):
		return "no_route"
	case errors.Is(err, ErrUnsupported):
		return "unsupported"
	case errors.Is(err, ErrInvalid):
		return "invalid"
	}
	return "error"
}
