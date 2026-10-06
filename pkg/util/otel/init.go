package otel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Environment variables read by Init.
const (
	EnvServiceName    = "OTEL_SERVICE_NAME"
	EnvEndpoint       = "OTEL_EXPORTER_OTLP_ENDPOINT"
	EnvTracesEnabled  = "OTEL_TRACES_ENABLED"
	EnvTraceModules   = "OTEL_TRACE_MODULES"
	EnvTracesSampler  = "OTEL_TRACES_SAMPLER"
	EnvSamplerArg     = "OTEL_TRACES_SAMPLER_ARG"
	EnvServiceVersion = "QA_VERSION"

	defaultEndpoint = "localhost:4317"
	instrumentation = "forgeqa/pkg/util/otel"
	metricInterval  = 15 * time.Second
)

// state is everything the package reads on the hot path. Init swaps it
// atomically; shutdown puts the zero state back.
type state struct {
	tracer      trace.Tracer
	enabled     bool
	modules     map[string]struct{} // nil: every module
	meter       metric.Meter
	instruments *instrumentSet
	logger      zerolog.Logger
}

var cur atomic.Pointer[state]

func current() *state {
	if st := cur.Load(); st != nil {
		return st
	}
	return defaultState()
}

// defaultState is what the package uses before Init and after shutdown: every
// module enabled, no-op tracer and meter.
var defaultState = sync.OnceValue(func() *state {
	meter := metricnoop.NewMeterProvider().Meter(meterName)
	set, _ := newInstrumentSet(meter)
	return &state{
		tracer:      tracenoop.NewTracerProvider().Tracer(instrumentation),
		enabled:     true,
		meter:       meter,
		instruments: set,
		logger:      log.New("unknown", "otel"),
	}
})

func (s *state) moduleEnabled(module string) bool {
	if !s.enabled {
		return false
	}
	if s.modules == nil {
		return true
	}
	_, ok := s.modules[strings.ToLower(module)]
	return ok
}

// Options configure InitWith. Init uses the process environment and the OTLP
// exporters; tests pass in-memory replacements.
type Options struct {
	ServiceName string
	// Getenv replaces os.Getenv.
	Getenv func(string) string
	// SpanExporter replaces the OTLP trace exporter. Spans are exported
	// synchronously when it is set.
	SpanExporter sdktrace.SpanExporter
	// MetricReader replaces the periodic OTLP metric reader.
	MetricReader sdkmetric.Reader
	// Logger replaces the package logger (service=<ServiceName>, module=otel).
	Logger *zerolog.Logger
}

// Init configures tracing and metrics for one process and returns the function
// that flushes and stops them. Call shutdown before the process exits.
//
// Traces go over OTLP gRPC to OTEL_EXPORTER_OTLP_ENDPOINT (default
// localhost:4317). The sampler comes from OTEL_TRACES_SAMPLER and
// OTEL_TRACES_SAMPLER_ARG. OTEL_TRACES_ENABLED=false turns every span into a
// no-op, and OTEL_TRACE_MODULES (comma list) limits spans to those modules.
func Init(ctx context.Context, serviceName string) (shutdown func(context.Context) error, err error) {
	return InitWith(ctx, Options{ServiceName: serviceName})
}

