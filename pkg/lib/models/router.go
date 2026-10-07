package models

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	qaotel "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

// AheadBudget is a ports.Budget that can also refuse a call whose estimated
// cost would pass the limit. *Budget is one.
type AheadBudget interface {
	ports.Budget
	CheckAhead(ctx context.Context, runID string, estimateMicros int64) error
}

// Options builds a Router. Only Routes is needed for a router that answers from
// the environment default; everything else has a working default.
type Options struct {
	// Config is the environment setup (QA_MODEL_*).
	Config Config
	// Routes reads qa_model_routes. Nil means only the environment default
	// route exists.
	Routes RouteStore
	// Secrets resolves API key references. Nil is fine while no endpoint names one.
	Secrets ports.SecretResolver
	// Ledger records every model call. Nil records nothing (probes and tools only).
	Ledger LedgerSink
	// Budget is checked before each model call of a run. Nil disables the check.
	Budget ports.Budget
	// Publisher announces com.forgeqa.ledger.appended. Nil publishes nothing.
	Publisher bus.Publisher
	// Metrics receives the counters. Nil uses OTelMetrics.
	Metrics Metrics
	// Clock supplies the retry waits. Nil is the wall clock.
	Clock clock.Clock
	// HTTPClient is used by the HTTP adapters. Nil gets a 2-minute timeout client.
	HTTPClient *http.Client
	// Providers replaces or adds adapters by provider name, for the mock and for tests.
	Providers map[string]Provider
}

// Router implements ports.Models.
type Router struct {
	cfg       Config
	resolver  *Resolver
	secrets   ports.SecretResolver
	ledger    LedgerSink
	budget    ports.Budget
	publisher bus.Publisher
	metrics   Metrics
	clock     clock.Clock
	client    *http.Client

	mu         sync.Mutex
	providers  map[string]Provider
	validators sync.Map // schema text -> *schemaValidator
}

var _ ports.Models = (*Router)(nil)

// NewRouter returns a Router.
func NewRouter(o Options) *Router {
	r := &Router{
		cfg:       o.Config,
		resolver:  NewResolver(o.Routes, o.Config),
		secrets:   o.Secrets,
		ledger:    o.Ledger,
		budget:    o.Budget,
		publisher: o.Publisher,
		metrics:   o.Metrics,
		clock:     o.Clock,
		client:    o.HTTPClient,
		providers: map[string]Provider{},
	}
	if r.metrics == nil {
		r.metrics = OTelMetrics{}
	}
	if r.clock == nil {
		r.clock = clock.Real{}
	}
	if r.client == nil {
		r.client = &http.Client{Timeout: 2 * time.Minute}
	}
	r.providers[ProviderMock] = NewMockProvider()
	for name, p := range o.Providers {
		r.providers[name] = p
	}
	return r
}

// Resolver returns the route resolver of r, for the HTTP handlers.
func (r *Router) Resolver() *Resolver { return r.resolver }

// Routes returns the route store of r, nil when r runs on environment defaults.
func (r *Router) Routes() RouteStore { return r.resolver.store }

type adapterFactory func(h *httpClient, ep Endpoint) Provider

var adapters = map[string]struct {
	build       adapterFactory
	defaultBase string
}{
	ProviderBifrost:   {newBifrostAdapter, ""},
	ProviderOpenAI:    {newOpenAIAdapter, "https://api.openai.com"},
	ProviderAnthropic: {newAnthropicAdapter, "https://api.anthropic.com"},
	ProviderVertex:    {newVertexAdapter, ""},
	ProviderAzure:     {newAzureAdapter, ""},
	ProviderOllama:    {newOllamaAdapter, "http://localhost:11434"},
}

