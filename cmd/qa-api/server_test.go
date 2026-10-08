package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func testRouter(t *testing.T, reg *Registry) http.Handler {
	t.Helper()
	return newRouter(reg, zerolog.Nop())
}

func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, http.NoBody))
	return rec
}

func TestHealth_AC1_healthzExactBody(t *testing.T) {
	rec := do(t, testRouter(t, NewRegistry()), http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Body.String(); got != `{"status":"ok"}` {
		t.Fatalf("body = %q, want exactly {\"status\":\"ok\"}", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q", ct)
	}
}

func TestReady_AC2_okWithNoChecks(t *testing.T) {
	rec := do(t, testRouter(t, NewRegistry()), http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Body.String(); got != `{"status":"ok","checks":{}}` {
		t.Fatalf("body = %q", got)
	}
}

func TestReady_AC2_passingCheckListedAsOK(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register("redis", func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	rec := do(t, testRouter(t, reg), http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body readyBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Status != "ok" || len(body.Checks) != 1 || body.Checks["redis"].Status != "ok" {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestReady_AC2_failingCheckIs503(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register("redis", func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register("db", func(context.Context) error {
		return errors.New("dial postgres://forgeqa:secret@postgres:5432: refused")
	}); err != nil {
		t.Fatal(err)
	}

	rec := do(t, testRouter(t, reg), http.MethodGet, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var body struct {
		Status string                `json:"status"`
		Checks map[string]readyCheck `json:"checks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Checks["db"].Status != "fail" {
		t.Fatalf("checks = %v, want db=fail", body.Checks)
	}
	if body.Checks["redis"].Status != "ok" {
		t.Fatalf("checks = %v, want redis=ok", body.Checks)
	}
	if body.Status == "ok" {
		t.Fatalf("status = %q, want not ok", body.Status)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("error text leaked into the response: %s", rec.Body.String())
	}
}

func TestReady_AC2_registerRejectsBadChecks(t *testing.T) {
	reg := NewRegistry()
	ok := func(context.Context) error { return nil }
	if err := reg.Register("", ok); err == nil {
		t.Error("empty name accepted")
	}
	if err := reg.Register("db", nil); err == nil {
		t.Error("nil check accepted")
	}
	if err := reg.Register("db", ok); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register("db", ok); err == nil {
		t.Error("duplicate name accepted")
	}
}

func TestRouting_AC4_v1WithoutAuthIs404HealthzStays200(t *testing.T) {
	h := testRouter(t, NewRegistry())

	rec := do(t, h, http.MethodGet, "/v1/anything")
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /v1/anything = %d, want 404 or 401", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %v", err)
	}
	if body["code"] != "not_found" || body["message"] == "" {
		t.Fatalf("error body = %v, want code/message", body)
	}

	if got := do(t, h, http.MethodGet, "/healthz").Code; got != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", got)
	}
}

func TestRouting_AC4_wrongMethodIs405JSON(t *testing.T) {
	rec := do(t, testRouter(t, NewRegistry()), http.MethodPost, "/healthz")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"code":"method_not_allowed"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestVersion_AC6_flagPrintsVersion(t *testing.T) {
	old := version
	version = "9.9.9"
	t.Cleanup(func() { version = old })

	var out, errOut bytes.Buffer
	code := run([]string{"--version"}, &out, &errOut, func(string) string { return "" })
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if out.String() != "9.9.9\n" {
		t.Fatalf("stdout = %q", out.String())
	}
}

func TestConfig_loadConfigDefaultsAndOverrides(t *testing.T) {
	def := loadConfig(func(string) string { return "" })
	if def.HTTPAddr != ":8080" || def.LogLevel != "info" {
		t.Fatalf("defaults = %+v", def)
	}
	env := map[string]string{"QA_HTTP_ADDR": ":9999", "LOG_LEVEL": "debug"}
	got := loadConfig(func(k string) string { return env[k] })
	if got.HTTPAddr != ":9999" || got.LogLevel != "debug" {
		t.Fatalf("overrides = %+v", got)
	}
}

func TestHealthcheck_probeHealthFollowsHealthz(t *testing.T) {
	srv := httptest.NewServer(testRouter(t, NewRegistry()))
	t.Cleanup(srv.Close)
	addr := strings.TrimPrefix(srv.URL, "http://")
	env := func(k string) string {
		if k == "QA_HTTP_ADDR" {
			return addr
		}
		return ""
	}

	var out, errOut bytes.Buffer
	if code := run([]string{"--healthcheck"}, &out, &errOut, env); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}

	srv.Close()
	errOut.Reset()
	if code := run([]string{"--healthcheck"}, io.Discard, &errOut, env); code != 1 {
		t.Fatalf("exit with server down = %d, want 1", code)
	}
}

func TestServe_stopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, "127.0.0.1:0", testRouter(t, NewRegistry())) }()
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serve returned %v", err)
	}
}
