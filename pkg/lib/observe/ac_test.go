package observe_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/observe"
)

const retentionLine = "logs.retention.trimmed tenant_id=t-default removed=1 req_id=req-abc"

func TestObserve_AC1_stdoutLogMatchesFieldsAndStoresExcerpt(t *testing.T) {
	e := newEnv(t)
	capture := observe.NewCapture(e.clk)
	v := e.verifier(observe.Options{Marker: "req-abc"}, observe.NewStdout(capture))

	_, _ = capture.Write([]byte("logs.retention.trimmed tenant_id=t-default removed=7 req_id=req-abc\n"))
	e.clk.Advance(time.Second)
	v.Mark("before")
	e.clk.Advance(time.Second)
	_, _ = capture.Write([]byte("starting retention job\n" + retentionLine + "\n"))
	_, _ = capture.Write([]byte("logs.retention.trimmed tenant_id=t-default removed=1 req_id=someone-else\n"))
	e.clk.Advance(time.Second)
	v.Mark("after")

	o := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindLog, Source: observe.SourceStdout, Query: "logs.retention.trimmed",
		Window: observe.Window{FromMark: "before", ToMark: "after"},
		Expect: observe.Expect{Fields: map[string]observe.FieldMatch{"removed": {Equals: "1"}}},
		ACID:   "AC-1", CaseID: "case-1",
	})
	if !o.Matched {
		t.Fatalf("matched=false: hint %q detail %q", o.Hint, o.Detail)
	}
	if o.Observed != 1 {
		t.Fatalf("observed %v, want 1 (the removed=7 line is before the window, the other req_id is not ours)", o.Observed)
	}
	if got := e.excerpt(o); !strings.Contains(got, retentionLine) || strings.Contains(got, "removed=7") || strings.Contains(got, "someone-else") {
		t.Fatalf("excerpt = %q, want exactly our retention line", got)
	}
	rows := e.store.Rows()
	if len(rows) != 1 {
		t.Fatalf("store has %d rows, want 1", len(rows))
	}
	r := rows[0]
	if r.ID != o.ID || r.RunID != testRun.ID || !r.Matched || r.Kind != "log" || r.Source != "stdout" || r.CaseID != "case-1" || r.ExcerptKey != o.ExcerptKey || r.ExcerptKey == "" {
		t.Fatalf("qa_observations row = %+v, observation = %+v", r, o)
	}
	tr := observe.TestResult(o)
	if tr.Status != common.TestStatusPass || len(tr.Evidence) != 1 || tr.Evidence[0] != o.ExcerptKey {
		t.Fatalf("test result = %+v", tr)
	}
}

func promMatrix(values ...[]any) map[string]any {
	series := []map[string]any{}
	if len(values) > 0 {
		series = append(series, map[string]any{"metric": map[string]string{"__name__": "logger_retention_removed_total", "job": "logger"}, "values": values})
	}
	return map[string]any{"status": "success", "data": map[string]any{"resultType": "matrix", "result": series}}
}

func TestObserve_AC2_prometheusCounterDelta(t *testing.T) {
	cases := []struct {
		name         string
		values       [][]any
		wantMatched  bool
		wantObserved float64
	}{
		{"counter increased by one", [][]any{{float64(fakeEpochSec), "41"}, {float64(fakeEpochSec + 1), "42"}}, true, 1},
		{"counter did not move", [][]any{{float64(fakeEpochSec), "42"}, {float64(fakeEpochSec + 1), "42"}}, false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			srv := jsonServer(t, func(r *http.Request) (int, any) {
				if r.URL.Path != "/api/v1/query_range" || r.URL.Query().Get("query") != "logger_retention_removed_total" {
					return http.StatusBadRequest, map[string]any{"status": "error", "errorType": "bad_data", "error": "unexpected " + r.URL.String()}
				}
				return http.StatusOK, promMatrix(tc.values...)
			})
			v := e.verifier(observe.Options{}, observe.NewPrometheus(observe.HTTPConfig{BaseURL: srv.URL}, observe.PrometheusOptions{}))
			v.Mark("before")
			e.clk.Advance(time.Second)
			v.Mark("after")
			o := e.verifyOne(v, observe.Assertion{
				Kind: observe.KindMetric, Source: observe.SourcePrometheus, Query: "logger_retention_removed_total",
				Window: observe.Window{FromMark: "before", ToMark: "after"},
				Expect: observe.Expect{Count: &observe.CountExpect{Op: ">=", N: 1}}, ACID: "AC-2",
			})
			if o.Matched != tc.wantMatched || o.Observed != tc.wantObserved {
				t.Fatalf("matched=%v observed=%v, want matched=%v observed=%v (hint %q: %s)", o.Matched, o.Observed, tc.wantMatched, tc.wantObserved, o.Hint, o.Detail)
			}
			if !tc.wantMatched && o.Hint != observe.HintUnmet {
				t.Fatalf("hint = %q, want %q", o.Hint, observe.HintUnmet)
			}
			if !strings.Contains(e.excerpt(o), `"value": 42`) {
				t.Fatalf("excerpt lacks the samples: %s", e.excerpt(o))
			}
		})
	}
}

