package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
)

func mountedGETs(t *testing.T, d routeDeps) map[string]bool {
	t.Helper()
	r := chi.NewRouter()
	registerRoutes(r, d)
	got := map[string]bool{}
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method == http.MethodGet {
			got[route] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRoutes_WorkAndDashboardAreMountedOnlyWithADatabase(t *testing.T) {
	if got := mountedGETs(t, routeDeps{}); got["/v1/queue/work"] || got["/v1/dashboard"] {
		t.Errorf("routes mounted without a database: %v", got)
	}
	got := mountedGETs(t, routeDeps{DB: db.FromGorm(&gorm.DB{})})
	for _, route := range []string{"/v1/queue/work", "/v1/dashboard"} {
		if !got[route] {
			t.Errorf("GET %s is not mounted with a database", route)
		}
		rule, ok := auth.Routes.Lookup(http.MethodGet, route)
		if !ok || !rule.Project || !rule.Allows(auth.RolesRead) {
			t.Errorf("GET %s needs a project route rule open to every reader, got %+v (found %v)", route, rule, ok)
		}
	}
}

func TestRoutes_WorkWithoutADatabaseIsAPlain404(t *testing.T) {
	h := newAPIRouter(apiOptions(t))
	for _, path := range []string{"/v1/queue/work", "/v1/dashboard"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer tok-t1-qa")
		req.Header.Set(auth.HeaderProject, "p-hos")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, rec.Code)
		}
	}
}
