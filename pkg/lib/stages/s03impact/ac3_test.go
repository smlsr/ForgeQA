package s03impact

import (
	"context"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

func billingRepo(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/shop\n\ngo 1.23\n")
	writeFile(t, base, "cmd/billing/main.go", "package main\n\nfunc main() { Invoice() }\n\nfunc Invoice() {}\n")
	writeFile(t, base, "cmd/payments/main.go", "package main\n\nfunc main() {}\n")
	return newRepo(t, base, "feature/billing", func(dir string) {
		writeFile(t, dir, "cmd/billing/main.go", "package main\n\nfunc main() { Invoice() }\n\nfunc Invoice() { _ = 1 }\n")
	})
}

var shopAreas = []AreaRule{
	{Slug: "billing", Title: "Billing", PathGlobs: []string{"cmd/billing/**"}},
	{Slug: "payments", Title: "Payments", PathGlobs: []string{"cmd/payments/**"}},
}

func TestS03_AC3_areaRulesAndModelProposal(t *testing.T) {
	dir := billingRepo(t)
	tracker := fakes.NewTracker().OnGetIssue("FQA-9", common.RawIssue{Summary: "Invoice rounding", Labels: []string{"bug"}})
	models := &stubModels{areas: `{"tags":[{"area":"payments","confidence":0.4},{"area":"billing","confidence":0.95},{"area":"ghost","confidence":0.9}]}`}
	e := newEnv("feature/billing")
	e.deps.Tracker, e.deps.Models = tracker, models
	out, so := e.stage(t, Options{Source: gitSource(dir), Areas: staticAreas(shopAreas)})

	if len(out.Areas.Applied) != 1 {
		t.Fatalf("applied = %+v, want only billing", out.Areas.Applied)
	}
	got := out.Areas.Applied[0]
	if got.Area != "billing" || got.Confidence != 1.0 || got.Source != common.DecisionSourceRule {
		t.Errorf("billing = %+v, want source rule confidence 1.0", got)
	}
	if len(out.Areas.Proposed) != 1 || out.Areas.Proposed[0].Area != "payments" || out.Areas.Proposed[0].Confidence != 0.4 || out.Areas.Proposed[0].Source != common.DecisionSourceModel {
		t.Errorf("proposed = %+v, want payments 0.4 from the model", out.Areas.Proposed)
	}
	issue, err := tracker.GetIssue(context.Background(), "FQA-9")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(issue.Labels, "area:billing", "bug") {
		t.Errorf("labels = %v, want area:billing added and bug kept", issue.Labels)
	}
	if contains(issue.Labels, "area:payments") || contains(issue.Labels, "area:ghost") {
		t.Errorf("a proposed or unknown tag must not become a label: %v", issue.Labels)
	}
	if so.CostUSDMicros == 0 {
		t.Error("the model calls must be costed")
	}
	if n := models.count("product areas"); n != 1 {
		t.Errorf("area model calls = %d, want 1 for the one unmatched area", n)
	}
}

func TestS03_AC3_aConfidentModelTagIsApplied(t *testing.T) {
	dir := billingRepo(t)
	tracker := fakes.NewTracker().OnGetIssue("FQA-9", common.RawIssue{Summary: "x"})
	e := newEnv("feature/billing")
	e.deps.Tracker = tracker
	e.deps.Models = &stubModels{areas: `{"tags":[{"area":"payments","confidence":0.8}]}`}
	out, _ := e.stage(t, Options{Source: gitSource(dir), Areas: staticAreas(shopAreas), Components: map[string]string{"billing": "Billing API"}})
	if len(out.Areas.Applied) != 2 || out.Areas.Applied[1].Area != "payments" || out.Areas.Applied[1].Source != common.DecisionSourceModel {
		t.Errorf("applied = %+v", out.Areas.Applied)
	}
	issue, _ := tracker.GetIssue(context.Background(), "FQA-9")
	if !contains(issue.Labels, "area:billing", "area:payments") {
		t.Errorf("labels = %v", issue.Labels)
	}
	if comps, _ := issue.Fields["components"].([]string); !equalStrings(comps, []string{"Billing API"}) {
		t.Errorf("components = %v, want the configured one", issue.Fields["components"])
	}
}

func TestS03_AC3_labelsAreOnlyAddedAndRerunIsIdempotent(t *testing.T) {
	dir := billingRepo(t)
	tracker := fakes.NewTracker().OnGetIssue("FQA-9", common.RawIssue{Summary: "x", Labels: []string{"area:legacy"}})
	e := newEnv("feature/billing")
	e.deps.Tracker = tracker
	for i := 0; i < 2; i++ {
		e.stage(t, Options{Source: gitSource(dir), Areas: staticAreas(shopAreas)})
	}
	issue, _ := tracker.GetIssue(context.Background(), "FQA-9")
	if !equalStrings(sortedUnique(issue.Labels), []string{"area:billing", "area:legacy"}) || len(issue.Labels) != 2 {
		t.Errorf("labels = %v: area:legacy must stay and area:billing must appear once", issue.Labels)
	}
}

func TestS03_AC3_dryRunWritesNothing(t *testing.T) {
	dir := billingRepo(t)
	tracker := fakes.NewTracker().OnGetIssue("FQA-9", common.RawIssue{Summary: "x"})
	e := newEnv("feature/billing")
	e.deps.Tracker = tracker
	out, _ := e.stage(t, Options{Source: gitSource(dir), Areas: staticAreas(shopAreas), DryRun: true})
	if len(out.Areas.Applied) != 1 {
		t.Fatalf("applied = %+v", out.Areas.Applied)
	}
	if issue, _ := tracker.GetIssue(context.Background(), "FQA-9"); len(issue.Labels) != 0 {
		t.Errorf("a dry run wrote labels %v", issue.Labels)
	}
}

func TestS03_AC3_rulesMatchSymbolsOpenAPITagsAndKeywords(t *testing.T) {
	rules := []AreaRule{
		{Slug: "orders", SymbolPrefixes: []string{"GetOrd"}},
		{Slug: "tagged", OpenAPITags: []string{"Orders"}},
		{Slug: "kw", Keywords: []string{"invoice rounding"}},
		{Slug: "none", PathGlobs: []string{"zzz/**"}, Keywords: []string{"unrelated"}},
	}
	tags, left := tagByRules(rules, areaFacts{Paths: []string{"a.go"}, Symbols: []string{"GetOrder"}, Tags: []string{"orders"}, Text: "Fix the Invoice Rounding bug"})
	got := map[string]float64{}
	for _, tg := range tags.Applied {
		got[tg.Area] = tg.Confidence
	}
	if got["orders"] != RuleConfidence || got["tagged"] != RuleConfidence || got["kw"] != KeywordConfidence || len(got) != 3 {
		t.Errorf("applied = %v", got)
	}
	if len(left) != 1 || left[0].Slug != "none" {
		t.Errorf("left = %+v", left)
	}
	if _, ok := tagByRulesWord("invoicing"); ok {
		t.Error("a keyword must match whole words only")
	}
}

func tagByRulesWord(text string) (string, bool) {
	tags, _ := tagByRules([]AreaRule{{Slug: "kw", Keywords: []string{"invoice"}}}, areaFacts{Text: text})
	return "", len(tags.Applied) > 0
}

func TestS03_AC3_areasYamlParsesBothRuleShapes(t *testing.T) {
	rules, err := ParseAreaRules([]byte(`areas:
  - slug: ui-shared
    title: Shared
    rules:
      - path: "src/components/**"
  - slug: routing
    component: Routing
    rules: { paths: ["internal/routing/**"], openapiTags: [routing], keywords: [route, queue] }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 || rules[0].PathGlobs[0] != "src/components/**" {
		t.Fatalf("rules = %+v", rules)
	}
	r := rules[1]
	if r.Component != "Routing" || len(r.PathGlobs) != 1 || len(r.OpenAPITags) != 1 || len(r.Keywords) != 2 {
		t.Errorf("routing = %+v", r)
	}
	jr, err := RuleFromJSON("billing", "Billing", []byte(`[{"pathGlobs":["cmd/billing/**"],"keywords":["invoice"]}]`))
	if err != nil || len(jr.PathGlobs) != 1 || len(jr.Keywords) != 1 {
		t.Errorf("RuleFromJSON = %+v, %v", jr, err)
	}
	if _, err := ParseAreaRules([]byte("areas: [")); err == nil {
		t.Error("bad YAML must be an error")
	}
}

func TestS03_AC3_areasComeFromTheRepositoryWhenNoLoaderIsSet(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/shop\n\ngo 1.23\n")
	writeFile(t, base, ".forge/qa/areas.yaml", "areas:\n  - slug: billing\n    title: Billing\n    rules:\n      - path: \"cmd/billing/**\"\n")
	writeFile(t, base, "cmd/billing/main.go", "package main\n\nfunc main() {}\n")
	dir := newRepo(t, base, "feature/b", func(dir string) {
		writeFile(t, dir, "cmd/billing/main.go", "package main\n\nfunc main() { _ = 1 }\n")
	})
	e := newEnv("feature/b")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if len(out.Areas.Applied) != 1 || out.Areas.Applied[0].Area != "billing" {
		t.Errorf("applied = %+v", out.Areas.Applied)
	}
}

func TestS03_AC3_yamlAreaComponentIsWrittenWhenNoLoaderIsSet(t *testing.T) {
	base := t.TempDir()
	writeFile(t, base, "go.mod", "module example.com/shop\n\ngo 1.23\n")
	writeFile(t, base, ".forge/qa/areas.yaml", "areas:\n  - slug: billing\n    title: Billing\n    component: Billing API\n    rules:\n      - path: \"cmd/billing/**\"\n")
	writeFile(t, base, "cmd/billing/main.go", "package main\n\nfunc main() {}\n")
	dir := newRepo(t, base, "feature/b", func(dir string) {
		writeFile(t, dir, "cmd/billing/main.go", "package main\n\nfunc main() { _ = 1 }\n")
	})
	tracker := fakes.NewTracker().OnGetIssue("FQA-9", common.RawIssue{Summary: "x"})
	e := newEnv("feature/b")
	e.deps.Tracker = tracker
	e.stage(t, Options{Source: gitSource(dir)})
	issue, _ := tracker.GetIssue(context.Background(), "FQA-9")
	if comps, _ := issue.Fields["components"].([]string); !equalStrings(comps, []string{"Billing API"}) {
		t.Errorf("components = %v, want the YAML component Billing API", issue.Fields["components"])
	}

	e2 := newEnv("feature/b")
	tracker2 := fakes.NewTracker().OnGetIssue("FQA-9", common.RawIssue{Summary: "x"})
	e2.deps.Tracker = tracker2
	e2.stage(t, Options{Source: gitSource(dir), Components: map[string]string{"billing": "Override"}})
	issue2, _ := tracker2.GetIssue(context.Background(), "FQA-9")
	if comps, _ := issue2.Fields["components"].([]string); !equalStrings(comps, []string{"Override"}) {
		t.Errorf("components = %v, want Options.Components to override", issue2.Fields["components"])
	}
}

func TestS03_AC3_aBrokenModelDoesNotFailTheStage(t *testing.T) {
	dir := billingRepo(t)
	for name, m := range map[string]*stubModels{
		"error":    {err: errors.New("provider down")},
		"not json": {areas: "not json", seeds: "nope"},
	} {
		e := newEnv("feature/billing")
		e.deps.Models = m
		out, _ := e.stage(t, Options{Source: gitSource(dir), Areas: staticAreas(shopAreas)})
		if len(out.Areas.Applied) != 1 || len(out.Areas.Proposed) != 0 {
			t.Errorf("%s: areas = %+v", name, out.Areas)
		}
	}
}

func TestS03_AC3_aBudgetStopFailsTheStage(t *testing.T) {
	dir := billingRepo(t)
	e := newEnv("feature/billing")
	e.deps.Models = &stubModels{err: ports.ErrBudgetExceeded}
	st, _ := New(Options{Source: gitSource(dir), Areas: staticAreas(shopAreas)})
	if _, err := st.Run(context.Background(), e.runContext()); !errors.Is(err, ports.ErrBudgetExceeded) {
		t.Errorf("err = %v, want ErrBudgetExceeded", err)
	}
}

func TestS03_outputSchemaAcceptsTheModelTagSource(t *testing.T) {
	raw := []byte(`{"impact":{},"areas":{"applied":[{"area":"a","confidence":0.7,"source":"model"}]},"diffAvailable":false,"apiBreaking":false}`)
	if err := jsonschema.Validate("stage-S03", raw); err != nil {
		t.Error(err)
	}
}