// InitWith is Init with injectable dependencies.
func InitWith(ctx context.Context, opts Options) (shutdown func(context.Context) error, err error) {
	env := opts.Getenv
	if env == nil {
		env = os.Getenv
	}
	name := opts.ServiceName
	if v := env(EnvServiceName); v != "" {
		name = v
	}
	if name == "" {
		return nil, errors.New("otel: service name is required")
	}
	logger := log.New(name, "otel")
	if opts.Logger != nil {
		logger = *opts.Logger
	}

	sampler, err := samplerFromEnv(env)
	if err != nil {
		return nil, err
	}
	res, err := resource.New(ctx, resource.WithTelemetrySDK(), resource.WithAttributes(
		attribute.String("service.name", name),
		attribute.String("service.version", valueOr(env(EnvServiceVersion), "dev")),
		attribute.String("deployment.environment", valueOr(env(EnvQAEnv), "dev")),
	))
	if err != nil {
		return nil, fmt.Errorf("otel: resource: %w", err)
	}

	endpoint := valueOr(env(EnvEndpoint), defaultEndpoint)
	enabled := parseBool(env(EnvTracesEnabled), true)
	tpOpts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res), sdktrace.WithSampler(sampler)}
	switch {
	case !enabled:
	case opts.SpanExporter != nil:
		tpOpts = append(tpOpts, sdktrace.WithSyncer(opts.SpanExporter))
	default:
		exp, expErr := otlptracegrpc.New(ctx, traceEndpointOptions(endpoint)...)
		if expErr != nil {
			return nil, fmt.Errorf("otel: trace exporter: %w", expErr)
		}
		tpOpts = append(tpOpts, sdktrace.WithBatcher(exp))
	}
	tp := sdktrace.NewTracerProvider(tpOpts...)

	reader := opts.MetricReader
	if reader == nil {
		mexp, mErr := otlpmetricgrpc.New(ctx, metricEndpointOptions(endpoint)...)
		if mErr != nil {
			_ = tp.Shutdown(ctx)
			return nil, fmt.Errorf("otel: metric exporter: %w", mErr)
		}
		reader = sdkmetric.NewPeriodicReader(mexp, sdkmetric.WithInterval(metricInterval))
	}
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(reader))
	meter := mp.Meter(meterName)
	set, err := newInstrumentSet(meter)
	if err != nil {
		_ = tp.Shutdown(ctx)
		_ = mp.Shutdown(ctx)
		return nil, err
	}

	st := &state{
		tracer:      tp.Tracer(instrumentation),
		enabled:     enabled,
		modules:     parseModules(env(EnvTraceModules)),
		meter:       meter,
		instruments: set,
		logger:      logger,
	}
	cur.Store(st)
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(e error) {
		logger.Warn().Err(e).Msg("otel_export_error")
	}))

	return func(ctx context.Context) error {
		cur.CompareAndSwap(st, nil)
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx))
	}, nil
}

func valueOr(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}

func parseBool(v string, def bool) bool {
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return b
}

// parseModules turns OTEL_TRACE_MODULES into a set. Empty and "*" mean every module.
func parseModules(v string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, m := range strings.Split(v, ",") {
		m = strings.ToLower(strings.TrimSpace(m))
		if m == "*" {
			return nil
		}
		if m != "" {
			set[m] = struct{}{}
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

func samplerFromEnv(env func(string) string) (sdktrace.Sampler, error) {
	name := strings.ToLower(valueOr(env(EnvTracesSampler), "parentbased_always_on"))
	ratio := 1.0
	if arg := strings.TrimSpace(env(EnvSamplerArg)); arg != "" {
		f, err := strconv.ParseFloat(arg, 64)
		if err != nil || f < 0 || f > 1 {
			return nil, fmt.Errorf("otel: %s=%q is not a ratio between 0 and 1", EnvSamplerArg, arg)
		}
		ratio = f
	}
	switch name {
	case "always_on":
		return sdktrace.AlwaysSample(), nil
	case "always_off":
		return sdktrace.NeverSample(), nil
	case "traceidratio":
		return sdktrace.TraceIDRatioBased(ratio), nil
	case "parentbased_always_on":
		return sdktrace.ParentBased(sdktrace.AlwaysSample()), nil
	case "parentbased_always_off":
		return sdktrace.ParentBased(sdktrace.NeverSample()), nil
	case "parentbased_traceidratio":
		return sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio)), nil
	}
	return nil, fmt.Errorf("otel: unsupported %s=%q", EnvTracesSampler, name)
}

func traceEndpointOptions(endpoint string) []otlptracegrpc.Option {
	if strings.Contains(endpoint, "://") {
		return []otlptracegrpc.Option{otlptracegrpc.WithEndpointURL(endpoint)}
	}
	return []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(endpoint), otlptracegrpc.WithInsecure()}
}

func metricEndpointOptions(endpoint string) []otlpmetricgrpc.Option {
	if strings.Contains(endpoint, "://") {
		return []otlpmetricgrpc.Option{otlpmetricgrpc.WithEndpointURL(endpoint)}
	}
	return []otlpmetricgrpc.Option{otlpmetricgrpc.WithEndpoint(endpoint), otlpmetricgrpc.WithInsecure()}
}
