package learn

import (
	"context"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestLearn_Store_proposalsRoundTripAndList(t *testing.T) {
	s := NewMemStore()
	ctx := context.Background()
	a := Proposal{ID: "a", ProjectID: projectID, Kind: KindGap, Status: StatusProposed, Evidence: []Evidence{{RunID: "r"}}, Draft: Draft{Impact: map[string]float64{"x": 1}, StrategyBody: &common.StrategyBody{Key: "k"}, TemplatePatch: &TemplatePatch{Path: "p"}}}
	b := Proposal{ID: "b", ProjectID: projectID, Kind: KindHuman, Status: StatusApproved}
	other := Proposal{ID: "c", ProjectID: "p-other", Kind: KindGap, Status: StatusProposed}
	for _, p := range []Proposal{a, b, other} {
		if err := s.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Create(ctx, a); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("duplicate Create = %v, want ErrConflict", err)
	}
	got, _ := s.Get(ctx, "a")
	got.Evidence[0].RunID = "mutated"
	got.Draft.Impact["x"] = 9
	got.Draft.StrategyBody.Key = "mutated"
	again, _ := s.Get(ctx, "a")
	if again.Evidence[0].RunID != "r" || again.Draft.Impact["x"] != 1 || again.Draft.StrategyBody.Key != "k" {
		t.Errorf("a stored proposal changed through a returned copy: %+v", again)
	}
	if all, _ := s.List(ctx, projectID); len(all) != 2 || all[0].ID != "a" || all[1].ID != "b" {
		t.Errorf("List = %+v, want a then b", all)
	}
	if open, _ := s.List(ctx, projectID, StatusProposed, StatusInReview); len(open) != 1 || open[0].ID != "a" {
		t.Errorf("open List = %+v", open)
	}
	if _, err := s.Get(ctx, "zzz"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Get = %v, want ErrNotFound", err)
	}
	if err := s.Save(ctx, Proposal{ID: "zzz"}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Save = %v, want ErrNotFound", err)
	}
	for _, st := range []Status{StatusProposed, StatusInReview, StatusChangesRequested} {
		if !st.Open() {
			t.Errorf("%s should be open", st)
		}
	}
	if StatusApproved.Open() || StatusRejected.Open() {
		t.Error("decided statuses are not open")
	}
}

func TestLearn_Store_observationsAreIdempotent(t *testing.T) {
	s := NewMemStore()
	ctx := context.Background()
	v := VerifierSighting{ProjectID: projectID, RunID: "r1", Manifest: common.VerifierManifest{Name: "a"}}
	for i := 0; i < 2; i++ {
		_ = s.AddVerifier(ctx, v)
		_ = s.AddAuthored(ctx, Authored{ProjectID: projectID, RunID: "r1", CaseID: "c", SkillKey: "k", Path: "p"})
		_ = s.RecordSkillRun(ctx, projectID, "r1", "k", true, false)
	}
	if got, _ := s.Verifiers(ctx, projectID); len(got) != 1 {
		t.Errorf("verifiers = %d", len(got))
	}
	if got, _ := s.Authored(ctx, projectID); len(got) != 1 {
		t.Errorf("authored = %d", len(got))
	}
	if st, _ := s.SkillStats(ctx, projectID, "k"); st.Runs != 1 || st.Green != 1 || st.FlakeRate() != 0 {
		t.Errorf("stats = %+v", st)
	}
	if got, _ := s.Verifiers(ctx, "p-other"); len(got) != 0 {
		t.Error("verifiers leaked across projects")
	}
	if (SkillStats{}).FlakeRate() != 0 {
		t.Error("an empty record has flake rate 0")
	}
}

func TestLearn_Config_defaultsAndGuards(t *testing.T) {
	c := Config{VerifierMinRuns: 4}.withDefaults()
	if c.VerifierMinRuns != 4 || c.VerifierSimilarity != 0.85 || c.PatternMinRuns != 5 || c.FailureMinRuns != 5 || c.PromoteAfterGreenRuns != 5 || c.DemoteOnFlakeRate != 0.25 || c.DemoteMinRuns != 3 {
		t.Errorf("config = %+v", c)
	}
	r := newRig(t, nil)
	if _, err := r.Nightly(context.Background(), ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Nightly without a project = %v, want ErrInvalid", err)
	}
	if err := r.RecordVerifier(context.Background(), VerifierSighting{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("RecordVerifier = %v, want ErrInvalid", err)
	}
}

func TestLearn_Hooks_runObservationsSkipEmptyValues(t *testing.T) {
	r := newRig(t, nil)
	rf := RunFinished{Run: run("run-1"),
		Failures:  []Failure{{CaseID: "c", Classification: common.ClassFlaky}, {CaseID: "c", Message: "no class"}},
		Authored:  []AuthoredTemplate{{SkillKey: "", Template: "x"}, {SkillKey: "k", Template: " "}},
		SkillRuns: []SkillRun{{SkillKey: ""}},
	}
	if _, err := r.OnRunFinished(context.Background(), rf); err != nil {
		t.Fatal(err)
	}
	if f, _ := r.store.Failures(context.Background(), projectID); len(f) != 0 {
		t.Errorf("recorded %d failures from empty input", len(f))
	}
	if a, _ := r.store.Authored(context.Background(), projectID); len(a) != 0 {
		t.Errorf("recorded %d templates from empty input", len(a))
	}
}

func TestLearn_Hooks_verifierUsedWithoutAFolderStillRecords(t *testing.T) {
	r := newRig(t, nil)
	r.Engine.d.Folder = nil
	useVerifier(t, r, "run-1", "run-1/sip-header-diff")
	got, _ := r.store.Verifiers(context.Background(), projectID)
	if len(got) != 1 || got[0].Fixture != "fixtures/qa/sip-gateway" || got[0].Language != "python" || got[0].Files != nil {
		t.Errorf("sightings = %+v", got)
	}
}