func (r *Router) provider(name string) (Provider, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, ok := r.providers[name]; ok {
		return p, nil
	}
	spec, ok := adapters[name]
	if !ok {
		return nil, fmt.Errorf("%w: unknown provider %q", ErrNotConfigured, name)
	}
	ep := r.cfg.endpointFor(name)
	base := strings.TrimRight(ep.BaseURL, "/")
	if base == "" {
		base = spec.defaultBase
	}
	if base == "" {
		return nil, fmt.Errorf("%w: %s needs %s or an endpoint override", ErrNotConfigured, name, EnvEndpoint)
	}
	h := &httpClient{name: name, client: r.client, base: base, clk: r.clock}
	if ep.APIKeyRef != "" {
		ref := ep.APIKeyRef
		h.key = func(ctx context.Context) (string, error) {
			if r.secrets == nil {
				return "", fmt.Errorf("%w: no secret resolver for %s", ErrNotConfigured, name)
			}
			v, err := r.secrets.Resolve(ctx, ref)
			if err != nil {
				return "", fmt.Errorf("%w: resolve api key for %s: %w", ErrNotConfigured, name, err)
			}
			return v, nil
		}
	}
	p := spec.build(h, ep)
	r.providers[name] = p
	return p, nil
}

// callInfo is what one provider attempt needs to be accounted.
type callInfo struct {
	work    Work
	runID   string
	stage   common.StageID
	logical string
	route   Route
}

// Complete implements ports.Models.
func (r *Router) Complete(ctx context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	if req.Logical == "" || len(req.Messages) == 0 {
		return common.ModelResponse{}, fmt.Errorf("%w: a completion needs a logical model and at least one message", ports.ErrInvalid)
	}
	work := WorkFrom(ctx)
	if work.ProjectID == "" {
		return common.ModelResponse{}, fmt.Errorf("%w: no project on the context: use models.WithWork", ports.ErrInvalid)
	}
	ctx, span := qaotel.StartSpan(ctx, "stages", "models.complete",
		attribute.String("project_id", work.ProjectID), attribute.String("stage", string(req.Stage)))
	defer span.End()

	resp, err := r.complete(ctx, req, work)
	if err != nil {
		span.SetAttributes(attribute.String(qaotel.AttrErrorCode, errorCode(err)))
	}
	return resp, err
}

func (r *Router) complete(ctx context.Context, req common.ModelRequest, work Work) (common.ModelResponse, error) {
	route, err := r.resolver.Resolve(ctx, work.ProjectID, req.Logical)
	if err != nil {
		return common.ModelResponse{}, err
	}
	prov, err := r.provider(route.Provider)
	if err != nil {
		return common.ModelResponse{}, err
	}
	var schema string
	var validator *schemaValidator
	if req.JSONSchema != nil && *req.JSONSchema != "" {
		schema = *req.JSONSchema
		if validator, err = r.schemaValidator(schema); err != nil {
			return common.ModelResponse{}, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
		}
	}

	runID := req.RunID
	if runID == "" {
		runID = log.ReqFields(ctx).RunID
	}
	info := callInfo{work: work, runID: runID, stage: req.Stage, logical: req.Logical, route: route}
	chat := ChatRequest{
		Logical:     req.Logical,
		Model:       route.Model,
		System:      req.System,
		Messages:    append([]common.ModelMessage(nil), req.Messages...),
		JSONSchema:  schema,
		MaxTokens:   outputCap(req, route),
		Temperature: temperatureFor(req, route),
	}

	out := common.ModelResponse{Model: route.Model, Provider: route.Provider}
	attempts := 1
	if validator != nil {
		attempts = 2
	}
	var lastViolation string
	for attempt := 0; attempt < attempts; attempt++ {
		if err := r.checkBudget(ctx, info, chat); err != nil {
			return out, err
		}
		res, took, err := r.chat(ctx, prov, chat)
		if err != nil {
			return out, err
		}
		cost := price(route, res.TokensIn, res.TokensOut)
		out.TokensIn += res.TokensIn
		out.TokensOut += res.TokensOut
		out.CostUsdMicros += cost
		out.LatencyMs += took.Milliseconds()
		out.Text = res.Text
		if err := r.account(ctx, info, res.TokensIn, res.TokensOut, cost, took); err != nil {
			return out, err
		}
		r.dump(ctx, info, chat, res.Text)

		if validator == nil {
			return out, nil
		}
		doc, violation := validator.check(res.Text)
		if violation == "" {
			out.JSON = doc
			return out, nil
		}
		lastViolation = violation
		chat.Messages = append(chat.Messages,
			common.ModelMessage{Role: "assistant", Content: res.Text},
			common.ModelMessage{Role: "user", Content: retryInstruction(violation)})
	}
	return out, fmt.Errorf("%w: %s", ErrInvalidJSON, lastViolation)
}

