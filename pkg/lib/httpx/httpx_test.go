package httpx_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// debugLogged runs fn with a request whose logger writes debug lines to the returned buffer.
func debugLogged(method, target, body string) (*http.Request, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	l := log.New("qa-api", "http", log.WithOutput(buf), log.WithLevel(zerolog.DebugLevel))
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	ctx := log.WithReq(log.WithCtx(req.Context(), l), "req-1", "", "", "", "")
	return req.WithContext(ctx), buf
}

type newProject struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	TenantID  string `json:"tenant_id"`
	TenantID2 string `json:"tenantId"`
	ProjectID string `json:"projectId"`
	ProjectSn string `json:"project_id"`
}

func TestHTTPX_AC4_DecodeJSONIgnoresTenantAndProjectKeys(t *testing.T) {
	req, logs := debugLogged("POST", "/v1/projects", `{"key":"X","name":"Y","tenant_id":"t2","projectId":"p-other"}`)
	var got newProject
	if err := httpx.DecodeJSON(req, &got, 1<<10); err != nil {
		t.Fatal(err)
	}
	if got != (newProject{Key: "X", Name: "Y"}) {
		t.Fatalf("decoded %+v: tenant or project values came from the body", got)
	}

	var line map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &line); err != nil {
		t.Fatalf("log %q: %v", logs.String(), err)
	}
	if line["message"] != "ignored_body_tenant_fields" || line["level"] != "debug" || line["req_id"] != "req-1" {
		t.Errorf("log line = %v", line)
	}
	if !reflect.DeepEqual(line["keys"], []any{"projectId", "tenant_id"}) {
		t.Errorf("keys = %v, want [projectId tenant_id]", line["keys"])
	}
	if strings.Contains(logs.String(), "t2") || strings.Contains(logs.String(), "p-other") {
		t.Errorf("the log carries the ignored values: %s", logs.String())
	}
}

func TestHTTPX_DecodeJSONNoTenantKeysLogsNothing(t *testing.T) {
	req, logs := debugLogged("POST", "/x", `{"key":"X"}`)
	var got newProject
	if err := httpx.DecodeJSON(req, &got, 1<<10); err != nil || got.Key != "X" {
		t.Fatalf("%+v %v", got, err)
	}
	if logs.Len() != 0 {
		t.Errorf("unexpected log: %s", logs.String())
	}
}

func TestHTTPX_DecodeJSONStrictRejectsUnknownFieldsButNotTenantKeys(t *testing.T) {
	type body struct {
		Name string `json:"name"`
	}
	req, _ := debugLogged("POST", "/x", `{"name":"a","tenant_id":"t2","project_id":"p","subTenantId":"s"}`)
	var ok body
	if err := httpx.DecodeJSON(req, &ok, 1<<10, httpx.Strict()); err != nil || ok.Name != "a" {
		t.Fatalf("tenant keys must not count as unknown: %+v %v", ok, err)
	}
	req, _ = debugLogged("POST", "/x", `{"name":"a","surprise":1}`)
	err := httpx.DecodeJSON(req, &ok, 1<<10, httpx.Strict())
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusBadRequest || he.Code != "bad_request" {
		t.Fatalf("unknown field: %v", err)
	}
	req, _ = debugLogged("POST", "/x", `{"name":"a","surprise":1}`)
	if err := httpx.DecodeJSON(req, &ok, 1<<10); err != nil {
		t.Errorf("a lenient decode rejected an unknown field: %v", err)
	}
}

func TestHTTPX_DecodeJSONRejectsBadBodies(t *testing.T) {
	cases := map[string]struct {
		body   string
		max    int64
		status int
		code   string
	}{
		"empty":         {"", 100, 400, "bad_request"},
		"whitespace":    {"  \n", 100, 400, "bad_request"},
		"malformed":     {`{"a":`, 100, 400, "bad_request"},
		"trailing data": {`{"name":"a"} {"name":"b"}`, 100, 400, "bad_request"},
		"wrong type":    {`{"name":5}`, 100, 400, "bad_request"},
		"too large":     {`{"name":"` + strings.Repeat("a", 200) + `"}`, 100, 413, "payload_too_large"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req, _ := debugLogged("POST", "/x", tc.body)
			var v struct {
				Name string `json:"name"`
			}
			err := httpx.DecodeJSON(req, &v, tc.max)
			var he *httpx.Error
			if !errors.As(err, &he) || he.Status != tc.status || he.Code != tc.code {
				t.Fatalf("got %v, want %d %s", err, tc.status, tc.code)
			}
		})
	}
}

