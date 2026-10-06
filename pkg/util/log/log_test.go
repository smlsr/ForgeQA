package log

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

func decode(t *testing.T, line string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatalf("not JSON: %q: %v", line, err)
	}
	return m
}

func lines(buf *bytes.Buffer) []string {
	return strings.Split(strings.TrimSpace(buf.String()), "\n")
}

func TestLog_AC1_RequestFieldsOnEveryLine(t *testing.T) {
	var buf bytes.Buffer
	l := New("qa-api", "http", WithOutput(&buf))
	ctx := WithReq(WithCtx(context.Background(), l), "r1", "t1", "p1", "", "")

	zl := FromCtx(ctx)
	zl.Info().Msg("x")
	zl.Warn().Msg("y")

	for _, line := range lines(&buf) {
		m := decode(t, line)
		want := map[string]string{"service": "qa-api", "module": "http", "req_id": "r1", "tenant_id": "t1", "project_id": "p1"}
		for k, v := range want {
			if m[k] != v {
				t.Errorf("%s = %v, want %q in %s", k, m[k], v, line)
			}
		}
		for _, k := range []string{"stage", "run_id"} {
			if _, present := m[k]; present {
				t.Errorf("empty %s must not be logged: %s", k, line)
			}
		}
	}
	if got := decode(t, lines(&buf)[0])["message"]; got != "x" {
		t.Errorf("message = %v", got)
	}
}

func TestLog_AC2_BearerAndPANAreMasked(t *testing.T) {
	var buf bytes.Buffer
	l := New("qa-api", "http", WithOutput(&buf))
	l.Info().
		Str("authorization", "Bearer eyJabc.def.ghi").
		Msg("charge card 4111111111111111 now")

	out := buf.String()
	if !strings.Contains(out, "Bearer ***") {
		t.Errorf("want 'Bearer ***' in %s", out)
	}
	if !strings.Contains(out, "************1111") {
		t.Errorf("want '************1111' in %s", out)
	}
	leak := regexp.MustCompile(`eyJabc\.def\.ghi|4111111111111111|Bearer eyJ`)
	if leak.MatchString(out) {
		t.Errorf("original value leaked: %s", out)
	}
	redact.Test_NoLeak(t, out, "eyJabc.def.ghi")
}

func TestLog_AC2_NestedAndSensitiveKeysAndRegisteredSecrets(t *testing.T) {
	redact.ResetSecrets()
	t.Cleanup(redact.ResetSecrets)
	redact.RegisterSecret("s3cr3t-value-123")

	var buf bytes.Buffer
	l := New("svc", "mod", WithOutput(&buf))
	l.Info().
		Str("password", "hunter22").
		Str("X-Api-Key", "abcd1234").
		Str("note", "key is s3cr3t-value-123 ok").
		Int("n", 7).
		Dict("req", zerolog.Dict().Str("token", "t0k3n-xyz").Str("ok", "fine")).
		Interface("body", map[string]any{"secret": "shh-shh", "list": []any{"Bearer abc.def"}}).
		Msg("hello a@b.example")
	out := buf.String()
	redact.Test_NoLeak(t, out, "hunter22", "abcd1234", "s3cr3t-value-123", "t0k3n-xyz", "shh-shh", "a@b.example")
	m := decode(t, out)
	if m["password"] != "***" || m["n"] != float64(7) {
		t.Errorf("fields: %s", out)
	}
	if req := m["req"].(map[string]any); req["token"] != "***" || req["ok"] != "fine" {
		t.Errorf("nested dict: %s", out)
	}
}