func retryInstruction(violation string) string {
	return "Your previous reply did not satisfy the required JSON Schema:\n" + violation +
		"\nReply again with only the corrected JSON document."
}

// chat sends one request with retries on 429, 5xx and connection errors and
// returns the wall time of the successful attempt.
func (r *Router) chat(ctx context.Context, prov Provider, req ChatRequest) (ChatResult, time.Duration, error) {
	var (
		res  ChatResult
		took time.Duration
	)
	err := retry.Do(ctx, backoff(r.clock), func(ctx context.Context) error {
		start := time.Now()
		var err error
		res, err = prov.Chat(ctx, req)
		took = time.Since(start)
		return withRetryAfter(err)
	})
	if err != nil {
		return ChatResult{}, 0, classify(err)
	}
	return res, took, nil
}

func (r *Router) embed(ctx context.Context, prov Provider, req EmbedRequest) (EmbedResult, time.Duration, error) {
	var (
		res  EmbedResult
		took time.Duration
	)
	err := retry.Do(ctx, backoff(r.clock), func(ctx context.Context) error {
		start := time.Now()
		var err error
		res, err = prov.Embed(ctx, req)
		took = time.Since(start)
		return withRetryAfter(err)
	})
	if err != nil {
		return EmbedResult{}, 0, classify(err)
	}
	return res, took, nil
}

// Embed implements ports.Models.
func (r *Router) Embed(ctx context.Context, logical string, texts []string) ([][]float32, error) {
	if logical == "" || len(texts) == 0 {
		return nil, fmt.Errorf("%w: embedding needs a logical model and at least one text", ports.ErrInvalid)
	}
	work := WorkFrom(ctx)
	if work.ProjectID == "" {
		return nil, fmt.Errorf("%w: no project on the context: use models.WithWork", ports.ErrInvalid)
	}
	route, err := r.resolver.Resolve(ctx, work.ProjectID, logical)
	if err != nil {
		return nil, err
	}
	prov, err := r.provider(route.Provider)
	if err != nil {
		return nil, err
	}
	info := callInfo{work: work, runID: log.ReqFields(ctx).RunID, logical: logical, route: route}
	size := 0
	for _, t := range texts {
		size += len(t)
	}
	if err := r.checkBudgetEstimate(ctx, info, price(route, size/4+1, 0)); err != nil {
		return nil, err
	}
	res, took, err := r.embed(ctx, prov, EmbedRequest{Logical: logical, Model: route.Model, Texts: texts})
	if err != nil {
		return nil, err
	}
	if len(res.Vectors) != len(texts) {
		return nil, fmt.Errorf("%w: %s returned %d vectors for %d texts", ErrProvider, route.Provider, len(res.Vectors), len(texts))
	}
	for _, v := range res.Vectors {
		if len(v) == 0 || len(v) != len(res.Vectors[0]) {
			return nil, fmt.Errorf("%w: %s returned vectors of unequal or zero size", ErrProvider, route.Provider)
		}
	}
	if err := r.account(ctx, info, res.TokensIn, 0, price(route, res.TokensIn, 0), took); err != nil {
		return nil, err
	}
	return res.Vectors, nil
}

func (r *Router) checkBudget(ctx context.Context, info callInfo, chat ChatRequest) error {
	size := len(chat.System) + len(chat.JSONSchema)
	for _, m := range chat.Messages {
		size += len(m.Content)
	}
	return r.checkBudgetEstimate(ctx, info, price(info.route, size/4+1, chat.MaxTokens))
}

// checkBudgetEstimate runs the budget before a model call. A call outside a run
// has nothing to charge against and is not checked.
func (r *Router) checkBudgetEstimate(ctx context.Context, info callInfo, estimate int64) error {
	if r.budget == nil || info.runID == "" {
		return nil
	}
	if ahead, ok := r.budget.(AheadBudget); ok {
		return ahead.CheckAhead(ctx, info.runID, estimate)
	}
	return r.budget.Check(ctx, info.runID)
}

