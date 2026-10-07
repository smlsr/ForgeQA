package otel

import (
	"bytes"
	"context"
	"testing"

	"github.com/rs/zerolog"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

type harness struct {
	spans    *tracetest.InMemoryExporter
	reader   *sdkmetric.ManualReader
	logs     *bytes.Buffer
	shutdown func(context.Context) error
}

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// newHarness runs InitWith with in-memory exporters. Logs go to a buffer at debug level.
func newHarness(t *testing.T, env map[string]string) *harness {
	t.Helper()
	h := &harness{
		spans:  tracetest.NewInMemoryExporter(),
		reader: sdkmetric.NewManualReader(),
		logs:   &bytes.Buffer{},
	}
	lg := log.New("qa-api", "otel", log.WithOutput(h.logs), log.WithLevel(zerolog.DebugLevel))
	shutdown, err := InitWith(context.Background(), Options{
		ServiceName:  "qa-api",
		Getenv:       envOf(env),
		SpanExporter: h.spans,
		MetricReader: h.reader,
		Logger:       &lg,
	})
	if err != nil {
		t.Fatalf("InitWith: %v", err)
	}
	h.shutdown = shutdown
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	return h
}

func (h *harness) collect(t *testing.T) metricdata.ResourceMetrics {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := h.reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	return rm
}

func (h *harness) metric(t *testing.T, name string) (metricdata.Metrics, bool) {
	t.Helper()
	rm := h.collect(t)
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == name {
				return m, true
			}
		}
	}
	return metricdata.Metrics{}, false
}

func spanAttrs(sp tracetest.SpanStub) map[string]string {
	m := map[string]string{}
	for _, kv := range sp.Attributes {
		m[string(kv.Key)] = kv.Value.Emit()
	}
	return m
}

// initOTLP runs Init, the production path with the OTLP gRPC exporters,
// against endpoint with every module on.
func initOTLP(t *testing.T, endpoint string) (func(context.Context) error, error) {
	t.Helper()
	return InitWith(context.Background(), Options{
		ServiceName: "qa-api",
		Getenv: envOf(map[string]string{
			EnvEndpoint:      endpoint,
			EnvTraceModules:  "api",
			EnvTracesSampler: "always_on",
		}),
	})
}
