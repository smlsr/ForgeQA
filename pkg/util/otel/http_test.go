package otel

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	colmetricpb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/grpc"
)

func router(module string) http.Handler {
	r := chi.NewRouter()
	r.Use(HTTPMiddleware(module))
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/v1/runs/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/boom", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	return r
}

func get(h http.Handler, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestOtel_HTTPMiddlewareUsesRouteTemplate(t *testing.T) {
	h := newHarness(t, map[string]string{EnvTraceModules: "api"})
	rt := router("api")
	get(rt, "/v1/runs/01HZZZZZZZZZZZZZZZZZZZZZZZ?token=abc", nil)
	get(rt, "/no/such/thing", nil)
	get(rt, "/boom", nil)

	spans := h.spans.GetSpans()
	if len(spans) != 3 {
		t.Fatalf("exported %d spans, want 3", len(spans))
	}
	routes := []string{}
	for _, sp := range spans {
		if sp.Name != "http.server" {
			t.Errorf("span name = %q, want http.server", sp.Name)
		}
		routes = append(routes, spanAttrs(sp)[AttrHTTPRoute])
	}
	if got := strings.Join(routes, " "); got != "/v1/runs/{id} unmatched /boom" {
		t.Errorf("routes = %q, want template, unmatched and /boom", got)
	}
	if spans[2].Status.Code != codes.Error || spanAttrs(spans[2])[AttrErrorCode] != "http_502" {
		t.Errorf("a 5xx must mark the span as failed, got %+v %v", spans[2].Status, spanAttrs(spans[2]))
	}
	if strings.Contains(h.spansDump(), "01HZZZ") || strings.Contains(h.spansDump(), "token") {
		t.Errorf("raw path or query reached a span: %s", h.spansDump())
	}

	m, ok := h.metric(t, "forgeqa_http_requests_total")
	if !ok {
		t.Fatal("forgeqa_http_requests_total not recorded")
	}
	if n := len(m.Data.(metricdata.Sum[int64]).DataPoints); n != 3 {
		t.Errorf("request counter has %d series, want 3", n)
	}
	if _, ok := h.metric(t, "forgeqa_http_request_ms"); !ok {
		t.Error("forgeqa_http_request_ms not recorded")
	}
}

func TestOtel_HTTPMiddlewareGatedModuleStillCountsRequests(t *testing.T) {
	h := newHarness(t, map[string]string{EnvTraceModules: "worker"})
	get(router("api"), "/healthz", nil)
	if n := len(h.spans.GetSpans()); n != 0 {
		t.Fatalf("exported %d spans for a gated module", n)
	}
	if _, ok := h.metric(t, "forgeqa_http_requests_total"); !ok {
		t.Fatal("requests must still be counted")
	}
}

func TestOtel_HTTPMiddlewareContinuesTraceparent(t *testing.T) {
	h := newHarness(t, map[string]string{})
	get(router("api"), "/healthz", map[string]string{"traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"})
	spans := h.spans.GetSpans()
	if len(spans) != 1 || spans[0].SpanContext.TraceID().String() != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("span did not continue the incoming trace: %+v", spans)
	}
	if spans[0].Parent.SpanID().String() != "00f067aa0ba902b7" {
		t.Errorf("parent span id = %s", spans[0].Parent.SpanID())
	}
}

func TestOtel_HTTPMiddlewareEachRequestHasItsOwnBudget(t *testing.T) {
	h := newHarness(t, map[string]string{})
	rt := router("api")
	for i := 0; i < 5; i++ {
		get(rt, "/healthz", nil)
	}
	if n := len(h.spans.GetSpans()); n != 5 {
		t.Fatalf("exported %d spans for 5 requests, want 5", n)
	}
}

type metricsSink struct {
	colmetricpb.UnimplementedMetricsServiceServer
}

func (metricsSink) Export(context.Context, *colmetricpb.ExportMetricsServiceRequest) (*colmetricpb.ExportMetricsServiceResponse, error) {
	return &colmetricpb.ExportMetricsServiceResponse{}, nil
}

type collector struct {
	coltracepb.UnimplementedTraceServiceServer
	mu  sync.Mutex
	req []*coltracepb.ExportTraceServiceRequest
}

func (c *collector) Export(_ context.Context, r *coltracepb.ExportTraceServiceRequest) (*coltracepb.ExportTraceServiceResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.req = append(c.req, r)
	return &coltracepb.ExportTraceServiceResponse{}, nil
}

func (c *collector) snapshot() []*coltracepb.ExportTraceServiceRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*coltracepb.ExportTraceServiceRequest(nil), c.req...)
}

// TestOtel_AC1_HealthzSpanReachesCollector runs the real OTLP gRPC exporter
// against an in-process OTLP receiver, the same wire path as the compose
// collector, and checks what the collector would print.
func TestOtel_AC1_HealthzSpanReachesCollector(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen on loopback: %v", err)
	}
	col := &collector{}
	srv := grpc.NewServer()
	coltracepb.RegisterTraceServiceServer(srv, col)
	colmetricpb.RegisterMetricsServiceServer(srv, metricsSink{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	shutdown, err := initOTLP(t, lis.Addr().String())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if rec := get(router("api"), "/healthz", nil); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown (flush): %v", err)
	}

	var spans int
	for _, req := range col.snapshot() {
		for _, rs := range req.GetResourceSpans() {
			svc := ""
			for _, kv := range rs.GetResource().GetAttributes() {
				if kv.GetKey() == "service.name" {
					svc = kv.GetValue().GetStringValue()
				}
			}
			if svc != "qa-api" {
				t.Errorf("resource service.name = %q, want qa-api", svc)
			}
			for _, ss := range rs.GetScopeSpans() {
				for _, sp := range ss.GetSpans() {
					spans++
					route := ""
					for _, kv := range sp.GetAttributes() {
						if kv.GetKey() == AttrHTTPRoute {
							route = kv.GetValue().GetStringValue()
						}
					}
					if sp.GetName() != "http.server" || route != "/healthz" {
						t.Errorf("span %q route %q, want http.server /healthz", sp.GetName(), route)
					}
				}
			}
		}
	}
	if spans != 1 {
		t.Fatalf("collector received %d spans, want exactly 1", spans)
	}
}
