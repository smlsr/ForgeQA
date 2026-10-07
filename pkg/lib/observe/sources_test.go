package observe_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/observe"
)

func TestObserve_AC5_lokiAdapterReadsStreamsAndLabels(t *testing.T) {
	e := newEnv(t)
	var gotQuery, gotTenant string
	srv := jsonServer(t, func(r *http.Request) (int, any) {
		gotQuery, gotTenant = r.URL.Query().Get("query"), r.Header.Get("X-Scope-OrgID")
		return http.StatusOK, map[string]any{"status": "success", "data": map[string]any{"resultType": "streams", "result": []any{
			map[string]any{"stream": map[string]string{"app": "logger"}, "values": [][]string{
				{"1767225601000000000", "logs.retention.trimmed removed=1 req_id=" + testRun.ID},
				{"1767225602000000000", "unrelated req_id=" + testRun.ID},
			}},
		}}}
	})
	v := e.verifier(observe.Options{}, observe.NewLoki(observe.HTTPConfig{BaseURL: srv.URL, Headers: map[string]string{"X-Scope-OrgID": "t-default"}}))
	o := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindLog, Source: observe.SourceLoki, Query: `{app="logger"}`,
		Expect: observe.Expect{Fields: map[string]observe.FieldMatch{"removed": {Equals: "1"}, "app": {Regex: "^log"}}},
	})
	if !o.Matched || o.Observed != 1 {
		t.Fatalf("matched=%v observed=%v: %s %s", o.Matched, o.Observed, o.Hint, o.Detail)
	}
	if gotQuery != `{app="logger"}` || gotTenant != "t-default" {
		t.Fatalf("loki saw query %q tenant %q", gotQuery, gotTenant)
	}
}

func TestObserve_AC5_datadogAdapterLogsAndMetrics(t *testing.T) {
	e := newEnv(t)
	var keys []string
	srv := jsonServer(t, func(r *http.Request) (int, any) {
		keys = append(keys, r.Header.Get("DD-API-KEY"))
		switch r.URL.Path {
		case "/api/v2/logs/events/search":
			var body struct {
				Filter struct{ Query string }
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Filter.Query != "service:logger @removed:1" {
				return http.StatusBadRequest, map[string]any{"errors": []string{"bad query"}}
			}
			return http.StatusOK, map[string]any{"data": []any{map[string]any{"attributes": map[string]any{
				"timestamp": "2026-01-01T00:00:01Z", "message": "trimmed req_id=" + testRun.ID, "service": "logger",
				"attributes": map[string]any{"removed": 1, "nested": map[string]any{"k": "v"}},
			}}}}
		case "/api/v1/query":
			return http.StatusOK, map[string]any{"status": "ok", "series": []any{map[string]any{
				"expression": "p95:logger.latency{*}", "scope": "env:test",
				"pointlist": [][]any{{fakeEpochMs + 1000, 120.0}, {fakeEpochMs + 2000, nil}, {fakeEpochMs + 3000, 180.0}},
			}}}
		}
		return http.StatusNotFound, map[string]any{}
	})
	cfg := observe.HTTPConfig{BaseURL: srv.URL, Headers: map[string]string{"DD-API-KEY": "fake-dd-key-for-test"}}
	v := e.verifier(observe.Options{}, observe.NewDatadog(cfg))
	logs := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindLog, Source: observe.SourceDatadog, Query: "service:logger @removed:1",
		Expect: observe.Expect{Fields: map[string]observe.FieldMatch{"removed": {Equals: "1"}, "nested.k": {Equals: "v"}, "service": {Equals: "logger"}}},
	})
	if !logs.Matched {
		t.Fatalf("datadog logs: %s %s", logs.Hint, logs.Detail)
	}
	metric := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindMetric, Source: observe.SourceDatadog, Query: "p95:logger.latency{*}",
		Expect: observe.Expect{Value: &observe.ValueExpect{Op: "<=", V: 200}, Percentile: &observe.PercentileExpect{P: 50, Op: "==", V: 150}},
	})
	if !metric.Matched || metric.Observed != 180 {
		t.Fatalf("datadog metric matched=%v observed=%v: %s %s", metric.Matched, metric.Observed, metric.Hint, metric.Detail)
	}
	for _, k := range keys {
		if k != "fake-dd-key-for-test" {
			t.Fatalf("api key header = %q", k)
		}
	}
}

