package otel

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	// MaxSpansPerRequest is the span budget of one request or stage.
	MaxSpansPerRequest = 3
	// MaxSpanAttributes is the attribute budget of one span.
	MaxSpanAttributes = 5

	// AttrModule and the other keys are the span attribute names.
	AttrModule    = "module"
	AttrHTTPRoute = "http.route"
	AttrErrorCode = "error_code"
)

// allowedAttrs are the only span attribute keys. Anything else (a request
// body, an authorization header, a free-form id) is dropped.
var allowedAttrs = map[string]struct{}{
	"service.name": {},
	"module":       {},
	"tenant_id":    {},
	"project_id":   {},
	"http.route":   {},
	"stage":        {},
	"skill_key":    {},
	"overall":      {},
	"error_code":   {},
}

// AllowedAttributes returns the span attribute keys that are not dropped.
func AllowedAttributes() []string {
	keys := make([]string, 0, len(allowedAttrs))
	for k := range allowedAttrs {
		keys = append(keys, k)
	}
	return keys
}

type budgetKey struct{}

// spanBudget counts the spans started under one request or stage context.
type spanBudget struct{ started atomic.Int32 }

// WithBudget returns a context with a fresh span budget. The HTTP middleware,
// each bus consumer message and each pipeline stage call it once at their
// root. StartSpan creates a budget by itself when the context has none.
func WithBudget(ctx context.Context) context.Context {
	return context.WithValue(ctx, budgetKey{}, &spanBudget{})
}

// StartSpan starts a span of module under ctx and returns the context that
// carries it. attrs are filtered by the allow-list; module is always set.
//
// It creates no span, and returns a span that must not be ended by the caller
// to matter, in two cases: the module is not enabled (OTEL_TRACES_ENABLED,
// OTEL_TRACE_MODULES), and the fourth span of one budget, which gets the
// parent span back and logs span_budget_exceeded at debug level.
func StartSpan(ctx context.Context, module, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return startSpan(ctx, module, name, trace.SpanKindInternal, attrs)
}

func startSpan(ctx context.Context, module, name string, kind trace.SpanKind, attrs []attribute.KeyValue) (context.Context, trace.Span) {
	st := current()
	if !st.moduleEnabled(module) {
		_, sp := tracenoop.NewTracerProvider().Tracer(instrumentation).Start(ctx, name)
		return ctx, sp
	}
	b, _ := ctx.Value(budgetKey{}).(*spanBudget)
	if b == nil {
		b = &spanBudget{}
		ctx = context.WithValue(ctx, budgetKey{}, b)
	}
	logger := spanLogger(ctx, st)
	if b.started.Add(1) > MaxSpansPerRequest {
		logger.Debug().Str("span", name).Msg("span_budget_exceeded")
		return ctx, borrowed{trace.SpanFromContext(ctx)}
	}

	g := &guard{logger: logger, keys: map[string]struct{}{}}
	first := g.filter(append([]attribute.KeyValue{attribute.String(AttrModule, module)}, attrs...))
	ctx, raw := st.tracer.Start(ctx, name, trace.WithSpanKind(kind), trace.WithAttributes(first...))
	sp := &guardedSpan{Span: raw, g: g}
	return trace.ContextWithSpan(ctx, sp), sp
}

func spanLogger(ctx context.Context, st *state) zerolog.Logger {
	if f := log.ReqFields(ctx); f != (log.Fields{}) {
		return log.FromCtx(ctx)
	}
	return st.logger
}

// guard enforces the attribute allow-list, the five-attribute cap and redaction.
type guard struct {
	mu     sync.Mutex
	keys   map[string]struct{}
	logger zerolog.Logger
}

func (g *guard) filter(in []attribute.KeyValue) []attribute.KeyValue {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]attribute.KeyValue, 0, len(in))
	for _, kv := range in {
		key := string(kv.Key)
		if _, ok := allowedAttrs[key]; !ok {
			g.logger.Debug().Str("attr", key).Msg("span_attribute_dropped")
			continue
		}
		if _, seen := g.keys[key]; !seen && len(g.keys) >= MaxSpanAttributes {
			g.logger.Debug().Str("attr", key).Msg("span_attribute_budget_exceeded")
			continue
		}
		g.keys[key] = struct{}{}
		if kv.Value.Type() == attribute.STRING {
			kv = attribute.String(key, redact.String(kv.Value.AsString()))
		}
		out = append(out, kv)
	}
	return out
}

// guardedSpan filters every attribute and event that reaches the SDK span.
type guardedSpan struct {
	trace.Span
	g *guard
}

func (s *guardedSpan) SetAttributes(kv ...attribute.KeyValue) {
	s.Span.SetAttributes(s.g.filter(kv)...)
}

func (s *guardedSpan) SetStatus(code codes.Code, description string) {
	s.Span.SetStatus(code, redact.String(description))
}

// AddEvent drops event attributes: they are not on the allow-list.
func (s *guardedSpan) AddEvent(name string, opts ...trace.EventOption) {
	cfg := trace.NewEventConfig(opts...)
	s.Span.AddEvent(name, trace.WithTimestamp(cfg.Timestamp()))
}

// RecordError records the error type only; error messages can carry secrets.
func (s *guardedSpan) RecordError(err error, opts ...trace.EventOption) {
	if err == nil {
		return
	}
	cfg := trace.NewEventConfig(opts...)
	s.Span.AddEvent("exception", trace.WithTimestamp(cfg.Timestamp()))
}

// borrowed is the parent span handed back when the budget is spent. Ending it
// does nothing, so `defer span.End()` cannot close the parent early.
type borrowed struct{ trace.Span }

func (borrowed) End(...trace.SpanEndOption) {}

// RecordFailure marks span as failed for a business operation: status Error
// with code as description, error_code attribute, and an error log line that
// carries err (redacted by the logger). Failed operations are logged and
// marked at 100 %, whatever the trace sampler decided.
func RecordFailure(span trace.Span, err error, code string) {
	span.SetStatus(codes.Error, code)
	span.SetAttributes(attribute.String(AttrErrorCode, code))
	lg := loggerOf(span)
	ev := lg.Error().Str(AttrErrorCode, code)
	if sc := span.SpanContext(); sc.HasTraceID() {
		ev = ev.Str("trace_id", sc.TraceID().String())
	}
	if err != nil {
		ev = ev.Err(err)
	}
	ev.Msg("operation_failed")
}

// loggerOf returns the request logger captured when span started, or the
// package logger for spans that did not come from StartSpan.
func loggerOf(span trace.Span) zerolog.Logger {
	if gs, ok := span.(*guardedSpan); ok {
		return gs.g.logger
	}
	if b, ok := span.(borrowed); ok {
		if gs, ok := b.Span.(*guardedSpan); ok {
			return gs.g.logger
		}
	}
	return current().logger
}
