package learn

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func perfGap(runID, caseID string) RunFinished {
	return RunFinished{
		Run:        run(runID),
		Cases:      []common.TestCase{{ID: caseID, ACIDs: []string{"AC-1"}, Kind: common.TestKindPerf, Target: "GET /v1/search under 200 rps"}, {ID: "c-unit", ACIDs: []string{"AC-2"}, Kind: common.TestKindUnit}},
		Selections: []common.StrategySelection{{CaseID: caseID, Gap: true}, {CaseID: "c-unit", SkillKey: "gotest-unit", Score: 3}},
		Facts:      common.SelectionFacts{ProjectID: projectID, Signals: map[string]float64{"impact.api": 4}},
	}
}

func TestLearn_AC2_gapProposalAndEvent(t *testing.T) {
	r := newRig(t, map[common.TestKind][]common.SkillManifest{common.TestKindPerf: {k6Skill()}})
	r.skills.Enable(projectID, common.SkillManifest{Key: "gotest-unit"})

	created, err := r.OnRunFinished(context.Background(), perfGap("run-1", "c-perf"))
	if err != nil {
		t.Fatalf("OnRunFinished = %v", err)
	}
	if len(created) != 1 {
		t.Fatalf("created %d proposals, want 1 (the unit case had a skill)", len(created))
	}
	p := proposalsOf(t, r, KindGap)
	if len(p) != 1 {
		t.Fatalf("stored gap proposals = %d, want 1", len(p))
	}
	got := p[0]
	if got.Status != StatusProposed || got.ProjectID != projectID {
		t.Errorf("proposal = %+v", got)
	}
	if len(got.Evidence) != 1 || got.Evidence[0].RunID != "run-1" || got.Evidence[0].CaseID != "c-perf" || !strings.Contains(got.Evidence[0].Excerpt, "GET /v1/search") {
		t.Errorf("evidence = %+v, want the perf case with its target", got.Evidence)
	}
	d := got.Draft
	if d.EnableSkill != "k6-perf" || d.SkillKey != "k6-perf" {
		t.Errorf("draft skill = %q enable %q, want k6-perf enabled", d.SkillKey, d.EnableSkill)
	}
	if d.StrategyBody == nil || len(d.StrategyBody.Pins) != 1 || d.StrategyBody.Pins[0] != (common.StrategyPin{Kind: common.TestKindPerf, SkillKey: "k6-perf"}) {
		t.Errorf("draft strategy = %+v, want a pin of perf to k6-perf", d.StrategyBody)
	}
	if len(d.NeededKinds) != 1 || d.NeededKinds[0] != common.TestKindPerf || d.Impact["impact.api"] != 4 {
		t.Errorf("draft needed kinds %v impact %v", d.NeededKinds, d.Impact)
	}

	events := r.bus.EventsOfType(bus.TypeStrategyProposed)
	if len(events) != 1 || events[0].Data["proposalId"] != got.ID || events[0].Data["kind"] != "gap" || events[0].Data["projectId"] != projectID {
		t.Errorf("strategy.proposed = %+v", events)
	}
	if msgs := r.notifier.Messages(); len(msgs) != 1 || msgs[0].Event != "strategy.proposed" || msgs[0].Payload["proposalId"] != got.ID {
		t.Errorf("notifier = %+v", msgs)
	}
}

