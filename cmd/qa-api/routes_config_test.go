package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	configlib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/config"
)

func TestRoutes_ConfigMountsOnlyWithAnEngineAndEveryRouteHasARoleRule(t *testing.T) {
	engine, err := configlib.New(configlib.Options{Store: configlib.NewMemoryStore()})
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]*configlib.Engine{"unconfigured": nil, "configured": engine} {
		r := chi.NewRouter()
		registerRoutes(r, routeDeps{Config: e, Claims: func(context.Context) (common.Claims, bool) { return common.Claims{}, false }})
		seen := map[string]bool{}
		_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			if len(route) >= 10 && route[:10] == "/v1/config" {
				seen[method+" "+route] = true
				if rule, ok := auth.Routes.Lookup(method, route); !ok || !rule.Project {
					t.Errorf("%s: %s %s has no project-scoped role rule", name, method, route)
				}
			}
			return nil
		})
		if (e != nil) != (len(seen) == 6) || (e == nil && len(seen) != 0) {
			t.Errorf("%s: %d config routes mounted: %v", name, len(seen), seen)
		}
	}
	if rule, _ := auth.Routes.Lookup("PUT", "/v1/config/{kind}"); len(rule.Roles) != len(auth.RolesProjectAdmin) {
		t.Errorf("PUT /v1/config/{kind} roles = %v, want project_admin and above", rule.Roles)
	}
	if rule, _ := auth.Routes.Lookup("GET", "/v1/config"); len(rule.Roles) != len(auth.RolesRead) {
		t.Errorf("GET /v1/config roles = %v, want viewer and above", rule.Roles)
	}
}
