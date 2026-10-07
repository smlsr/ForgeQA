package models

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
)

type fakeProber struct{ called []string }

func (f *fakeProber) Probe(_ context.Context, project, logical string) lib.ProbeResult {
	f.called = append(f.called, project+"/"+logical)
	return lib.ProbeResult{Logical: logical, Provider: lib.ProviderMock, OK: true, LatencyMs: 3}
}

func (f *fakeProber) ProbeAll(ctx context.Context, project string) []lib.ProbeResult {
	return []lib.ProbeResult{f.Probe(ctx, project, lib.LogicalPlanner), f.Probe(ctx, project, lib.LogicalJudge)}
}

func setup(project string) (http.Handler, *lib.MemoryRoutes, *fakeProber) {
	store := lib.NewMemoryRoutes()
	prober := &fakeProber{}
	r := chi.NewRouter()
	Mount(r, Config{
		Resolver: lib.Resolver{Store: store, Defaults: lib.Defaults{Provider: lib.ProviderBifrost}},
		Prober:   prober,
		Project:  func(context.Context) string { return project },
	})
	return r, store, prober
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return v
}

func TestModelsAPI_AC6_GetListsTheEffectiveRouteOfEveryLogicalModelWithItsSource(t *testing.T) {
	h, store, _ := setup("p1")
	store.Put(lib.Route{Logical: lib.LogicalJudge, Provider: lib.ProviderMock, Model: "platform-judge"})
	store.Put(lib.Route{ProjectID: "p1", Logical: lib.LogicalPlanner, Provider: lib.ProviderOpenAI, Model: "gpt-x", PriceInMicrosPer1k: 4})
	store.Put(lib.Route{ProjectID: "p2", Logical: lib.LogicalAuthor, Provider: lib.ProviderOpenAI, Model: "not-mine"})

	rec := do(h, http.MethodGet, RoutesPath, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	got := map[string]routeBody{}
	for _, it := range decode[listBody](t, rec).Items {
		got[it.Logical] = it
	}
	if len(got) != len(lib.Logicals) {
		t.Errorf("items = %d, want one per logical model", len(got))
	}
	if got[lib.LogicalPlanner].Source != "project" || got[lib.LogicalPlanner].Model != "gpt-x" || got[lib.LogicalPlanner].PriceInMicrosPer1k != 4 {
		t.Errorf("planner = %+v", got[lib.LogicalPlanner])
	}
	if got[lib.LogicalJudge].Source != "platform" || got[lib.LogicalAuthor].Source != "env" || got[lib.LogicalAuthor].Provider != lib.ProviderBifrost {
		t.Errorf("judge = %+v author = %+v", got[lib.LogicalJudge], got[lib.LogicalAuthor])
	}
}

func TestModelsAPI_AC6_PutReplacesTheProjectsRoutesAndReturnsTheEffectiveList(t *testing.T) {
	h, store, _ := setup("p1")
	body := `{"routes":[{"logical":"qa-judge","provider":"anthropic","model":"claude-x","maxTokens":2000,"temperature":0,"priceInMicrosPer1k":3000,"priceOutMicrosPer1k":15000,"source":"ignored"}],"projectId":"someone-else"}`
	rec := do(h, http.MethodPut, RoutesPath, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	rt, ok, _ := store.Find(context.Background(), "p1", lib.LogicalJudge)
	if !ok || rt.Provider != lib.ProviderAnthropic || rt.MaxTokens != 2000 || rt.PriceOutMicrosPer1k != 15000 || rt.ProjectID != "p1" {
		t.Errorf("stored = %+v", rt)
	}
	if _, ok, _ := store.Find(context.Background(), "someone-else", lib.LogicalJudge); ok {
		t.Error("a body must not choose the project")
	}
	var judge routeBody
	for _, it := range decode[listBody](t, rec).Items {
		if it.Logical == lib.LogicalJudge {
			judge = it
		}
	}
	if judge.Source != "project" || judge.Model != "claude-x" {
		t.Errorf("response judge = %+v", judge)
	}
}

func TestModelsAPI_AC6_PutRejectsInvalidRoutesWithoutWritingAnything(t *testing.T) {
	h, store, _ := setup("p1")
	valid := `{"logical":"qa-judge","provider":"mock","model":"m"}`
	for name, body := range map[string]string{
		"empty list":       `{"routes":[]}`,
		"vendor model":     `{"routes":[{"logical":"gpt-4","provider":"openai","model":"m"}]}`,
		"unknown provider": `{"routes":[{"logical":"qa-judge","provider":"acme","model":"m"}]}`,
		"no model":         `{"routes":[{"logical":"qa-judge","provider":"mock","model":""}]}`,
		"negative price":   `{"routes":[{"logical":"qa-judge","provider":"mock","model":"m","priceInMicrosPer1k":-1}]}`,
		"duplicate":        `{"routes":[` + valid + `,` + valid + `]}`,
		"second invalid":   `{"routes":[` + valid + `,{"logical":"qa-author","provider":"acme","model":"m"}]}`,
	} {
		rec := do(h, http.MethodPut, RoutesPath, body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
		}
	}
	if list, _ := store.List(context.Background(), "p1"); len(list) != 0 {
		t.Errorf("rejected requests wrote %d rows", len(list))
	}
	if rec := do(h, http.MethodPut, RoutesPath, `not json`); rec.Code != http.StatusBadRequest {
		t.Errorf("malformed body = %d", rec.Code)
	}
}

func TestModelsAPI_AC6_RoutesNeedAProjectAndAreUnmountedWithoutTheirDependencies(t *testing.T) {
	h, _, _ := setup("")
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, RoutesPath, ""}, {http.MethodPut, RoutesPath, `{"routes":[]}`}, {http.MethodPost, ProbePath, ""},
	} {
		if rec := do(h, c.method, c.path, c.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s without a project = %d", c.method, c.path, rec.Code)
		}
	}
	bare := chi.NewRouter()
	Mount(bare, Config{Project: func(context.Context) string { return "p1" }})
	for _, p := range []string{RoutesPath, ProbePath} {
		for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodPost} {
			if rec := do(bare, m, p, "{}"); rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s with no dependency = %d, want 404/405", m, p, rec.Code)
			}
		}
	}
}

func TestModelsAPI_AC6_ProbeReportsOneResultPerLogicalOrTheNamedOne(t *testing.T) {
	h, _, prober := setup("p1")
	rec := do(h, http.MethodPost, ProbePath, "")
	if rec.Code != http.StatusOK || len(decode[probeBody](t, rec).Items) != 2 {
		t.Fatalf("probe all = %d %s", rec.Code, rec.Body)
	}
	rec = do(h, http.MethodPost, ProbePath, `{"logical":"qa-judge"}`)
	items := decode[probeBody](t, rec).Items
	if rec.Code != http.StatusOK || len(items) != 1 || items[0].Logical != lib.LogicalJudge || !items[0].OK {
		t.Fatalf("probe one = %d %s", rec.Code, rec.Body)
	}
	if prober.called[len(prober.called)-1] != "p1/qa-judge" {
		t.Errorf("prober called with %v", prober.called)
	}
	if rec := do(h, http.MethodPost, ProbePath, `{"logical":"gpt-4"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown logical = %d", rec.Code)
	}
	if rec := do(h, http.MethodPost, ProbePath, `{"nope":1}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field = %d", rec.Code)
	}
}
