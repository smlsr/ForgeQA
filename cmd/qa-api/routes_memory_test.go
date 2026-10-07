package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	memoryapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	memlib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
)

func TestMemory_RoutesMountOnlyWithTheirEngines(t *testing.T) {
	paths := func(d routeDeps) map[string]bool {
		r := chi.NewRouter()
		registerRoutes(r, d)
		got := map[string]bool{}
		err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			if strings.HasPrefix(route, "/v1/memory") || strings.HasPrefix(route, "/v1/scout") {
				got[method+" "+route] = true
				if _, ok := auth.Routes.Lookup(method, route); !ok {
					t.Errorf("%s %s has no rule in pkg/lib/auth/routes.go", method, route)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := paths(routeDeps{Claims: auth.ClaimsFrom, Publisher: bus.NewFakeBus("qa-api")}); len(got) != 0 {
		t.Errorf("memory and scout routes mounted without engines: %v", got)
	}
	engine, err := memlib.New(memlib.Config{Store: memlib.NewMemStore()})
	if err != nil {
		t.Fatal(err)
	}
	store := memlib.NewMemStore()
	got := paths(routeDeps{
		Claims:    auth.ClaimsFrom,
		Publisher: bus.NewFakeBus("qa-api"),
		Memory:    memoryapi.Config{Entries: memoryapi.NewEntries(engine, store, nil), ScoutStore: memoryapi.NewMemScoutStore()},
	})
	if len(got) != 12 {
		t.Errorf("%d routes mounted with both engines, want 12: %v", len(got), got)
	}
}