// account ledgers one model call, counts it and announces it. It never logs a
// prompt or a completion.
func (r *Router) account(ctx context.Context, info callInfo, tokensIn, tokensOut int, cost int64, took time.Duration) error {
	stage := string(info.stage)
	if stage == "" {
		stage = "none"
	}
	r.metrics.ModelTokens(ctx, info.logical, "in", int64(tokensIn))
	r.metrics.ModelTokens(ctx, info.logical, "out", int64(tokensOut))
	r.metrics.StageCost(ctx, stage, info.logical, cost)

	logger := log.FromCtx(ctx)
	logger.Debug().Str("event", "model_call").Str("logical", info.logical).Str("provider", info.route.Provider).
		Int("tokens_in", tokensIn).Int("tokens_out", tokensOut).Int64("cost_usd_micros", cost).
		Int64("latency_ms", took.Milliseconds()).Msg("model_call")

	if r.ledger == nil {
		return nil
	}
	entry := common.LedgerEntry{
		ProjectID:     info.work.ProjectID,
		RunID:         info.runID,
		Kind:          KindModelCall,
		Stage:         info.stage,
		Model:         info.logical,
		SkillKey:      info.work.SkillKey,
		TicketRef:     info.work.TicketRef,
		PRRef:         info.work.PRRef,
		TokensIn:      tokensIn,
		TokensOut:     tokensOut,
		CostUsdMicros: cost,
		WallMs:        took.Milliseconds(),
	}
	if err := r.ledger.Append(ctx, entry); err != nil {
		return fmt.Errorf("models: ledger append: %w", err)
	}
	r.announce(ctx, entry)
	return nil
}

func (r *Router) announce(ctx context.Context, e common.LedgerEntry) {
	if r.publisher == nil {
		return
	}
	data := map[string]any{
		"projectId":     e.ProjectID,
		"runId":         e.RunID,
		"kind":          e.Kind,
		"costUsdMicros": e.CostUsdMicros,
	}
	if err := r.publisher.Publish(ctx, bus.Event{Type: bus.TypeLedgerAppended, Data: data}); err != nil {
		logger := log.FromCtx(ctx)
		logger.Warn().Err(err).Msg("ledger_event_not_published")
	}
}

// price returns the cost in USD micros of tokensIn and tokensOut on route,
// rounded up to a whole micro.
func price(route Route, tokensIn, tokensOut int) int64 {
	micros := int64(tokensIn)*route.PriceInMicrosPer1k + int64(tokensOut)*route.PriceOutMicrosPer1k
	return (micros + 999) / 1000
}

// outputCap is the completion limit: the request's, bounded by the route's.
func outputCap(req common.ModelRequest, route Route) int {
	switch {
	case req.MaxTokens > 0 && route.MaxTokens > 0:
		return min(req.MaxTokens, route.MaxTokens)
	case req.MaxTokens > 0:
		return req.MaxTokens
	case route.MaxTokens > 0:
		return route.MaxTokens
	}
	return defaultMaxTokens
}

// temperatureFor picks the request's temperature, else the route's, else the
// logical model's default. A zero request temperature means "not set".
func temperatureFor(req common.ModelRequest, route Route) *float64 {
	if req.Temperature > 0 {
		t := req.Temperature
		return &t
	}
	if route.Temperature != nil {
		t := *route.Temperature
		return &t
	}
	if t, ok := defaultTemperature(req.Logical); ok {
		return &t
	}
	return nil
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrBudgetExceeded):
		return "budget_exceeded"
	case errors.Is(err, ErrInvalidJSON):
		return "invalid_json"
	case errors.Is(err, ErrRateLimited):
		return "rate_limited"
	case errors.Is(err, ErrNoRoute):
		return "no_route"
	case errors.Is(err, ErrNotConfigured):
		return "not_configured"
	case errors.Is(err, ErrProvider):
		return "provider_error"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "canceled"
	}
	return "error"
}
