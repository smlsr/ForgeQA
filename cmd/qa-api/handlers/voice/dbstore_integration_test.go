//go:build integration

package voice_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/voice"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestVoice_DBStore_roundTripAndTenantIsolation(t *testing.T) {
	env := dbtest.New(t)
	store := voice.NewDBStore(env.DB)
	ctx := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantOne, ""))
	other := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""))

	var sc voice.Scenario
	if err := json.Unmarshal([]byte(fixture(t, "translation-refund-es-en.json")), &sc.Timeline); err != nil {
		t.Fatal(err)
	}
	sc.ID, sc.Name, sc.Route, sc.Status = "db-scenario", sc.Timeline.Name, sc.Timeline.Route, voice.StatusDraft
	if err := store.CreateScenario(ctx, dbtest.ProjectHOS, sc); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateScenario(ctx, dbtest.ProjectHOS, sc); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("duplicate id: %v", err)
	}
	sc.Status, sc.WavKey, sc.TemplateKey, sc.LastRunID = voice.StatusCompiled, "k.wav", "k.json", "run-1"
	if err := store.UpdateScenario(ctx, dbtest.ProjectHOS, sc); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetScenario(ctx, dbtest.ProjectHOS, sc.ID)
	if err != nil || got.Status != "compiled" || got.WavKey != "k.wav" || got.LastRunID != "run-1" || len(got.Timeline.Turns) != 2 {
		t.Fatalf("round trip: %+v err %v", got, err)
	}
	page, next, err := store.ListScenarios(ctx, dbtest.ProjectHOS, "", 10)
	if err != nil || len(page) != 1 || next != "" {
		t.Fatalf("list: %v %q %v", page, next, err)
	}
	if _, err := store.GetScenario(other, dbtest.ProjectHOS, sc.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("another tenant read the scenario: %v", err)
	}
	if err := store.DeleteScenario(ctx, dbtest.ProjectHOS, sc.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteScenario(ctx, dbtest.ProjectHOS, sc.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestVoice_DBStore_catalogSeedOnceAndCRUD(t *testing.T) {
	env := dbtest.New(t)
	store := voice.NewDBStore(env.DB)
	ctx := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantOne, ""))
	cat, err := voice.LoadCatalogFile(seedPath(t))
	if err != nil {
		t.Fatal(err)
	}
	seeded, err := store.SeedCatalog(ctx, dbtest.ProjectHOS, cat.Routes, cat.Sources)
	if err != nil || !seeded {
		t.Fatalf("first seed: %v %v", seeded, err)
	}
	if again, err := store.SeedCatalog(ctx, dbtest.ProjectHOS, cat.Routes, cat.Sources); err != nil || again {
		t.Fatalf("second seed: %v %v", again, err)
	}
	routes, err := store.ListRoutes(ctx, dbtest.ProjectHOS)
	if err != nil || len(routes) != 8 {
		t.Fatalf("routes %d err %v", len(routes), err)
	}
	lead := 2500
	upd := voice.Route{Dest: "12345-deepl", Features: []string{"translation"}, Languages: []string{"en"}, CostClass: "low", GreetingLeadInMs: &lead}
	if err := store.UpdateRoute(ctx, dbtest.ProjectHOS, upd); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateRoute(ctx, dbtest.ProjectHOS, voice.Route{Dest: "nope", CostClass: "low"}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("update unknown: %v", err)
	}
	if err := store.CreateRoute(ctx, dbtest.ProjectHOS, upd); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("create duplicate: %v", err)
	}
	routes, _ = store.ListRoutes(ctx, dbtest.ProjectHOS)
	for _, r := range routes {
		if r.Dest == "12345-deepl" && (r.CostClass != "low" || r.GreetingLeadInMs == nil || *r.GreetingLeadInMs != 2500) {
			t.Errorf("updated route %+v", r)
		}
	}
	src := voice.ArtifactSource{Source: "EMPATHY", ObjectSuffix: "_empathy", WellKnownPaths: []voice.WellKnownPath{{Path: "score", ValueType: "int"}}}
	if err := store.CreateArtifactSource(ctx, dbtest.ProjectHOS, src); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateArtifactSource(ctx, dbtest.ProjectHOS, src); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("duplicate source: %v", err)
	}
	sources, err := store.ListArtifactSources(ctx, dbtest.ProjectHOS)
	if err != nil || len(sources) != 5 {
		t.Fatalf("sources %d err %v", len(sources), err)
	}
	if other := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantTwo, "")); true {
		if rs, _ := store.ListRoutes(other, dbtest.ProjectHOS); len(rs) != 0 {
			t.Errorf("another tenant sees %d routes", len(rs))
		}
	}
}
