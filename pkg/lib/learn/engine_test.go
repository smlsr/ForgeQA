package learn_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/learn"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/learn/learntest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func patchDiffs(runs int, tweak string) []learn.AuthoringDiff {
	var out []learn.AuthoringDiff
	for i := 1; i <= runs; i++ {
		out = append(out, learn.AuthoringDiff{
			RunID: fmt.Sprintf("run-%d", i), CaseID: "c1", SkillKey: "gotest-unit", TemplatePath: "templates/api_test.go.tmpl",
			Diff:    "- func Test{{.Name}}(t *testing.T) {\n+ func Test{{.Name}}(t *testing.T) {\n+ \tt.Parallel()\n+ \t" + tweak,
			Content: "func Test{{.Name}}(t *testing.T) {\n\tt.Parallel()\n}\n",
		})
	}
	return out
}

func TestLearn_AC5_patternProposesATemplatePatch(t *testing.T) {
	e := newEnv(t)
	e.src.Diffs[project] = patchDiffs(5, "same change")
	e.src.Diffs[project] = append(e.src.Diffs[project], learn.AuthoringDiff{
		RunID: "run-9", CaseID: "c1", SkillKey: "gotest-unit", TemplatePath: "templates/api_test.go.tmpl",
		Diff: "rename every fixture helper to mustLoadFixture across the whole suite", Content: "x",
	})
	rep, err := e.eng.Nightly(ctx)
	if err != nil || len(rep.Created) != 1 {
		t.Fatalf("Nightly = %+v, %v; want one pattern proposal", rep, err)
	}
	p := e.only(learn.KindPattern)
	if len(p.Evidence) != 5 {
		t.Errorf("evidence = %d, want the 5 similar runs (not run-9)", len(p.Evidence))
	}
	tp := p.Draft.TemplatePatch
	if tp == nil || tp.SkillKey != "gotest-unit" || tp.Path != "templates/api_test.go.tmpl" || !strings.Contains(tp.Content, "t.Parallel()") {
		t.Fatalf("template patch = %+v", tp)
	}
	if again, err := e.eng.Nightly(ctx); err != nil || len(again.Created)+len(again.Extended) != 0 {
		t.Errorf("second night = %+v, %v; want no change", again, err)
	}
}

func TestLearn_AC5_patternNeedsFiveRuns(t *testing.T) {
	e := newEnv(t)
	e.src.Diffs[project] = patchDiffs(4, "same change")
	rep, err := e.eng.Nightly(ctx)
	if err != nil || len(rep.Created) != 0 {
		t.Fatalf("Nightly = %+v, %v; want nothing for 4 runs", rep, err)
	}
	e.src.Diffs[project] = append(patchDiffs(4, "same change"), patchDiffs(1, "same change")[0])
	e.src.Diffs[project][4].RunID = "run-1"
	if rep, _ := e.eng.Nightly(ctx); len(rep.Created) != 0 {
		t.Errorf("five diffs from four runs made a proposal")
	}
}

func TestLearn_AC5_humanProposalDraftsAStrategyOrAnOutline(t *testing.T) {
	e := newEnv(t)
	e.models.Replies["qa-planner"] = `{"kind":"strategy","summary":"Never use browser skills for logger tickets","strategy":{"key":"no-browser-for-logger","title":"No browser for logger","status":"active","forbidKinds":["ui"]}}`
	p, err := e.eng.ProposeHuman(ctx, project, "maria", "logger tickets must never load a browser")
	if err != nil {
		t.Fatalf("ProposeHuman: %v", err)
	}
	if p.Kind != learn.KindHuman || p.Status != learn.StatusProposed || p.Draft.StrategyBody == nil {
		t.Fatalf("proposal = %+v", p)
	}
	if b := p.Draft.StrategyBody; b.Key != "no-browser-for-logger" || b.Status != common.StrategyStatusDraft || len(b.ForbidKinds) != 1 {
		t.Errorf("strategy = %+v, want the planner's body forced to draft", b)
	}
	if len(p.Evidence) != 1 || p.Evidence[0].Excerpt != "logger tickets must never load a browser" {
		t.Errorf("evidence = %+v, want the person's words", p.Evidence)
	}
	if got := published(e, bus.TypeStrategyProposed); got != 1 {
		t.Errorf("published %d, want 1", got)
	}

	e.models.Replies["qa-planner"] = `{"kind":"skill_outline","summary":"A skill for gRPC","outline":"Use grpcurl; assert status codes."}`
	again, err := e.eng.ProposeHuman(ctx, project, "maria", "we need a skill for gRPC")
	if err != nil || again.Draft.SkillOutline != "Use grpcurl; assert status codes." || again.ID == p.ID {
		t.Fatalf("outline proposal = %+v, %v", again, err)
	}
}

