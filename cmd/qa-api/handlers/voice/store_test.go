package voice

import (
	"context"
	"errors"
	"slices"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func timeline(name, route string) common.VoiceScenario {
	return common.VoiceScenario{
		Name: name, Route: route, ACIDs: []string{"AC-1"},
		Languages: &common.VoiceLanguages{Caller: "en-US", Agent: "en-US"},
		Turns:     []common.VoiceTurn{{Party: "caller", Lang: "en-US", Text: "hello"}, {Party: "agent", Lang: "en-US", Text: "hi", GapMs: 200}},
		Expectations: []common.VoiceExpectation{
			{Source: "TRANSCRIPT", Location: "elements[].text", Op: "ContainsI", Expected: []byte(`"hello"`), ACID: "AC-1"},
		},
	}
}

// storeSuite is the behaviour every Store has: the in-memory one and the
// Postgres one run the same cases. other is a second project of the same tenant.
func storeSuite(t *testing.T, ctx context.Context, s Store, project, other string) {
	t.Helper()

	t.Run("scenarios", func(t *testing.T) {
		var ids []string
		for _, name := range []string{"a", "b", "c"} {
			id := common.NewID()
			ids = append(ids, id)
			sc := Scenario{ID: id, ProjectID: project, Name: name, Route: "r1", Status: StatusDraft, Timeline: timeline(name, "r1")}
			sc.Timeline.ID = id
			if err := s.CreateScenario(ctx, sc); err != nil {
				t.Fatal(err)
			}
		}
		slices.Sort(ids)

		page, next, err := s.ListScenarios(ctx, project, "", 2)
		if err != nil || len(page) != 2 || next != page[1].ID || page[0].ID != ids[0] || page[1].ID != ids[1] {
			t.Fatalf("page 1 = %v next %q err %v", page, next, err)
		}
		page, next, err = s.ListScenarios(ctx, project, next, 2)
		if err != nil || len(page) != 1 || next != "" || page[0].ID != ids[2] {
			t.Fatalf("page 2 = %v next %q err %v", page, next, err)
		}
		if got, _, _ := s.ListScenarios(ctx, other, "", 10); len(got) != 0 {
			t.Errorf("another project lists %d scenarios", len(got))
		}

		got, err := s.GetScenario(ctx, project, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		if got.Route != "r1" || got.Status != StatusDraft || len(got.Timeline.Turns) != 2 || got.Timeline.Turns[1].GapMs != 200 ||
			got.Timeline.Expectations[0].ACID != "AC-1" || got.Timeline.Languages.Caller != "en-US" || got.WavKey != "" || got.LastRunID != "" {
			t.Errorf("round trip = %+v", got)
		}
		if _, err := s.GetScenario(ctx, other, ids[0]); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("a scenario of another project: %v", err)
		}

		got.Status, got.WavKey, got.TemplateKey = StatusCompiled, "voice/k.wav", "voice/k.json"
		if err := s.UpdateScenario(ctx, got); err != nil {
			t.Fatal(err)
		}
		got, _ = s.GetScenario(ctx, project, ids[0])
		if got.Status != StatusCompiled || got.WavKey != "voice/k.wav" || got.TemplateKey != "voice/k.json" {
			t.Errorf("after update = %+v", got)
		}
		got.Status, got.WavKey, got.TemplateKey = StatusDraft, "", ""
		if err := s.UpdateScenario(ctx, got); err != nil {
			t.Fatal(err)
		}
		if got, _ = s.GetScenario(ctx, project, ids[0]); got.WavKey != "" || got.TemplateKey != "" {
			t.Errorf("keys were not cleared: %+v", got)
		}
		missing := got
		missing.ID = common.NewID()
		if err := s.UpdateScenario(ctx, missing); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("update of a missing scenario: %v", err)
		}

		if err := s.DeleteScenario(ctx, other, ids[0]); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("delete from another project: %v", err)
		}
		if err := s.DeleteScenario(ctx, project, ids[0]); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetScenario(ctx, project, ids[0]); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("after delete: %v", err)
		}
	})

	t.Run("routes", func(t *testing.T) {
		r := Route{Dest: "r1", Features: []string{"translation"}, Languages: []string{"en", "es"}, Vendors: []string{"deepl"},
			RequiredSecrets: []string{"S"}, EnabledIn: []string{"ci"}, CostClass: "low", GreetingLeadInMs: 2500, Notes: "n"}
		if err := s.CreateRoute(ctx, project, r); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateRoute(ctx, project, r); !errors.Is(err, ports.ErrConflict) {
			t.Errorf("duplicate route: %v", err)
		}
		if err := s.CreateRoute(ctx, other, r); err != nil {
			t.Errorf("the same dest in another project: %v", err)
		}
		got, err := s.GetRoute(ctx, project, "r1")
		if err != nil || got.CostClass != "low" || got.GreetingLeadInMs != 2500 || got.Notes != "n" ||
			!slices.Equal(got.Languages, []string{"en", "es"}) || !slices.Equal(got.RequiredSecrets, []string{"S"}) {
			t.Fatalf("route = %+v %v", got, err)
		}
		r.Features, r.CostClass, r.GreetingLeadInMs, r.Notes = []string{"translation", "glossary"}, "high", 0, ""
		if err := s.UpdateRoute(ctx, project, r); err != nil {
			t.Fatal(err)
		}
		got, _ = s.GetRoute(ctx, project, "r1")
		if got.CostClass != "high" || len(got.Features) != 2 || got.GreetingLeadInMs != 0 || got.Notes != "" {
			t.Errorf("after update = %+v", got)
		}
		r.Dest = "nope"
		if err := s.UpdateRoute(ctx, project, r); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("update of a missing route: %v", err)
		}
		if _, err := s.GetRoute(ctx, project, "nope"); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("get of a missing route: %v", err)
		}
		if list, _ := s.ListRoutes(ctx, project); len(list) != 1 || list[0].Dest != "r1" {
			t.Errorf("list = %+v", list)
		}
	})

	t.Run("sources", func(t *testing.T) {
		src := Source{Source: "STATS", ObjectSuffix: "_stats", Required: true, FieldMap: map[string]string{"errors": "int"}, WellKnownPaths: []string{"errors", "legs"}, SampleKey: "s.json"}
		if err := s.CreateSource(ctx, project, src); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateSource(ctx, project, src); !errors.Is(err, ports.ErrConflict) {
			t.Errorf("duplicate source: %v", err)
		}
		list, err := s.ListSources(ctx, project)
		if err != nil || len(list) != 1 || list[0].FieldMap["errors"] != "int" || !list[0].Required || list[0].SampleKey != "s.json" ||
			!slices.Equal(list[0].WellKnownPaths, []string{"errors", "legs"}) {
			t.Fatalf("sources = %+v %v", list, err)
		}
		if got, _ := s.ListSources(ctx, other); len(got) != 0 {
			t.Errorf("another project lists %d sources", len(got))
		}
	})
}

func seedSuite(t *testing.T, ctx context.Context, s Store, fresh string) {
	t.Helper()
	routes, sources, err := loadSeed(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	did, err := s.Seed(ctx, fresh, routes, sources)
	if err != nil || !did {
		t.Fatalf("first seed = %v, %v", did, err)
	}
	did, err = s.Seed(ctx, fresh, routes, sources)
	if err != nil || did {
		t.Fatalf("second seed = %v, %v", did, err)
	}
	gotR, _ := s.ListRoutes(ctx, fresh)
	gotS, _ := s.ListSources(ctx, fresh)
	if len(gotR) != len(routes) || len(gotS) != len(sources) {
		t.Fatalf("seeded %d routes and %d sources, want %d and %d", len(gotR), len(gotS), len(routes), len(sources))
	}
	for i := range routes {
		if gotR[i].Dest != routes[i].Dest {
			t.Errorf("route %d = %s, want %s: seed order is lost", i, gotR[i].Dest, routes[i].Dest)
		}
	}
}

func TestVoice_MemStoreSuite(t *testing.T) {
	s := NewMemStore()
	ctx := context.Background()
	storeSuite(t, ctx, s, "p-hos", "p-loom")
	seedSuite(t, ctx, NewMemStore(), "p-hos")
}