func TestHTTPX_DecodeJSONKeepsNumbersAndNonObjectBodies(t *testing.T) {
	req, _ := debugLogged("POST", "/x", `{"big":12345678901234567890,"tenant_id":"t"}`)
	var v struct {
		Big json.Number `json:"big"`
	}
	if err := httpx.DecodeJSON(req, &v, 1<<10); err != nil || v.Big != "12345678901234567890" {
		t.Fatalf("%+v %v", v, err)
	}
	req, _ = debugLogged("POST", "/x", `["a","b"]`)
	var list []string
	if err := httpx.DecodeJSON(req, &list, 1<<10); err != nil || len(list) != 2 {
		t.Fatalf("%v %v", list, err)
	}
}

func TestHTTPX_ErrorBodyAndStatusFollowTheCode(t *testing.T) {
	for _, tc := range []struct {
		err    *httpx.Error
		status int
		code   string
	}{
		{httpx.BadRequest("m"), 400, "bad_request"},
		{httpx.Unauthorized("m"), 401, "unauthorized"},
		{httpx.Forbidden("m"), 403, "forbidden"},
		{httpx.NotFound("m"), 404, "not_found"},
		{httpx.Conflict("m"), 409, "conflict"},
		{httpx.E("idempotency_conflict", "m"), 409, "idempotency_conflict"},
		{httpx.Unprocessable("m"), 422, "unprocessable"},
		{httpx.E("rate_limited", "m"), 429, "rate_limited"},
		{httpx.Internal("m"), 500, "internal"},
		{httpx.E("made_up_code", "m"), 500, "made_up_code"},
	} {
		h := httpx.Handle(func(http.ResponseWriter, *http.Request) error { return tc.err })
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest("GET", "/", http.NoBody))
		if rec.Code != tc.status || rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%s: %d %q", tc.code, rec.Code, rec.Header().Get("Content-Type"))
		}
		if rec.Body.String() != `{"code":"`+tc.code+`","message":"m"}` {
			t.Errorf("%s: body %s", tc.code, rec.Body.String())
		}
	}
}

func TestHTTPX_HandleHidesTheCauseOfAPlainError(t *testing.T) {
	req, logs := debugLogged("GET", "/", "")
	rec := httptest.NewRecorder()
	httpx.Handle(func(http.ResponseWriter, *http.Request) error {
		return errors.New("dial postgres://forgeqa:hunter2@db: refused")
	})(rec, req)
	if rec.Code != 500 || rec.Body.String() != `{"code":"internal","message":"internal error"}` {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "handler_error") || !strings.Contains(logs.String(), "refused") {
		t.Errorf("the cause must be logged: %s", logs.String())
	}
	if strings.Contains(rec.Body.String(), "hunter2") || strings.Contains(rec.Body.String(), "postgres") {
		t.Errorf("the cause reached the client: %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	wrapped := httpx.Handle(func(http.ResponseWriter, *http.Request) error {
		return errors.Join(errors.New("context"), httpx.NotFound("run not found"))
	})
	wrapped(rec, httptest.NewRequest("GET", "/", http.NoBody))
	if rec.Code != 404 {
		t.Errorf("a wrapped *Error lost its status: %d", rec.Code)
	}
}