func TestLearn_AC5_humanProposalRefusesBadInputAndBadDrafts(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct{ project, actor, text string }{{"", "a", "t"}, {project, " ", "t"}, {project, "a", "  "}} {
		if _, err := e.eng.ProposeHuman(ctx, tc.project, tc.actor, tc.text); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("ProposeHuman(%+v) = %v, want ErrInvalid", tc, err)
		}
	}
	for name, reply := range map[string]string{
		"not json":          `nope`,
		"unknown kind":      `{"kind":"poem","summary":"s"}`,
		"strategy missing":  `{"kind":"strategy","summary":"s"}`,
		"outline missing":   `{"kind":"skill_outline","summary":"s"}`,
		"schema violation":  `{"kind":"strategy","summary":"s","strategy":{"key":"k","title":"t","status":"draft","weights":"heavy"}}`,
		"unknown test kind": `{"kind":"strategy","summary":"s","strategy":{"key":"k","title":"t","status":"draft","forbidKinds":["telepathy"]}}`,
	} {
		e.models.Replies["qa-planner"] = reply
		if _, err := e.eng.ProposeHuman(ctx, project, "maria", "something"); !errors.Is(err, ports.ErrInvalidJSON) {
			t.Errorf("%s: err = %v, want ErrInvalidJSON", name, err)
		}
	}
	if got := len(e.proposals("")); got != 0 {
		t.Errorf("%d proposals saved from bad drafts", got)
	}
	e.models.CompleteErr = ports.ErrBudgetExceeded
	if _, err := e.eng.ProposeHuman(ctx, project, "maria", "something"); !errors.Is(err, ports.ErrBudgetExceeded) {
		t.Errorf("model failure = %v, want the budget error to surface", err)
	}
}

func TestLearn_AC5_dedupeRulesForOpenApprovedAndRejected(t *testing.T) {
	e := newEnv(t)
	gap := func(caseID string) error {
		return e.eng.ProposeGap(ctx, strategiesGap(caseID))
	}
	if err := gap("c1"); err != nil {
		t.Fatal(err)
	}
	first := e.only(learn.KindGap)
	if err := gap("c1"); err != nil || len(e.proposals(learn.KindGap)) != 1 {
		t.Fatalf("same evidence twice: %v, %d proposals", err, len(e.proposals(learn.KindGap)))
	}

	if _, err := e.eng.Decide(ctx, project, first.ID, learn.Decision{Action: learn.ActionReject, Actor: "maria", Comment: "not now"}); err != nil {
		t.Fatal(err)
	}
	if err := gap("c1"); err != nil || len(e.proposals(learn.KindGap)) != 1 {
		t.Fatalf("rejected proposal must block the same evidence: %v, %d proposals", err, len(e.proposals(learn.KindGap)))
	}
	if err := gap("c2"); err != nil || len(e.proposals(learn.KindGap)) != 2 {
		t.Fatalf("new evidence after a rejection must open a new proposal: %v, %d proposals", err, len(e.proposals(learn.KindGap)))
	}
	second := e.proposals(learn.KindGap)[1]
	if _, err := e.eng.Decide(ctx, project, second.ID, learn.Decision{Action: learn.ActionApprove, Actor: "maria"}); err != nil {
		t.Fatal(err)
	}
	if err := gap("c3"); err != nil || len(e.proposals(learn.KindGap)) != 2 {
		t.Fatalf("an approved proposal blocks its signature: %v, %d proposals", err, len(e.proposals(learn.KindGap)))
	}
}

func TestLearn_AC5_proposalsAreSeparatePerProject(t *testing.T) {
	e := newEnv(t)
	g := strategiesGap("c1")
	if err := e.eng.ProposeGap(ctx, g); err != nil {
		t.Fatal(err)
	}
	g.ProjectID = other
	if err := e.eng.ProposeGap(ctx, g); err != nil {
		t.Fatal(err)
	}
	if e.store.Count(project, learn.KindGap) != 1 || e.store.Count(other, learn.KindGap) != 1 {
		t.Errorf("each project should hold its own gap proposal")
	}
	p := e.only(learn.KindGap)
	if _, err := e.eng.Decide(ctx, other, p.ID, learn.Decision{Action: learn.ActionApprove, Actor: "maria"}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("deciding another project's proposal = %v, want ErrNotFound", err)
	}
}

