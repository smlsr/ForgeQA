package models

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	router "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
)

const testProject = "p-hos"

func newRouter(t *testing.T, rows ...router.Route) (*router.Router, *router.MockProvider) {
	t.Helper()
	mock := router.NewMockProvider().Default(router.MockReply{Text: "pong"})
	r := router.NewRouter(router.Options{
		Routes:    router.NewMemoryRouteStore(rows...),
		Providers: map[string]router.Provider{router.ProviderMock: mock},
	})
	return r, mock
}

func serve(t *testing.T, r *router.Router, project string) http.Handler {
	t.Helper()
	mux := chi.NewRouter()
	mux.Group(func(g chi.Router) {
		g.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if project != "" {
					req = req.WithContext(auth.WithProject(req.Context(), project))
				}
				next.ServeHTTP(w, req)
			})
		})
		Mount(g, Config{Router: r})
	})
	return mux
}

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

func platformRoute(logical, model string) router.Route {
	return router.Route{Logical: logical, Provider: router.ProviderMock, Model: model, PriceInMicrosPer1k: 10}
}

func TestModelsAPI_AC6_GetListsTheEffectiveRoutesWithTheirSource(t *testing.T) {
	r, _ := newRouter(t,
		platformRoute(router.QAPlanner, "platform-planner"),
		router.Route{ProjectID: testProject, Logical: router.QAJudge, Provider: router.ProviderOpenAI, Model: "mine"},
		router.Route{ProjectID: "p-other", Logical: router.QAEmbed, Provider: router.ProviderOpenAI, Model: "not-mine"},
	)
	rec := call(serve(t, r, testProject), http.MethodGet, RoutesPath, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[routesBody](t, rec)
	if len(got.Routes) != 2 {
		t.Fatalf("routes = %+v, want planner (platform) and judge (project)", got.Routes)
	}
	if got.Routes[0].Logical != router.QAPlanner || got.Routes[0].Source != router.SourcePlatform || got.Routes[0].Model != "platform-planner" {
		t.Errorf("first route = %+v", got.Routes[0])
	}
	if got.Routes[1].Logical != router.QAJudge || got.Routes[1].Source != router.SourceProject || got.Routes[1].Model != "mine" {
		t.Errorf("second route = %+v", got.Routes[1])
	}
	for _, banned := range []string{"apiKey", "keyRef", "secret"} {
		if strings.Contains(rec.Body.String(), banned) {
			t.Errorf("response mentions %q: %s", banned, rec.Body)
		}
	}
}

func TestModelsAPI_AC6_PutReplacesTheProjectRoutes(t *testing.T) {
	r, _ := newRouter(t, platformRoute(router.QAJudge, "platform-judge"))
	h := serve(t, r, testProject)
	body := `{"routes":[
		{"logical":"qa-judge","provider":"anthropic","model":"claude","maxTokens":900,"temperature":0.1,"priceInMicrosPer1k":3000,"priceOutMicrosPer1k":15000},
		{"logical":"qa-planner","provider":"mock","model":"p"}]}`
	rec := call(h, http.MethodPut, RoutesPath, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[routesBody](t, rec)
	if len(got.Routes) != 2 || got.Routes[0].Logical != router.QAPlanner || got.Routes[1].Model != "claude" ||
		got.Routes[1].Source != router.SourceProject || got.Routes[1].PriceOutMicrosPer1k != 15000 || got.Routes[1].MaxTokens != 900 {
		t.Fatalf("routes after PUT = %+v", got.Routes)
	}

	rec = call(h, http.MethodPut, RoutesPath, `{"routes":[]}`)
	got = decode[routesBody](t, rec)
	if rec.Code != http.StatusOK || len(got.Routes) != 1 || got.Routes[0].Source != router.SourcePlatform {
		t.Fatalf("an empty PUT must fall back to the platform default: %d %+v", rec.Code, got.Routes)
	}
}

func TestModelsAPI_AC6_PutRejectsBadInput(t *testing.T) {
	r, _ := newRouter(t)
	h := serve(t, r, testProject)
	cases := map[string]struct {
		body string
		code int
	}{
		"unknown logical":  {`{"routes":[{"logical":"qa-nope","provider":"mock","model":"m"}]}`, http.StatusUnprocessableEntity},
		"unknown provider": {`{"routes":[{"logical":"qa-judge","provider":"skynet","model":"m"}]}`, http.StatusUnprocessableEntity},
		"no model":         {`{"routes":[{"logical":"qa-judge","provider":"mock"}]}`, http.StatusUnprocessableEntity},
		"negative price":   {`{"routes":[{"logical":"qa-judge","provider":"mock","model":"m","priceInMicrosPer1k":-1}]}`, http.StatusUnprocessableEntity},
		"duplicate":        {`{"routes":[{"logical":"qa-judge","provider":"mock","model":"m"},{"logical":"qa-judge","provider":"mock","model":"n"}]}`, http.StatusUnprocessableEntity},
		"unknown field":    {`{"routes":[],"surprise":1}`, http.StatusBadRequest},
		"not json":         {`nope`, http.StatusBadRequest},
		"empty body":       {``, http.StatusBadRequest},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rec := call(h, http.MethodPut, RoutesPath, c.body)
			if rec.Code != c.code {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, c.code, rec.Body)
			}
		})
	}
	if rows, _ := r.Routes().Routes(context.Background(), testProject); len(rows) != 0 {
		t.Fatalf("a rejected PUT stored %+v", rows)
	}
}