func TestObserve_AC5_httpAdaptersClassifyStatusCodes(t *testing.T) {
	cases := []struct {
		status int
		want   observe.Hint
	}{
		{http.StatusUnauthorized, observe.HintUnauthorized},
		{http.StatusForbidden, observe.HintUnauthorized},
		{http.StatusBadRequest, observe.HintRejected},
		{http.StatusServiceUnavailable, observe.HintUnreachable},
		{http.StatusTooManyRequests, observe.HintUnreachable},
	}
	for _, tc := range cases {
		e := newEnv(t)
		srv := jsonServer(t, func(*http.Request) (int, any) {
			return tc.status, map[string]any{"status": "error", "error": "Bearer abc.def.ghi leaked"}
		})
		v := e.verifier(observe.Options{}, observe.NewLoki(observe.HTTPConfig{BaseURL: srv.URL}))
		o := e.verifyOne(v, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "{a=\"b\"}", Expect: present()})
		if o.Matched || o.Hint != tc.want {
			t.Fatalf("status %d: hint %q, want %q (%s)", tc.status, o.Hint, tc.want, o.Detail)
		}
		if strings.Contains(o.Detail, "abc.def.ghi") {
			t.Fatalf("status %d: detail leaks a token: %s", tc.status, o.Detail)
		}
	}
}

func TestObserve_AC5_prometheusInstantQueriesStartAndEnd(t *testing.T) {
	e := newEnv(t)
	var times []string
	srv := jsonServer(t, func(r *http.Request) (int, any) {
		if r.URL.Path != "/api/v1/query" {
			return http.StatusNotFound, nil
		}
		times = append(times, r.URL.Query().Get("time"))
		val := "10"
		if len(times) == 2 {
			val = "13"
		}
		return http.StatusOK, map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": []any{
			map[string]any{"metric": map[string]string{"__name__": "jobs_total"}, "value": []any{float64(fakeEpochSec + len(times)), val}},
		}}}
	})
	v := e.verifier(observe.Options{}, observe.NewPrometheus(observe.HTTPConfig{BaseURL: srv.URL}, observe.PrometheusOptions{Instant: true}))
	v.Mark("a")
	e.clk.Advance(5 * time.Second)
	v.Mark("b")
	o := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindMetric, Source: observe.SourcePrometheus, Query: "jobs_total", Window: observe.Window{FromMark: "a", ToMark: "b"},
		Expect: observe.Expect{Count: &observe.CountExpect{Op: "==", N: 3}},
	})
	if !o.Matched || len(times) != 2 {
		t.Fatalf("matched=%v observed=%v times=%v: %s", o.Matched, o.Observed, times, o.Detail)
	}
}

func TestObserve_AC5_prometheusErrorAnswerIsRejected(t *testing.T) {
	e := newEnv(t)
	srv := jsonServer(t, func(*http.Request) (int, any) {
		return http.StatusOK, map[string]any{"status": "error", "errorType": "bad_data", "error": "parse error"}
	})
	v := e.verifier(observe.Options{}, observe.NewPrometheus(observe.HTTPConfig{BaseURL: srv.URL}, observe.PrometheusOptions{}))
	o := e.verifyOne(v, observe.Assertion{Kind: observe.KindMetric, Source: observe.SourcePrometheus, Query: "rate(", Expect: present()})
	if o.Hint != observe.HintRejected {
		t.Fatalf("hint = %q (%s)", o.Hint, o.Detail)
	}
	if c, _ := observe.ClassificationFor(o); c != "test_defect" {
		t.Fatalf("classification = %q", c)
	}
}