func TestLearn_AC5_evidenceIsRedactedAndShort(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("x", 500)
	e.src.Fails[project] = failures(common.ClassEnvironment, "login failed Authorization: Bearer fake-token-for-leak-test "+long, "run-1", "run-2", "run-3", "run-4", "run-5")
	if _, err := e.eng.OnRunFinished(ctx, run("run-5")); err != nil {
		t.Fatal(err)
	}
	p := e.only(learn.KindFailurePattern)
	for _, text := range []string{p.Draft.Memory.Body, p.Draft.StrategyNote, p.Draft.Summary, p.Draft.Facts["signature"], p.Draft.Signature} {
		if strings.Contains(strings.ToLower(text), "fake-token-for-leak-test") {
			t.Errorf("draft text leaks a bearer token: %q", text)
		}
	}
	for _, ev := range p.Evidence {
		if strings.Contains(ev.Excerpt, "fake-token-for-leak-test") {
			t.Errorf("excerpt leaks a bearer token: %q", ev.Excerpt)
		}
		if n := len([]rune(ev.Excerpt)); n > 200 {
			t.Errorf("excerpt has %d characters, want at most 200", n)
		}
	}
}

func TestLearn_AC5_nightlyKeepsGoingAfterAFailingProject(t *testing.T) {
	e := newEnv(t)
	e.src.ProjectIDs = []string{project, other}
	e.src.Fails[other] = failures(common.ClassEnvironment, "connection refused 10.0.0.1:5432", "run-1", "run-2", "run-3", "run-4", "run-5")
	e.src.Verifier[project] = []learn.VerifierUse{
		sipUse("run-1", "sip-header-diff", "One."), sipUse("run-2", "sip-header-diff-v2", "Two."), sipUse("run-3", "sip-header-diff-v3", "Three."),
	}
	e.models.CompleteErr = errors.New("planner down")
	rep, err := e.eng.Nightly(ctx)
	if err == nil || !strings.Contains(err.Error(), "planner down") {
		t.Fatalf("Nightly error = %v, want the planner failure", err)
	}
	if len(rep.Created) != 1 || rep.Created[0].ProjectID != other {
		t.Errorf("created = %+v, want the failure pattern of the second project", rep.Created)
	}
	if e.store.Count(project, "") != 0 {
		t.Errorf("a failed draft must not leave a proposal")
	}
}

func TestLearn_AC5_sourceFailuresAreReported(t *testing.T) {
	e := newEnv(t)
	e.src.Err = errors.New("history offline")
	if _, err := e.eng.OnRunFinished(ctx, run("run-1")); err == nil || !strings.Contains(err.Error(), "history offline") {
		t.Errorf("OnRunFinished = %v, want the source error", err)
	}
	if _, err := e.eng.Nightly(ctx); err == nil {
		t.Errorf("Nightly succeeded with an offline source")
	}
}

func TestLearn_AC5_storeFailureStopsBeforeAnnouncing(t *testing.T) {
	e := newEnv(t)
	e.store.SaveErr = errors.New("db down")
	if err := e.eng.ProposeGap(ctx, strategiesGap("c1")); err == nil {
		t.Fatal("ProposeGap succeeded with the store down")
	}
	if published(e, bus.TypeStrategyProposed) != 0 || len(e.notifier.Messages()) != 0 {
		t.Errorf("announced a proposal that was not saved")
	}
}

func TestLearn_AC5_busAndNotifierFailuresDoNotUndoTheProposal(t *testing.T) {
	e := newEnv(t)
	e.notifier.FailWith("Send", errors.New("slack down"))
	if err := e.eng.ProposeGap(ctx, strategiesGap("c1")); err != nil {
		t.Fatalf("ProposeGap: %v; the proposal is saved and the notice is best effort", err)
	}
	if e.store.Count(project, learn.KindGap) != 1 {
		t.Errorf("proposal lost")
	}
}

func TestLearn_AC5_newReportsEveryMissingCollaborator(t *testing.T) {
	_, err := learn.New(learn.Deps{}, learn.Options{})
	if !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), "Store") || !strings.Contains(err.Error(), "Source") {
		t.Fatalf("New(empty) = %v, want ErrInvalid naming Store and Source", err)
	}
	eng, err := learn.New(learn.Deps{Store: learntest.NewStore(), Source: learntest.NewSource()}, learn.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.ProposeHuman(ctx, project, "a", "t"); !errors.Is(err, learn.ErrNotConfigured) {
		t.Errorf("ProposeHuman without Models = %v, want ErrNotConfigured", err)
	}
	if _, err := eng.OnRunFinished(ctx, common.Run{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("OnRunFinished(empty run) = %v, want ErrInvalid", err)
	}
	if _, err := eng.NightlyProject(ctx, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("NightlyProject(\"\") = %v, want ErrInvalid", err)
	}
}
