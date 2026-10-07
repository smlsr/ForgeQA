package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
)

func TestRoutes_ModelsAreMountedOnlyWithARouter(t *testing.T) {
	for name, deps := range map[string]routeDeps{
		"without a router": {},
		"with a router":    {Models: models.NewRouter(models.Options{})},
	} {
		r := chi.NewRouter()
		registerRoutes(r, deps)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/models/routes", nil))
		want := http.StatusNotFound
		if deps.Models != nil {
			want = http.StatusBadRequest // mounted; no project on the request
		}
		if rec.Code != want {
			t.Errorf("%s: status = %d, want %d", name, rec.Code, want)
		}
	}
}