func TestLog_WriterPreservesFieldOrderAndNumbers(t *testing.T) {
	var buf bytes.Buffer
	w := NewRedactingWriter(&buf)
	in := `{"b":1,"a":"<x>","c":12345678901234567890,"d":null,"e":[1,2]}` + "\n"
	n, err := w.Write([]byte(in))
	if err != nil || n != len(in) {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if buf.String() != in {
		t.Errorf("got %q want %q", buf.String(), in)
	}
}

func TestLog_WriterNonJSONFallsBackToStringRedaction(t *testing.T) {
	cases := []string{
		"plain text Bearer abc.def 4111111111111111\n",
		"[1,2,3]\n",
		"{broken json Bearer zzz\n",
		`{"a":1} trailing Bearer zzz` + "\n",
		`{"a":1}{"b":2}` + "\n",
		"{1:2}\n",
		`{"a":}` + "\n",
	}
	for _, in := range cases {
		var buf bytes.Buffer
		if _, err := NewRedactingWriter(&buf).Write([]byte(in)); err != nil {
			t.Fatal(err)
		}
		redact.Test_NoLeak(t, buf.String())
		if !strings.HasSuffix(buf.String(), "\n") {
			t.Errorf("newline lost for %q: %q", in, buf.String())
		}
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestLog_WriterPropagatesErrors(t *testing.T) {
	n, err := NewRedactingWriter(failWriter{}).Write([]byte(`{"a":1}`))
	if err == nil || n != 0 {
		t.Fatalf("Write = %d, %v", n, err)
	}
}

func TestLog_WriterIsSafeForConcurrentUse(t *testing.T) {
	var buf bytes.Buffer
	l := New("svc", "mod", WithOutput(&buf))
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				l.Info().Str("authorization", "Bearer abcdef").Msg("c")
			}
		}()
	}
	wg.Wait()
	for _, line := range lines(&buf) {
		decode(t, line)
	}
}

func TestLog_LevelFromEnv(t *testing.T) {
	cases := map[string]zerolog.Level{
		"":         zerolog.InfoLevel,
		"debug":    zerolog.DebugLevel,
		" WARN ":   zerolog.WarnLevel,
		"nonsense": zerolog.InfoLevel,
		"error":    zerolog.ErrorLevel,
	}
	for in, want := range cases {
		t.Setenv(EnvLevel, in)
		if got := LevelFromEnv(); got != want {
			t.Errorf("LOG_LEVEL=%q -> %v, want %v", in, got, want)
		}
	}
}

func TestLog_NewHonoursLevelAndOverride(t *testing.T) {
	t.Setenv(EnvLevel, "warn")
	var buf bytes.Buffer
	l := New("s", "m", WithOutput(&buf))
	l.Info().Msg("dropped")
	l.Warn().Msg("kept")
	if got := lines(&buf); len(got) != 1 || !strings.Contains(got[0], "kept") {
		t.Fatalf("lines = %v", got)
	}
	buf.Reset()
	l = New("s", "m", WithOutput(&buf), WithLevel(zerolog.DebugLevel))
	l.Debug().Msg("seen")
	if !strings.Contains(buf.String(), "seen") {
		t.Fatal("WithLevel must override LOG_LEVEL")
	}
}

func TestLog_NewWritesToStdoutByDefault(t *testing.T) {
	l := New("s", "m")
	l.Debug().Msg("nothing is asserted, only that the default sink works")
}

func TestLog_FromCtxWithoutLogger(t *testing.T) {
	zl := FromCtx(context.Background())
	var buf bytes.Buffer
	zl = zl.Output(&buf)
	zl.Info().Msg("m")
	if buf.Len() == 0 {
		t.Fatal("default logger must be usable")
	}
	if f := ReqFields(context.Background()); f != (Fields{}) {
		t.Fatalf("fields = %+v", f)
	}
}

func TestLog_WithReqMergesWithoutDuplicates(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithCtx(context.Background(), New("s", "m", WithOutput(&buf)))
	ctx = WithReq(ctx, "r1", "", "", "", "")
	ctx = WithReq(ctx, "r1", "t1", "p1", "run1", "plan")
	ctx = WithReq(ctx, "", "", "", "", "")
	l := FromCtx(ctx)
	l.Info().Msg("x")
	line := buf.String()
	for _, k := range []string{"req_id", "tenant_id", "project_id", "run_id", "stage"} {
		if strings.Count(line, `"`+k+`"`) != 1 {
			t.Errorf("%s must appear exactly once: %s", k, line)
		}
	}
	m := decode(t, line)
	if m["stage"] != "plan" || m["run_id"] != "run1" {
		t.Errorf("line = %s", line)
	}
	if f := ReqFields(ctx); f.ReqID != "r1" || f.TenantID != "t1" || f.Stage != "plan" {
		t.Errorf("ReqFields = %+v", f)
	}
}

