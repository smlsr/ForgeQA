package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
)

func TestTickets_RoutesFollowTheStoreAndQAEnv(t *testing.T) {
	withProject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithProject(r.Context(), "p1")))
		})
	}
	cases := map[string]struct {
		deps routeDeps
		want int
	}{
		"dev falls back to memory":    {routeDeps{Env: "dev"}, http.StatusOK},
		"prod without a store":        {routeDeps{Env: "prod"}, http.StatusNotFound},
		"prod with the process store": {routeDeps{Env: "prod", Tickets: tickets.NewMemoryStore()}, http.StatusOK},
	}
	for name, c := range cases {
		r := chi.NewRouter()
		r.Use(withProject)
		registerRoutes(r, c.deps)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tickets", nil))
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", name, rec.Code, c.want)
		}
	}
}