func TestObserve_AC3_lokiConnectionRefusedIsEnvironment(t *testing.T) {
	e := newEnv(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	v := e.verifier(observe.Options{PollTimeout: time.Minute}, observe.NewLoki(observe.HTTPConfig{BaseURL: url}))
	o := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindLog, Source: observe.SourceLoki, Query: `{app="logger"} |= "retention"`, Expect: present(), ACID: "AC-3",
	})
	if o.Matched {
		t.Fatalf("matched=true against a closed port")
	}
	if o.Hint != observe.HintUnreachable {
		t.Fatalf("hint = %q, want environment_unreachable (detail %q)", o.Hint, o.Detail)
	}
	if o.Attempts != 1 {
		t.Fatalf("attempts = %d, an unreachable source must not be polled", o.Attempts)
	}
	if c, ok := observe.ClassificationFor(o); !ok || c != common.ClassEnvironment {
		t.Fatalf("classification = %q, %v, want environment", c, ok)
	}
	if tr := observe.TestResult(o); tr.Status != common.TestStatusError || !strings.HasPrefix(tr.Attempts[0].Error, "environment_unreachable") {
		t.Fatalf("test result = %+v", tr)
	}
	if rows := e.store.Rows(); len(rows) != 1 || rows[0].Matched {
		t.Fatalf("rows = %+v, want one unmatched row", rows)
	}
}

const otlpTraces = `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"go-service"}}]},
"scopeSpans":[{"spans":[
 {"name":"ingest.envelope","startTimeUnixNano":"1767225600500000000","endTimeUnixNano":"1767225600600000000",
  "status":{"code":1},
  "attributes":[{"key":"forge_qa.run","value":{"stringValue":"01RUNOBSERVE000000000000000"}},
                {"key":"http.status_code","value":{"intValue":"202"}},
                {"key":"authorization","value":{"stringValue":"fake-credential-for-test"}}]},
 {"name":"ingest.envelope","startTimeUnixNano":"1767225600700000000","status":{"code":2},
  "attributes":[{"key":"forge_qa.run","value":{"stringValue":"01RUNOBSERVE000000000000000"}}]}
]}]}]}`

func TestObserve_AC4_otlpSpanMatchesAndForbiddenAttributeRejected(t *testing.T) {
	e := newEnv(t)
	capture := observe.NewOTLPCapture()
	srv := httptest.NewServer(capture.Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/v1/traces", "application/json", strings.NewReader(otlpTraces))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("export spans: %v %v", err, resp)
	}
	resp.Body.Close()

	v := e.verifier(observe.Options{}, observe.NewOTLP(capture))
	ok := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindTrace, Source: observe.SourceOTLPCapture, Query: "ingest.envelope",
		Expect: observe.Expect{Fields: map[string]observe.FieldMatch{"status": {Equals: "ok"}, "http.status_code": {Equals: "202"}}}, ACID: "AC-4",
	})
	if !ok.Matched || ok.Observed != 1 {
		t.Fatalf("span assertion: matched=%v observed=%v hint=%q detail=%q", ok.Matched, ok.Observed, ok.Hint, ok.Detail)
	}
	body := e.excerpt(ok)
	if !strings.Contains(body, "ingest.envelope") || !strings.Contains(body, "[REDACTED]") || strings.Contains(body, "fake-credential-for-test") {
		t.Fatalf("excerpt must show the span and hide the authorization value: %s", body)
	}

	bad := observe.Assertion{
		Kind: observe.KindTrace, Source: observe.SourceOTLPCapture, Query: "ingest.envelope",
		Expect: observe.Expect{Fields: map[string]observe.FieldMatch{"authorization": {Present: true}}},
	}
	if err := observe.Validate(bad); !errors.Is(err, observe.ErrForbiddenAttribute) || !errors.Is(err, observe.ErrInvalidAssertion) {
		t.Fatalf("Validate = %v, want ErrForbiddenAttribute", err)
	}
	rejected := e.verifyOne(v, bad)
	if rejected.Matched || rejected.Hint != observe.HintInvalid || !strings.Contains(rejected.Detail, "authorization") {
		t.Fatalf("rejected = %+v", rejected)
	}
	if rejected.ExcerptKey != "" {
		t.Fatalf("a rejected assertion must not store evidence")
	}
	if c, _ := observe.ClassificationFor(rejected); c != common.ClassTestDefect {
		t.Fatalf("classification = %q, want test_defect", c)
	}
}