func TestModelsAPI_AC6_ProbeReportsLatencyPerLogical(t *testing.T) {
	r, mock := newRouter(t, platformRoute(router.QAPlanner, "p"), platformRoute(router.QAJudge, "j"))
	h := serve(t, r, testProject)

	rec := call(h, http.MethodPost, ProbePath, `{"logicals":["qa-planner"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	one := decode[probeResponse](t, rec)
	if len(one.Results) != 1 || !one.Results[0].OK || one.Results[0].Logical != router.QAPlanner || one.Results[0].LatencyMs < 0 {
		t.Fatalf("results = %+v", one.Results)
	}
	if calls := mock.Calls(); len(calls) != 1 || calls[0].MaxTokens != 1 {
		t.Fatalf("provider calls = %+v, want one single-token request", calls)
	}

	rec = call(h, http.MethodPost, ProbePath, ``)
	all := decode[probeResponse](t, rec)
	if rec.Code != http.StatusOK || len(all.Results) != len(router.Logicals) {
		t.Fatalf("an empty body probes every logical: %d, %d results", rec.Code, len(all.Results))
	}
	okCount := 0
	for _, res := range all.Results {
		if res.OK {
			okCount++
		} else if res.Error != "no_route" {
			t.Errorf("%s: error = %q, want no_route", res.Logical, res.Error)
		}
	}
	if okCount != 2 {
		t.Errorf("ok probes = %d, want the two routed logicals", okCount)
	}

	if rec := call(h, http.MethodPost, ProbePath, `{"logicals":["qa-nope"]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown logical: status = %d", rec.Code)
	}
	if rec := call(h, http.MethodPost, ProbePath, `{"unknown":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: status = %d", rec.Code)
	}
}

func TestModelsAPI_AC6_ARequestWithoutAProjectIsRefused(t *testing.T) {
	r, _ := newRouter(t)
	h := serve(t, r, "")
	for _, c := range []struct{ method, path string }{{http.MethodGet, RoutesPath}, {http.MethodPut, RoutesPath}, {http.MethodPost, ProbePath}} {
		if rec := call(h, c.method, c.path, `{}`); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s: status = %d, want 400", c.method, c.path, rec.Code)
		}
	}
}

func TestModelsAPI_AC6_NothingIsMountedWithoutARouter(t *testing.T) {
	h := serve(t, nil, testProject)
	if rec := call(h, http.MethodGet, RoutesPath, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestModelsAPI_AC6_PutNeedsARouteStore(t *testing.T) {
	r := router.NewRouter(router.Options{})
	h := serve(t, r, testProject)
	if rec := call(h, http.MethodPut, RoutesPath, `{"routes":[]}`); rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}
}

func TestModelsAPI_AC6_EveryRouteHasARuleInTheAuthTable(t *testing.T) {
	want := map[string][]common.Role{
		"GET " + RoutesPath: auth.RolesRead,
		"PUT " + RoutesPath: auth.RolesProjectAdmin,
		"POST " + ProbePath: auth.RolesProjectAdmin,
	}
	for key, roles := range want {
		method, pattern, _ := strings.Cut(key, " ")
		rule, ok := auth.Routes.Lookup(method, pattern)
		if !ok {
			t.Fatalf("no auth rule for %s", key)
		}
		if !rule.Project {
			t.Errorf("%s: a model route acts inside one project", key)
		}
		if len(rule.Roles) != len(roles) {
			t.Errorf("%s: roles = %v, want %v", key, rule.Roles, roles)
		}
	}
}