func TestObserve_AC5_fileAdapterReadsCollectedLogsInsideTheDirectory(t *testing.T) {
	e := newEnv(t)
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("app.log", "2026-01-01T00:00:05Z INFO retention trimmed removed=1 req_id=mark-1\n"+
		`{"time":"2025-12-31T23:00:00Z","msg":"retention trimmed","removed":9,"req_id":"mark-1"}`+"\n"+
		"2026-01-01T00:00:06Z INFO retention trimmed removed=1 req_id=other\n")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.log"), []byte("retention trimmed removed=1 req_id=mark-1 from-outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.log"), filepath.Join(dir, "link.log")); err != nil {
		t.Fatal(err)
	}
	v := e.verifier(observe.Options{Marker: "mark-1", Since: at(1)}, observe.NewFile(dir))
	o := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindLog, Source: observe.SourceFile, Query: "re:retention\\s+trimmed",
		Expect: observe.Expect{Count: &observe.CountExpect{Op: "==", N: 1}, Fields: map[string]observe.FieldMatch{"removed": {Equals: "1"}}},
	})
	if !o.Matched {
		t.Fatalf("file: %s %s (observed %v)", o.Hint, o.Detail, o.Observed)
	}
	if got := e.excerpt(o); strings.Contains(got, "from-outside") {
		t.Fatalf("a symlink out of the log directory was followed: %s", got)
	}
	fa := observe.NewFile(dir, "../*.log")
	if _, err := fa.Fetch(context.Background(), observe.Request{Query: "x"}); !errors.Is(err, observe.ErrRejected) {
		t.Fatalf("pattern escaping the directory: %v", err)
	}
	missing := observe.NewFile(filepath.Join(dir, "nope"))
	if _, err := missing.Fetch(context.Background(), observe.Request{Query: "x"}); !errors.Is(err, observe.ErrUnreachable) {
		t.Fatalf("missing directory: %v", err)
	}
}

func TestObserve_AC5_twowayStatReadsStatsQaAndScoreArtifacts(t *testing.T) {
	e := newEnv(t)
	artifacts := map[string]string{
		"STATS": `{"e2e_latency_ms": 820, "sessions": {"cid-1": {"telephony": {"rtp_rx": 1500}}}, "legs": [{"n": 2}]}`,
		"QA":    `{"intent_primary": "billing", "dead_air_time": "1.5", "escalated": true}`,
		"SCORE": `{"analysis": {"csat_score": {"score": 4.5}}}`,
	}
	open := func(_ context.Context, src string) ([]byte, error) {
		if a, ok := artifacts[src]; ok {
			return []byte(a), nil
		}
		return nil, errors.New("not found")
	}
	v := e.verifier(observe.Options{}, observe.NewTwoway(open))
	tw := func(q string, ex observe.Expect) observe.Observation {
		return e.verifyOne(v, observe.Assertion{Kind: observe.KindStat, Source: observe.SourceTwoway, Query: q, Expect: ex})
	}
	for _, c := range []struct {
		q  string
		ex observe.Expect
	}{
		{"STATS:e2e_latency_ms", observe.Expect{Value: &observe.ValueExpect{Op: "<", V: 1000}}},
		{"STATS:sessions.cid-1.telephony.rtp_rx", observe.Expect{Value: &observe.ValueExpect{Op: ">", V: 0}}},
		{"STATS:legs.0.n", observe.Expect{Value: &observe.ValueExpect{Op: "==", V: 2}}},
		{"QA:dead_air_time", observe.Expect{Value: &observe.ValueExpect{Op: "<=", V: 2}}},
		{"QA:escalated", observe.Expect{Value: &observe.ValueExpect{Op: "==", V: 1}}},
		{"SCORE:analysis.csat_score.score", observe.Expect{Value: &observe.ValueExpect{Op: ">=", V: 4}}},
	} {
		if o := tw(c.q, c.ex); !o.Matched {
			t.Fatalf("%s: %s %s (observed %v)", c.q, o.Hint, o.Detail, o.Observed)
		}
	}
	if o := tw("STATS:e2e_latency_ms", observe.Expect{Value: &observe.ValueExpect{Op: "<", V: 500}}); o.Matched || o.Hint != observe.HintUnmet || o.Observed != 820 {
		t.Fatalf("slow call: %+v", o)
	}
	if o := tw("STATS:no.such.path", present()); o.Hint != observe.HintMissing {
		t.Fatalf("missing path hint = %q", o.Hint)
	}
	if o := tw("QA:intent_primary", present()); o.Hint != observe.HintRejected {
		t.Fatalf("non-numeric hint = %q", o.Hint)
	}
	if o := tw("nonsense", present()); o.Hint != observe.HintRejected {
		t.Fatalf("malformed query hint = %q", o.Hint)
	}
	delete(artifacts, "SCORE")
	o := tw("SCORE:analysis.csat_score.score", present())
	if o.Hint != observe.HintUnreachable {
		t.Fatalf("missing artifact hint = %q (the bucket object never arrived: environment)", o.Hint)
	}
}