func TestLearn_AC2_gapsOfOneKindShareOneOpenProposal(t *testing.T) {
	r := newRig(t, map[common.TestKind][]common.SkillManifest{common.TestKindPerf: {k6Skill()}})
	ctx := context.Background()
	if _, err := r.OnRunFinished(ctx, perfGap("run-1", "c-perf")); err != nil {
		t.Fatal(err)
	}
	created, err := r.OnRunFinished(ctx, perfGap("run-2", "c-perf"))
	if err != nil || len(created) != 0 {
		t.Fatalf("second gap = %v, %v; want it merged", created, err)
	}
	if _, err := r.OnRunFinished(ctx, perfGap("run-2", "c-perf")); err != nil {
		t.Fatal(err)
	}
	p := proposalsOf(t, r, KindGap)
	if len(p) != 1 || len(p[0].Evidence) != 2 {
		t.Fatalf("proposals = %d, evidence = %d; want one proposal with the two runs", len(p), len(p[0].Evidence))
	}
	if n := len(r.bus.EventsOfType(bus.TypeStrategyProposed)); n != 1 {
		t.Errorf("published %d times, want once", n)
	}

	if _, err := r.Decide(ctx, DecideRequest{ProposalID: p[0].ID, Actor: "ana", Decision: DecisionReject, Comment: "not now"}); err != nil {
		t.Fatal(err)
	}
	if created, _ := r.OnRunFinished(ctx, perfGap("run-3", "c-perf")); len(created) != 1 {
		t.Errorf("after a rejection the next gap opens a new proposal, got %d", len(created))
	}
}

func TestLearn_AC2_gapWithTheSkillAlreadyEnabledOnlyPins(t *testing.T) {
	r := newRig(t, map[common.TestKind][]common.SkillManifest{common.TestKindPerf: {k6Skill()}})
	r.skills.Enable(projectID, k6Skill())
	if _, err := r.OnRunFinished(context.Background(), perfGap("run-1", "c-perf")); err != nil {
		t.Fatal(err)
	}
	d := proposalsOf(t, r, KindGap)[0].Draft
	if d.EnableSkill != "" || d.StrategyBody == nil || d.StrategyBody.Pins[0].SkillKey != "k6-perf" {
		t.Errorf("draft = %+v, want a pin and no enable", d)
	}
}

func TestLearn_AC2_gapWithNoCatalogSkillSaysSo(t *testing.T) {
	r := newRig(t, nil)
	if _, err := r.OnRunFinished(context.Background(), perfGap("run-1", "c-perf")); err != nil {
		t.Fatal(err)
	}
	d := proposalsOf(t, r, KindGap)[0].Draft
	if d.StrategyBody != nil || d.EnableSkill != "" || !strings.Contains(d.Note, "No catalog skill proves perf") {
		t.Errorf("draft = %+v, want a note and no suggestion", d)
	}
}

func TestLearn_AC2_cheapestSkillWins(t *testing.T) {
	cheap := k6Skill()
	cheap.Key, cheap.Applicability.CostClass = "autocannon-perf", common.CostClassLow
	r := newRig(t, map[common.TestKind][]common.SkillManifest{common.TestKindPerf: {k6Skill(), cheap}})
	if _, err := r.OnRunFinished(context.Background(), perfGap("run-1", "c-perf")); err != nil {
		t.Fatal(err)
	}
	if got := proposalsOf(t, r, KindGap)[0].Draft.SkillKey; got != "autocannon-perf" {
		t.Errorf("skill = %s, want the low cost one", got)
	}
}

func TestLearn_AC2_noGapNoProposal(t *testing.T) {
	r := newRig(t, nil)
	rf := perfGap("run-1", "c-perf")
	rf.Selections = rf.Selections[1:]
	if created, err := r.OnRunFinished(context.Background(), rf); err != nil || len(created) != 0 {
		t.Fatalf("OnRunFinished = %v, %v; want nothing", created, err)
	}
	if _, err := r.OnRunFinished(context.Background(), RunFinished{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty run = %v, want ErrInvalid", err)
	}
}

func TestLearn_AC2_publishFailureKeepsTheProposal(t *testing.T) {
	r := newRig(t, nil)
	r.Engine.d.Bus = failingBus{}
	created, err := r.OnRunFinished(context.Background(), perfGap("run-1", "c-perf"))
	if err == nil || len(created) != 1 {
		t.Fatalf("OnRunFinished = %v, %v; want the proposal and the error", created, err)
	}
	if n := len(proposalsOf(t, r, KindGap)); n != 1 {
		t.Errorf("%d stored, want 1", n)
	}
}

type failingBus struct{}

func (failingBus) Publish(context.Context, bus.Event) error { return errors.New("bus down") }
