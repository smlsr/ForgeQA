package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestRoutes_DebugPublishFollowsQAEnv(t *testing.T) {
	admin := func(context.Context) (common.Claims, bool) {
		return common.Claims{Roles: []common.Role{common.RolePlatformAdmin}}, true
	}
	body := `{"type":"com.forgeqa.run.started","data":{"runId":"r1","projectId":"p1","ticketRef":"FQA-1","pass":"A","mode":"server","phase":"intake"}}`
	for env, want := range map[string]int{"dev": http.StatusAccepted, "prod": http.StatusNotFound, "": http.StatusNotFound} {
		fb := bus.NewFakeBus("qa-api")
		r := chi.NewRouter()
		registerRoutes(r, routeDeps{Env: env, Publisher: fb, Claims: admin})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/_debug/publish", strings.NewReader(body)))
		if rec.Code != want {
			t.Errorf("QA_ENV=%q: status %d, want %d", env, rec.Code, want)
		}
		if (want == http.StatusAccepted) != (len(fb.Events()) == 1) {
			t.Errorf("QA_ENV=%q: %d events published", env, len(fb.Events()))
		}
	}
}

func TestLibrary_RoutesMountOnlyWithABackend(t *testing.T) {
	store := lib.NewMemStore()
	l, err := lib.New(lib.Deps{Store: store, Bus: bus.NewFakeBus("qa-api"), Memory: fakes.NewMemory(), Audit: nopAudit{}}, lib.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range map[string]routeDeps{
		"without": {},
		"with":    {Library: library.Backend{Store: store, Engine: l}},
	} {
		r := chi.NewRouter()
		registerRoutes(r, d)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/library", nil))
		want := http.StatusNotFound
		if name == "with" {
			want = http.StatusBadRequest
		}
		if rec.Code != want {
			t.Errorf("%s a library backend: GET /v1/library = %d, want %d", name, rec.Code, want)
		}
	}
}

type nopAudit struct{}

func (nopAudit) Audit(context.Context, lib.AuditEntry) error { return nil }
