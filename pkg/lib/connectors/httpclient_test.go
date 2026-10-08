package connectors_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

const bearer = "Bearer s3cr3t-token-value-123"

func httpCtx(t *testing.T) (context.Context, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	lg := log.New("qa-worker", "connectors", log.WithOutput(buf), log.WithLevel(zerolog.DebugLevel))
	return log.WithCtx(context.Background(), lg), buf
}

func newReq(ctx context.Context, t *testing.T, method, url string, body io.Reader) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestConnectors_AC4_RetriesAfter429WithFakeClockAndKeepsSpanAndLogClean(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	shutdown, err := otel.InitWith(context.Background(), otel.Options{
		ServiceName:  "qa-worker",
		Getenv:       func(string) string { return "" },
		SpanExporter: spans,
		MetricReader: sdkmetric.NewManualReader(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	var hits atomic.Int32
	var sawAuth atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth.Store(r.Header.Get("Authorization"))
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, "fine")
	}))
	defer srv.Close()

	fake := clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))
	client := connectors.NewHTTPClient(connectors.HTTPOptions{Clock: fake})
	ctx, logs := httpCtx(t)
	req := newReq(ctx, t, http.MethodGet, srv.URL+"/rest/issue?token=query-secret-77", nil)
	req.Header.Set("Authorization", bearer)

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "fine" {
		t.Fatalf("response = %d %q", resp.StatusCode, body)
	}
	if hits.Load() != 2 {
		t.Errorf("server hits = %d, want 2 (one retry)", hits.Load())
	}
	if sleeps := fake.Sleeps(); len(sleeps) != 1 || sleeps[0] != time.Second {
		t.Errorf("clock sleeps = %v, want exactly [1s] from Retry-After", sleeps)
	}
	if sawAuth.Load() != bearer {
		t.Errorf("the retried request lost its Authorization header")
	}

	got := spans.GetSpans()
	if len(got) != 1 || got[0].Name != "connector.http" {
		t.Fatalf("spans = %+v, want one connector.http span", got)
	}
	allowed := map[string]bool{}
	for _, k := range otel.AllowedAttributes() {
		allowed[k] = true
	}
	attrs := map[string]string{}
	for _, kv := range got[0].Attributes {
		key := string(kv.Key)
		if !allowed[key] {
			t.Errorf("span attribute %q is not on the allow-list", key)
		}
		attrs[key] = kv.Value.Emit()
	}
	if attrs["module"] != "connectors" || attrs["http.route"] != strings.TrimPrefix(srv.URL, "http://") {
		t.Errorf("span attributes = %v", attrs)
	}
	if len(got[0].Attributes) > otel.MaxSpanAttributes {
		t.Errorf("span has %d attributes, budget is %d", len(got[0].Attributes), otel.MaxSpanAttributes)
	}
	for _, leak := range []string{"Authorization", "s3cr3t-token-value-123", "query-secret-77", "Bearer"} {
		if strings.Contains(logs.String(), leak) {
			t.Errorf("log leaks %q: %s", leak, logs.String())
		}
		for _, kv := range got[0].Attributes {
			if strings.Contains(kv.Value.Emit(), leak) {
				t.Errorf("span attribute %s leaks %q", kv.Key, leak)
			}
		}
	}
	if !strings.Contains(logs.String(), "connector_http_retry") || !strings.Contains(logs.String(), `"status":429`) {
		t.Errorf("log should record the retry: %s", logs.String())
	}
}

func fastClient(c clock.Clock, opts connectors.HTTPOptions) *connectors.HTTPClient {
	opts.Clock = c
	return connectors.NewHTTPClient(opts)
}

func TestConnectors_AC5_HTTPReturnsTheLastResponseWhenAttemptsRunOut(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, "still down")
	}))
	defer srv.Close()
	fake := clock.NewFake(time.Now())
	client := fastClient(fake, connectors.HTTPOptions{MaxAttempts: 3})
	ctx, _ := httpCtx(t)
	resp, err := client.Do(newReq(ctx, t, http.MethodGet, srv.URL, nil))
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 503 || string(b) != "still down" || hits.Load() != 3 || len(fake.Sleeps()) != 2 {
		t.Errorf("status %d body %q hits %d sleeps %v", resp.StatusCode, b, hits.Load(), fake.Sleeps())
	}
}

