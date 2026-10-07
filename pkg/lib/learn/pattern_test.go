package learn

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func goTemplate(n int) string {
	return fmt.Sprintf(`package api_test

func TestSearch%d(t *testing.T) {
	srv := newServer(t, %d)
	resp := srv.Get("/v1/items/%d")
	if resp.Code != 200 {
		t.Fatalf("code = %%d, want %%d", resp.Code, 200)
	}
	assertBody(t, resp, "item-%d")
}
`, n, n, n, n)
}

func authoring(runID string, n int) RunFinished {
	return RunFinished{Run: run(runID), Authored: []AuthoredTemplate{{
		CaseID: "c-1", SkillKey: "gotest-unit", Path: fmt.Sprintf("api/search%d_test.go", n), Template: goTemplate(n),
	}}}
}

func TestLearn_Pattern_fiveRunsWithTheSameStructureProposeATemplatePatch(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 1; i <= 4; i++ {
		if _, err := r.OnRunFinished(ctx, authoring(fmt.Sprintf("run-%d", i), i)); err != nil {
			t.Fatal(err)
		}
	}
	if created, err := r.Nightly(ctx, projectID); err != nil || len(created) != 0 {
		t.Fatalf("4 runs: Nightly = %v, %v; want nothing", created, err)
	}
	other := RunFinished{Run: run("run-5"), Authored: []AuthoredTemplate{{CaseID: "c-1", SkillKey: "gotest-unit", Path: "x_test.go", Template: "func TestOther(t *testing.T) {\n\tdoSomethingCompletely(different)\n}\n"}}}
	if _, err := r.OnRunFinished(ctx, other); err != nil {
		t.Fatal(err)
	}
	if created, _ := r.Nightly(ctx, projectID); len(created) != 0 {
		t.Fatalf("a different structure in run 5 completed the pattern: %v", created)
	}
	if _, err := r.OnRunFinished(ctx, authoring("run-6", 6)); err != nil {
		t.Fatal(err)
	}
	created, err := r.Nightly(ctx, projectID)
	if err != nil || len(created) != 1 {
		t.Fatalf("5 similar runs: Nightly = %v, %v; want one proposal", created, err)
	}
	p := created[0]
	if p.Kind != KindPattern || len(p.Evidence) != 5 || p.Draft.SkillKey != "gotest-unit" {
		t.Fatalf("proposal = %+v", p)
	}
	patch := p.Draft.TemplatePatch
	if patch == nil || patch.Path != "skills/gotest-unit/templates/search1_test.go.tmpl" {
		t.Fatalf("patch = %+v", patch)
	}
	if !strings.Contains(patch.Content, `resp := srv.Get("_")`) || strings.Contains(patch.Content, "item-3") || !strings.Contains(patch.Content, "newServer(t, N)") {
		t.Errorf("patch content keeps literals or loses structure:\n%s", patch.Content)
	}
	if n := len(r.bus.EventsOfType(bus.TypeStrategyProposed)); n != 1 {
		t.Errorf("published %d times, want 1", n)
	}
	if again, _ := r.Nightly(ctx, projectID); len(again) != 0 {
		t.Errorf("repeat Nightly created %d proposals, want a dedupe", len(again))
	}
}

func TestLearn_Pattern_structureIgnoresLiteralsAndBlankLines(t *testing.T) {
	a := templateLines("x := call(\"a\", 1)\n\n  y := 'b'\n")
	b := templateLines("x := call(\"zzz\", 42.5)\ny := 'q'")
	if strings.Join(a, "|") != strings.Join(b, "|") {
		t.Errorf("structures differ: %q vs %q", a, b)
	}
	if jaccard(nil, a) != 0 || jaccard(a, a) != 1 {
		t.Error("jaccard bounds")
	}
}
