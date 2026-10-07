package otel

import (
	"context"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestOtel_InitRequiresServiceName(t *testing.T) {
	if _, err := InitWith(context.Background(), Options{Getenv: envOf(nil)}); err == nil {
		t.Fatal("want an error without a service name")
	}
}

func TestOtel_InitEnvServiceNameWins(t *testing.T) {
	h := newHarness(t, map[string]string{EnvServiceName: "from-env"})
	_, sp := StartSpan(context.Background(), "api", "op")
	sp.End()
	spans := h.spans.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("exported %d spans", len(spans))
	}
	got := map[string]string{}
	for _, kv := range spans[0].Resource.Attributes() {
		got[string(kv.Key)] = kv.Value.Emit()
	}
	if got["service.name"] != "from-env" || got["service.version"] != "dev" || got["deployment.environment"] != "dev" {
		t.Errorf("resource = %v", got)
	}
}

func TestOtel_InitResourceFromEnv(t *testing.T) {
	h := newHarness(t, map[string]string{EnvServiceVersion: "1.2.3", EnvQAEnv: "staging"})
	_, sp := StartSpan(context.Background(), "api", "op")
	sp.End()
	got := map[string]string{}
	for _, kv := range h.spans.GetSpans()[0].Resource.Attributes() {
		got[string(kv.Key)] = kv.Value.Emit()
	}
	if got["service.name"] != "qa-api" || got["service.version"] != "1.2.3" || got["deployment.environment"] != "staging" {
		t.Errorf("resource = %v", got)
	}
}

func TestOtel_InitRejectsBadSampler(t *testing.T) {
	for _, env := range []map[string]string{
		{EnvTracesSampler: "nope"},
		{EnvTracesSampler: "traceidratio", EnvSamplerArg: "abc"},
		{EnvTracesSampler: "traceidratio", EnvSamplerArg: "1.5"},
	} {
		if _, err := InitWith(context.Background(), Options{ServiceName: "x", Getenv: envOf(env)}); err == nil {
			t.Errorf("env %v: want an error", env)
		}
	}
}

func TestOtel_SamplerFromEnv(t *testing.T) {
	cases := []struct {
		env     map[string]string
		sampled bool
		parent  bool
	}{
		{map[string]string{}, true, false},
		{map[string]string{EnvTracesSampler: "always_on"}, true, false},
		{map[string]string{EnvTracesSampler: "always_off"}, false, false},
		{map[string]string{EnvTracesSampler: "traceidratio", EnvSamplerArg: "0"}, false, false},
		{map[string]string{EnvTracesSampler: "traceidratio", EnvSamplerArg: "1"}, true, false},
		{map[string]string{EnvTracesSampler: "parentbased_always_off"}, false, false},
		{map[string]string{EnvTracesSampler: "parentbased_always_off"}, true, true},
		{map[string]string{EnvTracesSampler: "parentbased_traceidratio", EnvSamplerArg: "0"}, false, false},
		{map[string]string{EnvTracesSampler: "parentbased_traceidratio", EnvSamplerArg: "0"}, true, true},
	}
	for _, c := range cases {
		s, err := samplerFromEnv(envOf(c.env))
		if err != nil {
			t.Fatalf("%v: %v", c.env, err)
		}
		params := sdktrace.SamplingParameters{
			TraceID: trace.TraceID{1, 2, 3},
			Name:    "x",
		}
		if c.parent {
			params.ParentContext = trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
				TraceID: trace.TraceID{1, 2, 3}, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled, Remote: true,
			}))
		} else {
			params.ParentContext = context.Background()
		}
		got := s.ShouldSample(params).Decision == sdktrace.RecordAndSample
		if got != c.sampled {
			t.Errorf("%v parent=%v: sampled = %v, want %v", c.env, c.parent, got, c.sampled)
		}
	}
}

func TestOtel_EndpointOptions(t *testing.T) {
	for _, ep := range []string{"otel-collector:4317", "http://otel-collector:4317", "https://collector.example:4317"} {
		if len(traceEndpointOptions(ep)) == 0 || len(metricEndpointOptions(ep)) == 0 {
			t.Errorf("no options for %q", ep)
		}
	}
	shutdown, err := InitWith(context.Background(), Options{
		ServiceName: "x",
		Getenv:      envOf(map[string]string{EnvEndpoint: "http://127.0.0.1:1"}),
	})
	if err != nil {
		t.Fatalf("a URL endpoint must be accepted: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_ = shutdown(ctx)
}

func TestOtel_ShutdownRestoresDefaultState(t *testing.T) {
	h := newHarness(t, map[string]string{EnvTraceModules: "worker"})
	if current().moduleEnabled("api") {
		t.Fatal("api must be gated while initialised")
	}
	if err := h.shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !current().moduleEnabled("api") {
		t.Fatal("default state enables every module")
	}
}

func TestOtel_AllowedAttributes(t *testing.T) {
	want := map[string]bool{"service.name": true, "module": true, "tenant_id": true, "project_id": true, "http.route": true,
		"stage": true, "skill_key": true, "overall": true, "error_code": true}
	got := AllowedAttributes()
	if len(got) != len(want) {
		t.Fatalf("allowed = %v", got)
	}
	for _, k := range got {
		if !want[k] {
			t.Errorf("unexpected allowed key %q", k)
		}
	}
}
