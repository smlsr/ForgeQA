package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/rs/zerolog"
)

func tokensFile(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	for _, rel := range []string{"fixtures/data/tokens.json", "FORGEQA/spec/fixtures/tokens.json"} {
		p := filepath.Join(root, rel)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Fatal("tokens.json not found")
	return ""
}

func handler(t *testing.T) http.Handler {
	t.Helper()
	env := map[string]string{"QA_UNPACK_STUB_FILE": tokensFile(t)}
	h, err := newHandler(func(k string) string { return env[k] }, zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, target, token, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", target, http.NoBody)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestUnpackStub_WhoamiReturnsTheClaimsOfAFixtureToken(t *testing.T) {
	rec := get(handler(t), "/whoami", "tok-t1-qa", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["tenantId"] != "t1" || got["subject"] != "u-qa" ||
		!reflect.DeepEqual(got["roles"], []any{"qa"}) || !reflect.DeepEqual(got["projectIds"], []any{"p-hos"}) {
		t.Errorf("claims = %v", got)
	}
	admin := get(handler(t), "/whoami", "tok-t1-admin", "")
	if !bytes.Contains(admin.Body.Bytes(), []byte(`"projectIds":[]`)) {
		t.Errorf("tenant admin projectIds must be an empty array: %s", admin.Body.String())
	}
}

func TestUnpackStub_WhoamiRefusesBadTokens(t *testing.T) {
	h := handler(t)
	for _, token := range []string{"", "tok-expired", "tok-nobody"} {
		rec := get(h, "/whoami", token, "")
		if rec.Code != http.StatusUnauthorized || !bytes.Contains(rec.Body.Bytes(), []byte(`"code":"unauthorized"`)) {
			t.Errorf("token %q: %d %s", token, rec.Code, rec.Body.String())
		}
	}
	if rec := get(h, "/healthz", "", ""); rec.Code != http.StatusOK {
		t.Errorf("/healthz = %d", rec.Code)
	}
	if rec := get(h, "/nope", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("/nope = %d", rec.Code)
	}
}

func TestUnpackStub_ConsoleOriginMayCallIt(t *testing.T) {
	rec := get(handler(t), "/whoami", "tok-t1-qa", "http://localhost:3100")
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3100" {
		t.Errorf("headers = %v", rec.Header())
	}
}

func TestUnpackStub_StartupFailsWithoutATokenFile(t *testing.T) {
	var stderr bytes.Buffer
	env := map[string]string{"QA_UNPACK_STUB_FILE": "/nonexistent/tokens.json"}
	if code := run(nil, &stderr, func(k string) string { return env[k] }); code != 1 {
		t.Fatalf("exit = %d, want 1; stderr %s", code, stderr.String())
	}
}