func TestConnectors_AC5_HTTPDoesNotRetryClientErrorsOr501(t *testing.T) {
	for _, code := range []int{400, 401, 404, 501} {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			w.WriteHeader(code)
		}))
		client := fastClient(clock.NewFake(time.Now()), connectors.HTTPOptions{})
		ctx, _ := httpCtx(t)
		resp, err := client.Do(newReq(ctx, t, http.MethodGet, srv.URL, nil))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		srv.Close()
		if resp.StatusCode != code || hits.Load() != 1 {
			t.Errorf("status %d: response %d after %d hits, want one hit", code, resp.StatusCode, hits.Load())
		}
	}
}

func TestConnectors_AC5_HTTPReplaysTheBodyOnRetry(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if len(bodies) < 3 {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	client := fastClient(clock.NewFake(time.Now()), connectors.HTTPOptions{})
	ctx, _ := httpCtx(t)
	resp, err := client.Do(newReq(ctx, t, http.MethodPost, srv.URL, strings.NewReader(`{"a":1}`)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if strings.Join(bodies, "|") != `{"a":1}|{"a":1}|{"a":1}` {
		t.Errorf("bodies seen = %q", bodies)
	}
}

func TestConnectors_AC5_HTTPTransportErrorRetriesThenFailsWithoutTheQueryString(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL + "/x?token=query-secret-77"
	srv.Close()
	fake := clock.NewFake(time.Now())
	client := fastClient(fake, connectors.HTTPOptions{MaxAttempts: 2})
	ctx, logs := httpCtx(t)
	_, err := client.Do(newReq(ctx, t, http.MethodGet, url, nil))
	if err == nil {
		t.Fatal("want an error from a closed server")
	}
	if strings.Contains(err.Error(), "query-secret-77") || strings.Contains(logs.String(), "query-secret-77") {
		t.Errorf("query string leaked: err=%v log=%s", err, logs.String())
	}
	if len(fake.Sleeps()) != 1 {
		t.Errorf("sleeps = %v, want one backoff between the two attempts", fake.Sleeps())
	}
}

func TestConnectors_AC5_HTTPRateLimitPerHost(t *testing.T) {
	srvA := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srvB.Close()
	fake := clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))
	client := fastClient(fake, connectors.HTTPOptions{RatePerSecond: 1, Burst: 2})
	ctx, _ := httpCtx(t)
	call := func(url string) {
		t.Helper()
		resp, err := client.Do(newReq(ctx, t, http.MethodGet, url, nil))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	call(srvA.URL)
	call(srvA.URL)
	if len(fake.Sleeps()) != 0 {
		t.Fatalf("the burst of 2 must not wait, sleeps = %v", fake.Sleeps())
	}
	call(srvB.URL)
	if len(fake.Sleeps()) != 0 {
		t.Fatalf("a second host has its own bucket, sleeps = %v", fake.Sleeps())
	}
	call(srvA.URL)
	call(srvA.URL)
	if got := fake.Sleeps(); len(got) != 2 || got[0] != time.Second || got[1] != time.Second {
		t.Errorf("sleeps = %v, want two 1s waits for the third and fourth call to host A", got)
	}
}

func TestConnectors_AC5_HTTPRateLimitCanBeTurnedOff(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	fake := clock.NewFake(time.Now())
	client := fastClient(fake, connectors.HTTPOptions{RatePerSecond: -1, Burst: 1})
	ctx, _ := httpCtx(t)
	for range 5 {
		resp, err := client.Do(newReq(ctx, t, http.MethodGet, srv.URL, nil))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if len(fake.Sleeps()) != 0 {
		t.Errorf("sleeps = %v, want none", fake.Sleeps())
	}
}

func TestConnectors_AC5_HTTPHonoursContextAndTimeout(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)
	client := connectors.NewHTTPClient(connectors.HTTPOptions{Timeout: 50 * time.Millisecond, MaxAttempts: 1})
	ctx, _ := httpCtx(t)
	if _, err := client.Do(newReq(ctx, t, http.MethodGet, srv.URL, nil)); err == nil {
		t.Error("a hung server must hit the per-attempt timeout")
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := client.Do(newReq(cctx, t, http.MethodGet, srv.URL, nil)); err == nil {
		t.Error("a cancelled context must fail the call")
	}
}
