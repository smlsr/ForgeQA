package learn_test

import (
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/learn"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func approve(actor string) learn.Decision {
	return learn.Decision{Action: learn.ActionApprove, Actor: actor}
}

func verifierProposal(t *testing.T, e *env) learn.Proposal {
	t.Helper()
	e.src.Verifier[project] = []learn.VerifierUse{
		sipUse("run-1", "sip-header-diff", "One."), sipUse("run-2", "sip-header-diff-v2", "Two."), sipUse("run-3", "sip-header-diff-v3", "Three."),
	}
	if _, err := e.eng.Nightly(ctx); err != nil {
		t.Fatal(err)
	}
	return e.only(learn.KindRepeatedVerifier)
}

func TestLearn_AC5_approvingASkillDraftInstallsItExperimental(t *testing.T) {
	e := newEnv(t)
	p := verifierProposal(t, e)
	e.clock.Advance(3_600_000_000_000)
	got, err := e.eng.Decide(ctx, project, p.ID, approve("maria"))
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if got.Status != learn.StatusApproved || got.Reviewer != "maria" || got.DecidedAt == nil || !got.DecidedAt.After(p.CreatedAt) {
		t.Errorf("decided proposal = %+v", got)
	}
	if len(e.registry.Installed) != 1 || e.registry.Installed[0] != project+":"+p.Draft.SkillZipKey {
		t.Errorf("installed = %v, want the drafted zip", e.registry.Installed)
	}
	stored, _ := e.store.Get(ctx, project, p.ID)
	if stored.Status != learn.StatusApproved {
		t.Errorf("stored status = %s", stored.Status)
	}
	entries := e.memory.entries(common.MemorySectionStrategies)
	if len(entries) != 1 || !strings.Contains(entries[0].Body, "approved by maria") || !strings.Contains(entries[0].Body, "sip-header-diff") {
		t.Fatalf("MEMORY strategies = %+v, want the decision with its summary", entries)
	}
	if entries[0].Source.Kind != common.MemorySourceKindHuman || entries[0].Source.Actor != "maria" || e.memory.confirmedBy(entries[0].ID) != "maria" {
		t.Errorf("decision entry source %+v confirmed by %q, want human maria", entries[0].Source, e.memory.confirmedBy(entries[0].ID))
	}
}

func TestLearn_AC5_approvingAGapEnablesTheSkillAndActivatesTheStrategy(t *testing.T) {
	e := newEnv(t)
	e.src.Skills = []common.SkillManifest{{Key: "k6-perf", Maturity: common.MaturityApproved, Proves: []common.TestKind{common.TestKindPerf}}}
	if err := e.eng.ProposeGap(ctx, strategiesGap("c1")); err != nil {
		t.Fatal(err)
	}
	p := e.only(learn.KindGap)
	if _, err := e.eng.Decide(ctx, project, p.ID, approve("maria")); err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if len(e.registry.Enabled) != 1 || e.registry.Enabled[0] != project+":k6-perf" {
		t.Errorf("enabled = %v", e.registry.Enabled)
	}
	if len(e.strats.Bodies) != 1 || e.strats.Bodies[0].Status != common.StrategyStatusActive || e.strats.Actors[0] != "maria" {
		t.Fatalf("strategy revisions = %+v by %v, want one active body by maria", e.strats.Bodies, e.strats.Actors)
	}
	stored, _ := e.store.Get(ctx, project, p.ID)
	if stored.Draft.StrategyBody.Status != common.StrategyStatusDraft {
		t.Errorf("the stored draft changed: %s", stored.Draft.StrategyBody.Status)
	}
}

func TestLearn_AC5_approvingAFailurePatternAddsAConfirmedMemoryEntry(t *testing.T) {
	e := newEnv(t)
	e.src.Fails[project] = failures(common.ClassEnvironment, "connection refused 127.0.0.1:6379", "run-1", "run-2", "run-3", "run-4", "run-5")
	if _, err := e.eng.OnRunFinished(ctx, run("run-5")); err != nil {
		t.Fatal(err)
	}
	p := e.only(learn.KindFailurePattern)
	if _, err := e.eng.Decide(ctx, project, p.ID, approve("maria")); err != nil {
		t.Fatal(err)
	}
	entries := e.memory.entries(common.MemorySectionEnvironments)
	if len(entries) != 1 || entries[0].Body != p.Draft.Memory.Body || e.memory.confirmedBy(entries[0].ID) != "maria" {
		t.Fatalf("environments entries = %+v, want the drafted entry confirmed by maria", entries)
	}
}

func TestLearn_AC5_approvingATemplatePatchOpensAPullRequest(t *testing.T) {
	e := newEnv(t, func(o *learn.Options) { o.BaseRef = "main" })
	e.src.Diffs[project] = patchDiffs(5, "same change")
	if _, err := e.eng.Nightly(ctx); err != nil {
		t.Fatal(err)
	}
	p := e.only(learn.KindPattern)
	if _, err := e.eng.Decide(ctx, project, p.ID, approve("maria")); err != nil {
		t.Fatalf("Decide: %v", err)
	}
	branch := learn.TemplateBranch(p.ID)
	if len(e.repo.Files) != 1 {
		t.Fatalf("files written = %+v", e.repo.Files)
	}
	f := e.repo.Files[0]
	if f.Branch != branch || f.Path != "skills/gotest-unit/templates/api_test.go.tmpl" || f.Content != p.Draft.TemplatePatch.Content {
		t.Errorf("file = %+v, want the patched template in a project copy under skills/", f)
	}
	if calls := e.scm.CallsTo("OpenPR"); len(calls) != 1 || calls[0].Args[0] != branch || calls[0].Args[1] != "main" {
		t.Errorf("OpenPR calls = %+v", calls)
	}
}

