package models_test

import (
	"context"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
)

func routeOf(project, logical, provider, model string) models.Route {
	return models.Route{ProjectID: project, Logical: logical, Provider: provider, Model: model}
}

func TestModels_AC6_ResolutionOrder(t *testing.T) {
	store := models.NewMemoryRouteStore(
		routeOf("", models.QAJudge, models.ProviderMock, "platform-judge"),
		routeOf("", models.QAPlanner, models.ProviderMock, "platform-planner"),
		routeOf(project, models.QAJudge, models.ProviderOpenAI, "project-judge"),
		routeOf("other-project", models.QAJudge, models.ProviderAnthropic, "someone-elses"),
	)
	res := models.NewResolver(store, models.Config{Provider: models.ProviderBifrost})
	ctx := context.Background()

	cases := []struct {
		name, project, logical, wantModel, wantSource string
	}{
		{"project row beats platform row", project, models.QAJudge, "project-judge", models.SourceProject},
		{"platform row when the project has none", project, models.QAPlanner, "platform-planner", models.SourcePlatform},
		{"another project's row is never used", "p3", models.QAJudge, "platform-judge", models.SourcePlatform},
		{"environment default when no row exists", project, models.QAAuthor, models.QAAuthor, models.SourceEnv},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := res.Resolve(ctx, c.project, c.logical)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			mustEqual(t, "model", got.Model, c.wantModel)
			mustEqual(t, "source", got.Source, c.wantSource)
		})
	}

	envRoute, _ := res.Resolve(ctx, project, models.QAAuthor)
	mustEqual(t, "env provider", envRoute.Provider, models.ProviderBifrost)
}

func TestModels_AC6_NoRouteAnywhereIsAnError(t *testing.T) {
	res := models.NewResolver(models.NewMemoryRouteStore(), models.Config{})
	if _, err := res.Resolve(context.Background(), project, models.QAJudge); !errors.Is(err, models.ErrNoRoute) {
		t.Fatalf("err = %v, want ErrNoRoute", err)
	}
	bad := models.NewResolver(nil, models.Config{Provider: "nonsense"})
	if _, err := bad.Resolve(context.Background(), project, models.QAJudge); !errors.Is(err, models.ErrNoRoute) {
		t.Fatalf("unknown env provider: err = %v, want ErrNoRoute", err)
	}
}

func TestModels_AC6_EffectiveListsLogicalsInOrder(t *testing.T) {
	store := models.NewMemoryRouteStore(
		routeOf("", models.QAEmbed, models.ProviderMock, "e"),
		routeOf(project, models.QAJudge, models.ProviderMock, "j"),
		routeOf("", models.QAPlanner, models.ProviderMock, "p"),
	)
	got, err := models.NewResolver(store, models.Config{}).Effective(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, r := range got {
		order = append(order, r.Logical)
	}
	want := []string{models.QAPlanner, models.QAJudge, models.QAEmbed}
	if len(order) != len(want) {
		t.Fatalf("effective = %v, want %v", order, want)
	}
	for i := range want {
		mustEqual(t, "logical", order[i], want[i])
	}
}

func TestModels_AC6_ReplaceRoutesTouchesOnlyTheProject(t *testing.T) {
	store := models.NewMemoryRouteStore(
		routeOf("", models.QAJudge, models.ProviderMock, "platform"),
		routeOf(project, models.QAJudge, models.ProviderMock, "old"),
		routeOf("p2", models.QAJudge, models.ProviderMock, "p2-row"),
	)
	ctx := context.Background()
	if err := store.ReplaceRoutes(ctx, project, []models.Route{routeOf("", models.QAPlanner, models.ProviderOllama, "new")}); err != nil {
		t.Fatal(err)
	}
	rows, _ := store.Routes(ctx, project)
	got := map[string]string{}
	for _, r := range rows {
		got[r.ProjectID+"/"+r.Logical] = r.Model
	}
	want := map[string]string{"/" + models.QAJudge: "platform", project + "/" + models.QAPlanner: "new"}
	if len(got) != len(want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	for k, v := range want {
		mustEqual(t, k, got[k], v)
	}
	if err := store.ReplaceRoutes(ctx, "", nil); err == nil {
		t.Fatal("replacing the platform rows must be refused")
	}
}

func TestModels_AC6_RouteValidation(t *testing.T) {
	temp := 3.0
	bad := []models.Route{
		{Logical: "qa-nope", Provider: models.ProviderMock, Model: "m"},
		{Logical: models.QAJudge, Provider: "skynet", Model: "m"},
		{Logical: models.QAJudge, Provider: models.ProviderMock},
		{Logical: models.QAJudge, Provider: models.ProviderMock, Model: "m", MaxTokens: -1},
		{Logical: models.QAJudge, Provider: models.ProviderMock, Model: "m", PriceInMicrosPer1k: -1},
		{Logical: models.QAJudge, Provider: models.ProviderMock, Model: "m", Temperature: &temp},
	}
	for i, r := range bad {
		if err := r.Validate(); err == nil {
			t.Errorf("case %d: %+v validated", i, r)
		}
	}
	if err := (models.Route{Logical: models.QAJudge, Provider: models.ProviderMock, Model: "m"}).Validate(); err != nil {
		t.Fatalf("a good route: %v", err)
	}
}

func TestModels_AC6_ContextWindowsAndNames(t *testing.T) {
	want := map[string]int{
		models.QAPlanner: 200_000, models.QAJudge: 64_000, models.QAAuthor: 200_000, models.QAAnalyst: 200_000,
		models.QAVoiceWriter: 200_000, models.QAResearcher: 200_000, models.QAExplorer: 200_000, models.QAEmbed: 0,
	}
	mustEqual(t, "logical count", len(models.Logicals), len(want))
	for logical, window := range want {
		if !models.IsLogical(logical) {
			t.Errorf("%s is not a logical model", logical)
		}
		mustEqual(t, logical+" window", models.ContextWindow(logical), window)
	}
}

func TestModels_AC6_ConfigFromEnv(t *testing.T) {
	env := map[string]string{
		models.EnvProvider: " bifrost ", models.EnvEndpoint: "http://bifrost:8080", models.EnvAPIKeyRef: "store:model",
		models.EnvRunBudgetMicros: "12000000", models.EnvDebugDump: "/tmp/dump", models.EnvQAEnv: "dev",
	}
	cfg := models.ConfigFromEnv(func(k string) string { return env[k] })
	mustEqual(t, "provider", cfg.Provider, "bifrost")
	mustEqual(t, "endpoint", cfg.Endpoint, "http://bifrost:8080")
	mustEqual(t, "key ref", cfg.APIKeyRef, "store:model")
	mustEqual(t, "budget", cfg.RunBudgetMicros, int64(12_000_000))
	mustEqual(t, "dump", cfg.DebugDumpDir, "/tmp/dump")
	mustEqual(t, "env", cfg.Env, "dev")

	for _, raw := range []string{"", "abc", "-5", "0"} {
		cfg := models.ConfigFromEnv(func(k string) string {
			if k == models.EnvRunBudgetMicros {
				return raw
			}
			return ""
		})
		mustEqual(t, "budget fallback for "+raw, cfg.RunBudgetMicros, models.DefaultRunBudgetMicros)
	}
}
