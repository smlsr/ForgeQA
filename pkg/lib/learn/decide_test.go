package learn

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestLearn_Decide_approveRepeatedVerifierInstallsExperimentalSkill(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		useVerifier(t, r, fmt.Sprintf("run-%d", i), fmt.Sprintf("run-%d/sip-header-diff", i))
	}
	created, err := r.Nightly(ctx, projectID)
	if err != nil || len(created) != 1 {
		t.Fatalf("Nightly = %v, %v", created, err)
	}
	p, err := r.Decide(ctx, DecideRequest{ProposalID: created[0].ID, Actor: "ana", Decision: DecisionApprove, Comment: "good catch"})
	if err != nil {
		t.Fatalf("Decide = %v", err)
	}
	if p.Status != StatusApproved || p.Reviewer != "ana" || p.DecidedAt == nil || p.ReviewComment != "good catch" {
		t.Errorf("proposal = %+v", p)
	}
	if len(r.registry.installs) != 1 || r.registry.installs[0] != created[0].Draft.SkillFolderZipKey {
		t.Errorf("installs = %v, want the draft zip", r.registry.installs)
	}
	if got := r.registry.get("sip-header-diff"); got.Maturity != common.MaturityExperimental {
		t.Errorf("installed skill = %+v, want experimental", got)
	}
	stored, _ := r.store.Get(ctx, p.ID)
	if stored.Status != StatusApproved {
		t.Errorf("stored status = %s", stored.Status)
	}
	got := memoryBodies(t, r, common.MemorySectionStrategies)
	if len(got) != 1 || !strings.Contains(got[0], "approved by ana") || !strings.Contains(got[0], "good catch") {
		t.Errorf("MEMORY strategies = %q, want the decision with its actor", got)
	}
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: p.ID, Actor: "bo", Decision: DecisionReject, Comment: "late"}); !errors.Is(err, ports.ErrAlreadyDecided) {
		t.Errorf("second decision = %v, want ErrAlreadyDecided", err)
	}
}

func TestLearn_Decide_approveGapAppliesStrategyAndEnablesSkill(t *testing.T) {
	r := newRig(t, map[common.TestKind][]common.SkillManifest{common.TestKindPerf: {k6Skill()}})
	ctx := context.Background()
	r.registry.installed["k6-perf"] = InstalledSkill{Key: "k6-perf", Maturity: common.MaturityApproved, Origin: "bundled"}
	if _, err := r.OnRunFinished(ctx, perfGap("run-1", "c-perf")); err != nil {
		t.Fatal(err)
	}
	id := proposalsOf(t, r, KindGap)[0].ID
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: DecisionApprove}); err != nil {
		t.Fatalf("Decide = %v", err)
	}
	if len(r.strategies.bodies) != 1 || r.strategies.bodies[0].Pins[0].SkillKey != "k6-perf" || r.strategies.actors[0] != "ana" {
		t.Errorf("strategy revisions = %+v by %v", r.strategies.bodies, r.strategies.actors)
	}
	if !r.registry.get("k6-perf").Enabled {
		t.Error("k6-perf was not enabled")
	}
}

func TestLearn_Decide_approveFailurePatternConfirmsMemory(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 1; i <= 5; i++ {
		if _, err := r.OnRunFinished(ctx, refused(fmt.Sprintf("run-%d", i), i)); err != nil {
			t.Fatal(err)
		}
	}
	created, err := r.Nightly(ctx, projectID)
	if err != nil || len(created) != 1 {
		t.Fatalf("Nightly = %v, %v", created, err)
	}
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: created[0].ID, Actor: "ana", Decision: DecisionApprove}); err != nil {
		t.Fatalf("Decide = %v", err)
	}
	env := memoryBodies(t, r, common.MemorySectionEnvironments)
	if len(env) != 1 || !strings.Contains(env[0], "connection refused 127.0.0.1:6379") {
		t.Errorf("MEMORY environments = %q, want the confirmed suggestion", env)
	}
	if got := memoryBodies(t, r, common.MemorySectionStrategies); len(got) != 1 {
		t.Errorf("MEMORY strategies = %q, want the decision", got)
	}
}

func TestLearn_Decide_approvePatternOpensTemplatePatch(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 1; i <= 5; i++ {
		if _, err := r.OnRunFinished(ctx, authoring(fmt.Sprintf("run-%d", i), i)); err != nil {
			t.Fatal(err)
		}
	}
	created, err := r.Nightly(ctx, projectID)
	if err != nil || len(created) != 1 {
		t.Fatalf("Nightly = %v, %v", created, err)
	}
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: created[0].ID, Actor: "ana", Decision: DecisionApprove}); err != nil {
		t.Fatalf("Decide = %v", err)
	}
	if len(r.patcher.patches) != 1 || r.patcher.patches[0].SkillKey != "gotest-unit" || !strings.HasPrefix(r.patcher.patches[0].Path, "skills/gotest-unit/templates/") {
		t.Errorf("patches = %+v, want a project-scoped copy under skills/gotest-unit", r.patcher.patches)
	}
}

