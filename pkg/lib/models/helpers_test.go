package models

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

const (
	testProject = "p-hos"
	testRun     = "run-1"
	judgeSchema = `{"type":"object","required":["verdict"],"properties":{"verdict":{"enum":["PASS","FAIL"]}},"additionalProperties":false}`
)

type rig struct {
	router *Router
	routes *MemoryRoutes
	ledger *MemoryLedger
	mock   *Mock
	clock  *clock.Fake
	bus    *bus.FakeBus
	logs   *bytes.Buffer
	budget *Budget
}

type rigOption func(*Options, *rig)

func newRig(t *testing.T, opts ...rigOption) *rig {
	t.Helper()
	r := &rig{
		routes: NewMemoryRoutes(), ledger: &MemoryLedger{}, mock: NewMock(),
		clock: clock.NewFake(time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)), bus: bus.NewFakeBus("qa-worker"),
		logs: &bytes.Buffer{},
	}
	r.budget = &Budget{Spend: r.ledger}
	o := Options{
		Config: Config{}, Routes: r.routes, Providers: map[string]Provider{ProviderMock: r.mock},
		Clock: r.clock, Logger: qalog.New("qa-worker", "models", qalog.WithOutput(r.logs), qalog.WithLevel(zerolog.DebugLevel)),
		Budget: r.budget,
	}
	o.Ledger = EventedSink{Inner: r.ledger, Publisher: r.bus, Logger: o.Logger}
	for _, opt := range opts {
		opt(&o, r)
	}
	router, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	r.router = router
	return r
}

func (r *rig) ctx() context.Context {
	return WithScope(context.Background(), Scope{ProjectID: testProject, RunID: testRun, TicketRef: "FQA-1", PRRef: "pr-9"})
}

// judgeRoute maps qa-judge of the test project to the mock at $1 per 1k tokens
// in and $2 per 1k out.
func judgeRoute() Route {
	return Route{ProjectID: testProject, Logical: LogicalJudge, Provider: ProviderMock, Model: "mock-judge",
		PriceInMicrosPer1k: 1_000_000, PriceOutMicrosPer1k: 2_000_000}
}

func judgeRequest() common.ModelRequest {
	schema := judgeSchema
	return common.ModelRequest{
		Logical: LogicalJudge, System: "You judge.", RunID: testRun, Stage: common.StageS10,
		Messages:   []common.ModelMessage{{Role: "user", Content: "Did the login work?"}},
		JSONSchema: &schema,
	}
}

type obs struct {
	spans  *tracetest.InMemoryExporter
	reader *sdkmetric.ManualReader
}

// observe installs in-memory exporters for spans and metrics for one test.
func observe(t *testing.T) *obs {
	t.Helper()
	o := &obs{spans: tracetest.NewInMemoryExporter(), reader: sdkmetric.NewManualReader()}
	shutdown, err := otel.InitWith(context.Background(), otel.Options{
		ServiceName: "qa-worker", Getenv: func(k string) string {
			if k == otel.EnvTracesSampler {
				return "always_on"
			}
			return ""
		},
		SpanExporter: o.spans, MetricReader: o.reader,
	})
	if err != nil {
		t.Fatalf("otel init: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	return o
}

// counter returns the sum of the counter's data points whose labels include want.
func (o *obs) counter(t *testing.T, name string, want map[string]string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := o.reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	var sum int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			for _, dp := range m.Data.(metricdata.Sum[int64]).DataPoints {
				match := true
				for k, v := range want {
					if got, ok := dp.Attributes.Value(attribute.Key(k)); !ok || got.AsString() != v {
						match = false
					}
				}
				if match {
					sum += dp.Value
				}
			}
		}
	}
	return sum
}

func logWithProject(ctx context.Context, project, run string) context.Context {
	return qalog.WithReq(ctx, "req-1", "t1", project, run, "")
}

func readDir(dir string) ([]os.DirEntry, error) { return os.ReadDir(dir) }
