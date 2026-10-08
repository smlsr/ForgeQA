package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/api/openapi/merge"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/voice"
	apidoc "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/openapi"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func mergedDoc(t *testing.T) map[string]any {
	t.Helper()
	res, err := merge.Build("../..")
	if err != nil {
		t.Fatal(err)
	}
	return res.Doc
}

func TestOpenAPI_AC1_RouterServesTheDocumentAndDocsWithoutAToken(t *testing.T) {
	h := newAPIRouter(apiOptions(t))
	rec := call(h, http.MethodGet, "/openapi.json", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json = %d: %s", rec.Code, rec.Body)
	}
	if err := merge.Validate(rec.Body.Bytes()); err != nil {
		t.Errorf("the served document is not valid OpenAPI: %v", err)
	}
	if rec := call(h, http.MethodGet, "/docs", "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/openapi.json") {
		t.Errorf("GET /docs = %d", rec.Code)
	}
}

// TestOpenAPI_AC2_EveryRegisteredRouteIsDocumentedAndHasARoleRule is the CI
// guard of the API: a route that ships without an OpenAPI entry or a line in
// pkg/lib/auth/routes.go fails here, and the failure names it.
func TestOpenAPI_AC2_EveryRegisteredRouteIsDocumentedAndHasARoleRule(t *testing.T) {
	o := apiOptions(t)
	prod := newAPIRouter(o)

	withVoice := chi.NewRouter()
	registerRoutes(withVoice, routeDeps{
		Env:       "dev",
		Publisher: bus.NewFakeBus("qa-api"),
		Claims:    auth.ClaimsFrom,
		Voice:     &voice.Config{Store: voice.NewMemStore(), Skills: fakes.NewSkills()},
	})

	got := apidoc.Check(apidoc.Coverage{
		Routers:   []chi.Routes{prod.(chi.Routes), withVoice},
		Doc:       mergedDoc(t),
		Rules:     auth.Routes,
		Unmounted: apidoc.Unmounted(),
	})
	if len(got) != 0 {
		t.Fatalf("route coverage failed:\n%s", strings.Join(got, "\n"))
	}
}

func TestOpenAPI_AC2_AScratchHandlerOnTheRealRouterIsNamed(t *testing.T) {
	scratch := chi.NewRouter()
	scratch.Get("/v1/unlisted", func(http.ResponseWriter, *http.Request) {})
	got := apidoc.Check(apidoc.Coverage{
		Routers:   []chi.Routes{newAPIRouter(apiOptions(t)).(chi.Routes), scratch},
		Doc:       mergedDoc(t),
		Rules:     auth.Routes,
		Unmounted: apidoc.Unmounted(),
	})
	var named []string
	for _, line := range got {
		named = append(named, line)
		if !strings.HasPrefix(line, "GET /v1/unlisted:") {
			t.Errorf("an offender other than the scratch route: %s", line)
		}
	}
	if len(named) != 2 {
		t.Errorf("offenders = %q, want the missing OpenAPI entry and the missing role rule", named)
	}
}

func TestVersion_AC5_RouteNeedsATokenAndReturnsTheBuild(t *testing.T) {
	h := newAPIRouter(apiOptions(t))
	if rec := call(h, http.MethodGet, "/v1/version", "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a token = %d, want 401", rec.Code)
	}
	rec := call(h, http.MethodGet, "/v1/version", "", bearerHdr("tok-t1-qa"))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/version = %d: %s", rec.Code, rec.Body)
	}
	var body apidoc.VersionInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Version != version || body.SchemaVersion != apidoc.SchemaVersion || body.Commit == "" || body.BuildTime == "" {
		t.Errorf("body = %+v", body)
	}
}

func readyz(t *testing.T, reg *Registry) (int, readyBody) {
	t.Helper()
	rec := httptest.NewRecorder()
	handleReadyz(reg, zerolog.Nop())(rec, httptest.NewRequest(http.MethodGet, "/readyz", http.NoBody))
	var body readyBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return rec.Code, body
}

func TestReady_AC3_BusFailWithDBOkIs503AndNamesBothChecks(t *testing.T) {
	reg := NewRegistry()
	_ = reg.Register("db", func(context.Context) error { return nil })
	_ = reg.Register("bus", func(context.Context) error { return errors.New("dapr sidecar unreachable") })
	_ = reg.Register("objstore", func(context.Context) error { return nil })
	code, body := readyz(t, reg)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", code)
	}
	if body.Checks["bus"].Status != "fail" || body.Checks["db"].Status != "ok" || body.Checks["objstore"].Status != "ok" || body.Status != "fail" {
		t.Errorf("body = %+v", body)
	}
}

func TestReady_AC3_OnlyModelsDegradedIs200WithStatusDegraded(t *testing.T) {
	reg := NewRegistry()
	_ = reg.Register("db", func(context.Context) error { return nil })
	_ = reg.Register("bus", func(context.Context) error { return nil })
	_ = reg.RegisterDegradable("models", func(context.Context) error { return errors.New("provider down") })
	code, body := readyz(t, reg)
	if code != http.StatusOK || body.Status != "degraded" || body.Checks["models"].Status != "degraded" || body.Checks["db"].Status != "ok" {
		t.Errorf("%d %+v", code, body)
	}
}

func TestReady_AC3_EveryCheckReportsItsLatency(t *testing.T) {
	reg := NewRegistry()
	_ = reg.Register("vault", func(ctx context.Context) error {
		select {
		case <-ctx.Done():
		case <-time.After(25 * time.Millisecond):
		}
		return nil
	})
	_, body := readyz(t, reg)
	if body.Checks["vault"].LatencyMs < 20 {
		t.Errorf("latencyMs = %d for a 25 ms check", body.Checks["vault"].LatencyMs)
	}
}

func TestReady_AC3_UnpackCheckIsDegradedWhenThereIsNoUnpacker(t *testing.T) {
	reg := NewRegistry()
	if _, _, err := loadRouterOptions(context.Background(), envOf(), reg, zerolog.Nop()); err != nil {
		t.Fatal(err)
	}
	code, body := readyz(t, reg)
	if code != http.StatusOK || body.Status != "degraded" || body.Checks["unpack"].Status != "degraded" {
		t.Errorf("no unpacker: %d %+v", code, body)
	}

	reg = NewRegistry()
	if _, _, err := loadRouterOptions(context.Background(), envOf("QA_UNPACK_STUB_FILE", authtest.TokensFile(t)), reg, zerolog.Nop()); err != nil {
		t.Fatal(err)
	}
	if code, body := readyz(t, reg); code != http.StatusOK || body.Status != "ok" || body.Checks["unpack"].Status != "ok" {
		t.Errorf("with an unpacker: %d %+v", code, body)
	}
}