func TestLearn_AC5_rejectAndRequestChangesNeedACommentAndChangeNothingElse(t *testing.T) {
	e := newEnv(t)
	p := verifierProposal(t, e)
	for _, a := range []learn.Action{learn.ActionReject, learn.ActionRequestChanges} {
		if _, err := e.eng.Decide(ctx, project, p.ID, learn.Decision{Action: a, Actor: "maria"}); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s without a comment = %v, want ErrInvalid", a, err)
		}
	}
	got, err := e.eng.Decide(ctx, project, p.ID, learn.Decision{Action: learn.ActionRequestChanges, Actor: "maria", Comment: "rename the skill"})
	if err != nil || got.Status != learn.StatusChangesRequested || got.ReviewComment != "rename the skill" {
		t.Fatalf("request_changes = %+v, %v", got, err)
	}
	if len(e.memory.entries(common.MemorySectionStrategies)) != 0 {
		t.Errorf("a request for changes is not a decision and must not reach MEMORY")
	}
	got, err = e.eng.Decide(ctx, project, p.ID, learn.Decision{Action: learn.ActionReject, Actor: "maria", Comment: "we use the other skill"})
	if err != nil || got.Status != learn.StatusRejected || got.ReviewComment != "we use the other skill" || got.DecidedAt == nil {
		t.Fatalf("reject = %+v, %v", got, err)
	}
	if len(e.registry.Installed) != 0 || len(e.strats.Bodies) != 0 || len(e.repo.Files) != 0 {
		t.Errorf("a rejection must change nothing")
	}
	entries := e.memory.entries(common.MemorySectionStrategies)
	if len(entries) != 1 || !strings.Contains(entries[0].Body, "rejected by maria") || !strings.Contains(entries[0].Body, "we use the other skill") {
		t.Errorf("MEMORY strategies = %+v, want the rejection with its comment", entries)
	}
}

func TestLearn_AC5_aDecidedProposalCannotBeDecidedAgain(t *testing.T) {
	e := newEnv(t)
	p := verifierProposal(t, e)
	if _, err := e.eng.Decide(ctx, project, p.ID, approve("maria")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.eng.Decide(ctx, project, p.ID, approve("maria")); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("second decision = %v, want ErrConflict", err)
	}
	if len(e.registry.Installed) != 1 {
		t.Errorf("installed %d times, want once", len(e.registry.Installed))
	}
}

func TestLearn_AC5_aFailedEffectLeavesTheProposalOpenForRetry(t *testing.T) {
	e := newEnv(t)
	p := verifierProposal(t, e)
	e.registry.Err = errors.New("registry down")
	if _, err := e.eng.Decide(ctx, project, p.ID, approve("maria")); err == nil || !strings.Contains(err.Error(), "registry down") {
		t.Fatalf("Decide = %v, want the registry error", err)
	}
	if stored, _ := e.store.Get(ctx, project, p.ID); stored.Status != learn.StatusProposed || stored.Reviewer != "" {
		t.Fatalf("stored = %+v, want the proposal untouched", stored)
	}
	e.registry.Err = nil
	if _, err := e.eng.Decide(ctx, project, p.ID, approve("maria")); err != nil {
		t.Fatalf("retry: %v", err)
	}
}

func TestLearn_AC5_decideValidatesTheRequest(t *testing.T) {
	e := newEnv(t)
	p := verifierProposal(t, e)
	for _, d := range []learn.Decision{{Action: learn.ActionApprove}, {Action: "maybe", Actor: "maria"}} {
		if _, err := e.eng.Decide(ctx, project, p.ID, d); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Decide(%+v) = %v, want ErrInvalid", d, err)
		}
	}
	if _, err := e.eng.Decide(ctx, project, "nope", approve("maria")); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown id = %v, want ErrNotFound", err)
	}
}

func TestLearn_AC5_decideNeedsTheCollaboratorsItsEffectUses(t *testing.T) {
	e := newEnv(t)
	p := verifierProposal(t, e)
	bare, err := learn.New(learn.Deps{Store: e.store, Source: e.src}, learn.Options{Clock: e.clock})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bare.Decide(ctx, project, p.ID, approve("maria")); !errors.Is(err, learn.ErrNotConfigured) {
		t.Errorf("Decide without a Registry = %v, want ErrNotConfigured", err)
	}
}

func TestLearn_AC5_startReviewMovesProposedToInReview(t *testing.T) {
	e := newEnv(t)
	p := verifierProposal(t, e)
	got, err := e.eng.StartReview(ctx, project, p.ID, "maria")
	if err != nil || got.Status != learn.StatusInReview || got.Reviewer != "maria" {
		t.Fatalf("StartReview = %+v, %v", got, err)
	}
	if again, err := e.eng.StartReview(ctx, project, p.ID, "bob"); err != nil || again.Reviewer != "maria" {
		t.Errorf("second StartReview = %+v, %v; want the first reviewer kept", again, err)
	}
	if _, err := e.eng.StartReview(ctx, project, p.ID, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("StartReview without a reviewer = %v", err)
	}
	if _, err := e.eng.Decide(ctx, project, p.ID, approve("maria")); err != nil {
		t.Errorf("an in_review proposal can be decided: %v", err)
	}
}