func TestLog_WithCtxKeepsRequestFields(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithReq(context.Background(), "r9", "t9", "", "", "")
	ctx = WithCtx(ctx, New("svc", "mod", WithOutput(&buf)))
	l := FromCtx(ctx)
	l.Info().Msg("x")
	m := decode(t, buf.String())
	if m["service"] != "svc" || m["req_id"] != "r9" || m["tenant_id"] != "t9" {
		t.Fatalf("line = %s", buf.String())
	}
}

func newRouter(l zerolog.Logger, h http.HandlerFunc) http.Handler {
	r := chi.NewRouter()
	r.Use(RequestLogger(l))
	r.Get("/things", h)
	return r
}

func TestLog_RequestLoggerWritesOneAccessLine(t *testing.T) {
	var buf bytes.Buffer
	l := New("qa-api", "http", WithOutput(&buf))
	var seen string
	h := newRouter(l, func(w http.ResponseWriter, r *http.Request) {
		ctx := WithReq(r.Context(), "", "t1", "p1", "", "")
		seen = ReqFields(ctx).ReqID
		zl := FromCtx(ctx)
		zl.Info().Msg("inside")
		_, _ = w.Write([]byte("hello"))
	})
	req := httptest.NewRequest(http.MethodGet, "/things?token=abc123", nil)
	req.Header.Set(HeaderRequestID, "req-42")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Header().Get(HeaderRequestID) != "req-42" || seen != "req-42" {
		t.Fatalf("request id header=%q ctx=%q", rec.Header().Get(HeaderRequestID), seen)
	}
	got := lines(&buf)
	if len(got) != 2 {
		t.Fatalf("lines = %v", got)
	}
	inside, access := decode(t, got[0]), decode(t, got[1])
	if inside["tenant_id"] != "t1" || inside["req_id"] != "req-42" {
		t.Errorf("inside line = %v", inside)
	}
	if access["message"] != "request" || access["method"] != "GET" || access["path"] != "/things" ||
		access["status"] != float64(200) || access["bytes"] != float64(5) || access["req_id"] != "req-42" ||
		access["level"] != "info" {
		t.Errorf("access line = %v", access)
	}
	if _, ok := access["duration_ms"]; !ok {
		t.Error("duration_ms missing")
	}
	if strings.Contains(buf.String(), "abc123") {
		t.Error("query string leaked into the log")
	}
}

func TestLog_RequestLoggerGeneratesIDAndLogsServerErrors(t *testing.T) {
	var buf bytes.Buffer
	l := New("qa-api", "http", WithOutput(&buf))
	h := newRouter(l, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	for _, bad := range []string{"", "has space", strings.Repeat("a", 65), "semi;colon"} {
		buf.Reset()
		req := httptest.NewRequest(http.MethodGet, "/things", nil)
		if bad != "" {
			req.Header.Set(HeaderRequestID, bad)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		id := rec.Header().Get(HeaderRequestID)
		if id == bad || len(id) != 26 {
			t.Errorf("bad id %q -> %q, want a fresh ULID", bad, id)
		}
		m := decode(t, lines(&buf)[0])
		if m["level"] != "error" || m["status"] != float64(502) || m["req_id"] != id {
			t.Errorf("line = %v", m)
		}
	}
}

func TestLog_RequestLoggerDefaultsStatusToOK(t *testing.T) {
	var buf bytes.Buffer
	h := newRouter(New("s", "m", WithOutput(&buf)), func(http.ResponseWriter, *http.Request) {})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/things", nil))
	if m := decode(t, lines(&buf)[0]); m["status"] != float64(200) {
		t.Fatalf("line = %v", m)
	}
}