func TestLearn_Decide_rejectAndRequestChangesNeedAComment(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	if _, err := r.OnRunFinished(ctx, perfGap("run-1", "c-perf")); err != nil {
		t.Fatal(err)
	}
	id := proposalsOf(t, r, KindGap)[0].ID

	for _, d := range []Decision{DecisionReject, DecisionRequestChanges} {
		if _, err := r.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: d, Comment: "  "}); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s without a comment = %v, want ErrInvalid", d, err)
		}
	}
	p, err := r.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: DecisionRequestChanges, Comment: "pin the cheaper skill"})
	if err != nil || p.Status != StatusChangesRequested || p.ReviewComment != "pin the cheaper skill" {
		t.Fatalf("request changes = %+v, %v", p, err)
	}
	p, err = r.Decide(ctx, DecideRequest{ProposalID: id, Actor: "bo", Decision: DecisionReject, Comment: "out of scope"})
	if err != nil || p.Status != StatusRejected || p.Reviewer != "bo" {
		t.Fatalf("reject after changes requested = %+v, %v", p, err)
	}
	if len(r.registry.installs) != 0 || len(r.strategies.bodies) != 0 {
		t.Error("a rejection applied an effect")
	}
	got := memoryBodies(t, r, common.MemorySectionStrategies)
	if len(got) != 2 || !strings.Contains(got[1], "rejected by bo") || !strings.Contains(got[1], "out of scope") {
		t.Errorf("MEMORY strategies = %q", got)
	}
}

func TestLearn_Decide_failedEffectKeepsTheProposalOpen(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		useVerifier(t, r, fmt.Sprintf("run-%d", i), fmt.Sprintf("run-%d/sip-header-diff", i))
	}
	created, _ := r.Nightly(ctx, projectID)
	r.registry.failOn = "install"
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: created[0].ID, Actor: "ana", Decision: DecisionApprove}); err == nil || !strings.Contains(err.Error(), "install") {
		t.Fatalf("Decide = %v, want the install error", err)
	}
	if p, _ := r.store.Get(ctx, created[0].ID); p.Status != StatusProposed {
		t.Errorf("status = %s, want still proposed", p.Status)
	}
	r.registry.failOn = ""
	if p, err := r.Decide(ctx, DecideRequest{ProposalID: created[0].ID, Actor: "ana", Decision: DecisionApprove}); err != nil || p.Status != StatusApproved {
		t.Errorf("retry = %+v, %v", p, err)
	}
}

func TestLearn_Decide_validation(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: "nope", Actor: "ana", Decision: DecisionApprove}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown proposal = %v, want ErrNotFound", err)
	}
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: "x", Decision: DecisionApprove}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no actor = %v, want ErrInvalid", err)
	}
	if _, err := r.OnRunFinished(ctx, perfGap("run-1", "c-perf")); err != nil {
		t.Fatal(err)
	}
	id := proposalsOf(t, r, KindGap)[0].ID
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: "maybe"}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown decision = %v, want ErrInvalid", err)
	}
	bare, _ := New(Deps{Store: r.store})
	if _, err := bare.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: DecisionApprove}); err == nil {
		t.Error("approving without Strategies configured succeeded")
	} else if !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("error = %v, want ErrInvalidState", err)
	}
}

func TestLearn_Decide_failedSaveOfTheDecisionDoesNotRepeatEffects(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		useVerifier(t, r, fmt.Sprintf("run-%d", i), fmt.Sprintf("run-%d/sip-header-diff", i))
	}
	created, _ := r.Nightly(ctx, projectID)
	id := created[0].ID
	store := &saveFailer{MemStore: r.store, failSave: func(p Proposal) bool { return !p.Status.Open() }}
	e := r.withStore(t, store)
	if _, err := e.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: DecisionApprove}); err == nil || !strings.Contains(err.Error(), "save decision") {
		t.Fatalf("Decide = %v, want the save error", err)
	}
	if p, _ := r.store.Get(ctx, id); !p.Status.Open() {
		t.Fatalf("status = %s, want the proposal still open", p.Status)
	}
	store.failSave = nil
	if p, err := e.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: DecisionApprove}); err != nil || p.Status != StatusApproved {
		t.Fatalf("retry = %+v, %v", p, err)
	}
	if len(r.registry.installs) != 1 {
		t.Errorf("installs = %v, want exactly one across the retry", r.registry.installs)
	}
	if got := memoryBodies(t, r, common.MemorySectionStrategies); len(got) != 1 {
		t.Errorf("MEMORY strategies = %q, want exactly one decision entry", got)
	}
}

func TestLearn_Decide_failedAuditEntryDoesNotLeaveADecidedProposalWithoutOne(t *testing.T) {
	r := newRig(t, map[common.TestKind][]common.SkillManifest{common.TestKindPerf: {k6Skill()}})
	ctx := context.Background()
	r.registry.installed["k6-perf"] = InstalledSkill{Key: "k6-perf", Maturity: common.MaturityApproved, Origin: "bundled"}
	if _, err := r.OnRunFinished(ctx, perfGap("run-1", "c-perf")); err != nil {
		t.Fatal(err)
	}
	id := proposalsOf(t, r, KindGap)[0].ID
	r.memory.FailWith("Propose", fmt.Errorf("memory down"))
	if _, err := r.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: DecisionApprove}); err == nil || !strings.Contains(err.Error(), "record decision") {
		t.Fatalf("Decide = %v, want the audit error", err)
	}
	if p, _ := r.store.Get(ctx, id); !p.Status.Open() {
		t.Fatalf("status = %s, want the proposal open while the audit entry is missing", p.Status)
	}
	r.memory.ClearFailures()
	if p, err := r.Decide(ctx, DecideRequest{ProposalID: id, Actor: "ana", Decision: DecisionApprove}); err != nil || p.Status != StatusApproved {
		t.Fatalf("retry = %+v, %v", p, err)
	}
	if len(r.strategies.bodies) != 1 {
		t.Errorf("strategy revisions = %d, want exactly one across the retry", len(r.strategies.bodies))
	}
	if got := memoryBodies(t, r, common.MemorySectionStrategies); len(got) != 1 || !strings.Contains(got[0], "approved by ana") {
		t.Errorf("MEMORY strategies = %q, want the audit entry", got)
	}
}