func TestHTTPX_WriteJSONSetsStatusAndType(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := httpx.WriteJSON(rec, 201, map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 201 || rec.Header().Get("Content-Type") != "application/json" || rec.Body.String() != `{"n":1}` {
		t.Errorf("%d %v %s", rec.Code, rec.Header(), rec.Body.String())
	}
	rec = httptest.NewRecorder()
	if err := httpx.WriteJSON(rec, 200, make(chan int)); err == nil || rec.Code != 500 {
		t.Errorf("an unencodable value: %v %d", err, rec.Code)
	}
}

func TestHTTPX_ParsePageDefaultsClampsAndRejects(t *testing.T) {
	page := func(q string) (int, string, error) {
		return httpx.ParsePage(httptest.NewRequest("GET", "/v1/runs"+q, http.NoBody))
	}
	if l, c, err := page(""); err != nil || l != 50 || c != "" {
		t.Errorf("defaults: %d %q %v", l, c, err)
	}
	if l, c, err := page("?limit=20&cursor=abc"); err != nil || l != 20 || c != "abc" {
		t.Errorf("explicit: %d %q %v", l, c, err)
	}
	if l, _, err := page("?limit=9999"); err != nil || l != 500 {
		t.Errorf("clamp: %d %v", l, err)
	}
	for _, q := range []string{"?limit=0", "?limit=-1", "?limit=ten", "?limit=1.5", "?cursor=" + strings.Repeat("c", 1025)} {
		var he *httpx.Error
		if _, _, err := page(q); !errors.As(err, &he) || he.Status != 400 {
			t.Errorf("%s: %v, want 400", q, err)
		}
	}
}

func TestHTTPX_PageResponseEnvelope(t *testing.T) {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	if got := enc(httpx.PageResponse([]string{"a"}, "next")); got != `{"items":["a"],"nextCursor":"next"}` {
		t.Errorf("with cursor: %s", got)
	}
	if got := enc(httpx.PageResponse[string](nil, "")); got != `{"items":[],"nextCursor":null}` {
		t.Errorf("last page: %s", got)
	}
}

func TestHTTPX_RecovererAnswers500WithoutTheStack(t *testing.T) {
	buf := &bytes.Buffer{}
	l := log.New("qa-api", "http", log.WithOutput(buf), log.WithLevel(zerolog.DebugLevel))
	r := chi.NewRouter()
	r.Use(log.RequestLogger(l))
	r.Use(httpx.Recoverer)
	r.Get("/boom", func(http.ResponseWriter, *http.Request) { panic("kaboom: secret-detail") })

	req := httptest.NewRequest("GET", "/boom", http.NoBody)
	req.Header.Set("X-Request-ID", "req-42")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != 500 {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != "internal" || !strings.Contains(body["message"], "req-42") || len(body) != 2 {
		t.Errorf("body = %v", body)
	}
	for _, leak := range []string{"kaboom", "secret-detail", "goroutine", ".go:"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("body leaks %q: %s", leak, rec.Body.String())
		}
	}
	if !strings.Contains(buf.String(), "panic_recovered") || !strings.Contains(buf.String(), "kaboom") || !strings.Contains(buf.String(), "stack") {
		t.Errorf("the panic and stack must be logged: %s", buf.String())
	}
	var level string
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		_ = json.Unmarshal([]byte(line), &m)
		if m["message"] == "panic_recovered" {
			level, _ = m["level"].(string)
		}
	}
	if level != "error" {
		t.Errorf("panic logged at %q, want error", level)
	}
}

func TestHTTPX_CORSAllowsOnlyListedOrigins(t *testing.T) {
	called := 0
	h := httpx.CORS(httpx.ParseOrigins(" http://localhost:3100/ , https://console.example.test,"))(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called++; w.WriteHeader(204) }))

	do := func(method, origin string, extra map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/v1/runs", http.NoBody)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		for k, v := range extra {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := do("GET", "http://localhost:3100", nil)
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3100" || !strings.Contains(rec.Header().Get("Vary"), "Origin") {
		t.Errorf("allowed origin: %v", rec.Header())
	}
	if rec := do("GET", "http://evil.example.test", nil); rec.Header().Get("Access-Control-Allow-Origin") != "" || called != 2 {
		t.Errorf("foreign origin got CORS headers or was not passed on: %v", rec.Header())
	}
	if rec := do("GET", "", nil); rec.Header().Get("Access-Control-Allow-Origin") != "" || rec.Header().Get("Vary") != "" {
		t.Errorf("no Origin: %v", rec.Header())
	}

	before := called
	pre := do("OPTIONS", "https://console.example.test", map[string]string{"Access-Control-Request-Method": "POST"})
	if pre.Code != 204 || called != before {
		t.Errorf("preflight: %d, handler calls %d -> %d", pre.Code, before, called)
	}
	if !strings.Contains(pre.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") ||
		!strings.Contains(pre.Header().Get("Access-Control-Allow-Headers"), "X-Forge-Project") ||
		!strings.Contains(pre.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Errorf("preflight headers: %v", pre.Header())
	}
	if pre := do("OPTIONS", "http://evil.example.test", map[string]string{"Access-Control-Request-Method": "POST"}); pre.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("a foreign preflight was allowed: %v", pre.Header())
	}
	if got := httpx.ParseOrigins(""); len(got) != 0 {
		t.Errorf("empty list = %v", got)
	}
}

func TestHTTPX_RecovererRepanicsAbortHandler(t *testing.T) {
	h := httpx.Recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler {
			t.Errorf("recovered %v, want http.ErrAbortHandler passed on", rec)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", http.NoBody))
}
