package main

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
)

func v1Routes(t *testing.T, d routeDeps) []string {
	t.Helper()
	r := chi.NewRouter()
	registerRoutes(r, d)
	var routes []string
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s is registered but has no rule in pkg/lib/auth/routes.go", method, route)
		}
		routes = append(routes, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return routes
}

func TestRoutes_ProjectsMountOnlyWithAService(t *testing.T) {
	if got := v1Routes(t, routeDeps{}); len(got) != 0 {
		t.Errorf("routes without a projects service: %v", got)
	}
	got := v1Routes(t, routeDeps{Projects: projects.NewService(projects.NewMemoryStore())})
	mounted := map[string]bool{}
	for _, r := range got {
		mounted[r] = true
	}
	for _, want := range []string{
		"POST /v1/projects", "GET /v1/projects", "GET /v1/projects/{projectId}", "PUT /v1/projects/{projectId}",
		"POST /v1/projects/{projectId}/archive", "GET /v1/projects/{projectId}/members", "POST /v1/projects/{projectId}/members",
		"DELETE /v1/projects/{projectId}/members/{subject}", "GET /v1/tenants", "POST /v1/tenants", "GET /v1/audit",
	} {
		if !mounted[want] {
			t.Errorf("route %q is not mounted; mounted: %v", want, got)
		}
	}
}