func TestObserve_AC5_otlpCaptureMetricsAndHandlerErrors(t *testing.T) {
	e := newEnv(t)
	capture := observe.NewOTLPCapture()
	h := capture.Handler()
	post := func(path, ct, body string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", ct)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	metrics := func(n int) string {
		return `{"resourceMetrics":[{"scopeMetrics":[{"metrics":[
		 {"name":"requests_total","sum":{"dataPoints":[{"timeUnixNano":"1767225601000000000","asInt":"` + string(rune('0'+n)) + `"}]}},
		 {"name":"queue_depth","gauge":{"dataPoints":[{"timeUnixNano":"1767225601000000000","asDouble":2.5}]}}]}]}]}`
	}
	if c := post("/v1/metrics", "application/json", metrics(1)); c != 200 {
		t.Fatalf("metrics export = %d", c)
	}
	if c := post("/v1/metrics", "application/json", strings.Replace(metrics(3), "1767225601", "1767225602", 1)); c != 200 {
		t.Fatalf("metrics export = %d", c)
	}
	if c := post("/v1/metrics", "application/x-protobuf", "x"); c != http.StatusUnsupportedMediaType {
		t.Fatalf("protobuf = %d, want 415", c)
	}
	if c := post("/v1/traces", "application/json", "{"); c != http.StatusBadRequest {
		t.Fatalf("malformed = %d, want 400", c)
	}
	if c := post("/v1/other", "application/json", "{}"); c != http.StatusNotFound {
		t.Fatalf("unknown path = %d", c)
	}
	v := e.verifier(observe.Options{}, observe.NewOTLP(capture))
	o := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindMetric, Source: observe.SourceOTLPCapture, Query: "requests_total",
		Expect: observe.Expect{Count: &observe.CountExpect{Op: "==", N: 2}},
	})
	if !o.Matched {
		t.Fatalf("otlp counter delta: %s %s observed %v", o.Hint, o.Detail, o.Observed)
	}
	gauge := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindMetric, Source: observe.SourceOTLPCapture, Query: "re:^queue_",
		Expect: observe.Expect{Value: &observe.ValueExpect{Op: "==", V: 2.5}},
	})
	if !gauge.Matched {
		t.Fatalf("otlp gauge: %s %s", gauge.Hint, gauge.Detail)
	}
	capture.Reset()
	if o := e.verifyOne(v, observe.Assertion{Kind: observe.KindMetric, Source: observe.SourceOTLPCapture, Query: "requests_total", Expect: present()}); o.Hint != observe.HintMissing {
		t.Fatalf("after reset hint = %q", o.Hint)
	}
}

func TestObserve_AC5_captureSplitsLinesAndFlushesTheTail(t *testing.T) {
	e := newEnv(t)
	c := observe.NewCapture(e.clk)
	_, _ = io.WriteString(c, "one\r\ntw")
	_, _ = io.WriteString(c, "o\nthree")
	if got := len(c.Lines()); got != 2 {
		t.Fatalf("lines before flush = %d, want 2", got)
	}
	c.Flush()
	lines := c.Lines()
	if len(lines) != 3 || lines[0].Text != "one" || lines[1].Text != "two" || lines[2].Text != "three" {
		t.Fatalf("lines = %+v", lines)
	}
	if _, err := observe.NewStdout(c).Fetch(context.Background(), observe.Request{Query: "re:("}); !errors.Is(err, observe.ErrRejected) {
		t.Fatalf("bad regex: %v", err)
	}
}

const fakeEpochMs = fakeEpochSec * 1000
