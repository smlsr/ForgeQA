package learn

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func experimental(key string) InstalledSkill {
	return InstalledSkill{Key: key, Version: "0.1.0", Maturity: common.MaturityExperimental, Enabled: true, Origin: OriginLearned}
}

var runSeq int

func skillRuns(t *testing.T, r *rig, skill string, outcomes ...string) {
	t.Helper()
	for _, o := range outcomes {
		runSeq++
		rf := RunFinished{Run: run(fmt.Sprintf("%s-run-%d", skill, runSeq)), SkillRuns: []SkillRun{{SkillKey: skill, Green: o == "green", Flaky: o == "flaky"}}}
		if _, err := r.OnRunFinished(context.Background(), rf); err != nil {
			t.Fatal(err)
		}
	}
}

func repeat(n int, s string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func TestLearn_AC4_promotionAndDemotion(t *testing.T) {
	r := newRig(t, nil, experimental("steady"), experimental("shaky"))

	skillRuns(t, r, "steady", repeat(4, "green")...)
	if got := r.registry.get("steady"); got.Maturity != common.MaturityExperimental {
		t.Fatalf("after 4 green runs maturity = %s, want still experimental", got.Maturity)
	}
	skillRuns(t, r, "steady", "green")
	steady := r.registry.get("steady")
	if steady.Maturity != common.MaturityApproved || !steady.Enabled {
		t.Fatalf("steady = %+v, want approved and enabled after 5 green runs with flake 0.0", steady)
	}
	if got := memoryBodies(t, r, common.MemorySectionStrategies); len(got) != 1 || !strings.Contains(got[0], "`steady`") || !strings.Contains(got[0], "promoted to approved") || !strings.Contains(got[0], "5 green runs") {
		t.Fatalf("MEMORY strategies = %q, want the promotion", got)
	}

	for i := 1; i <= 10; i++ {
		if err := r.store.RecordSkillRun(context.Background(), projectID, fmt.Sprintf("old-%d", i), "shaky", i <= 7, i > 7); err != nil {
			t.Fatal(err)
		}
	}
	changes, err := r.Promote(context.Background(), projectID)
	if err != nil || len(changes) != 1 || changes[0].To != common.MaturityProposed {
		t.Fatalf("Promote = %+v, %v; want one demotion", changes, err)
	}
	shaky := r.registry.get("shaky")
	if shaky.Maturity != common.MaturityProposed || shaky.Enabled {
		t.Fatalf("shaky = %+v, want proposed and disabled at flake 0.3", shaky)
	}
	got := memoryBodies(t, r, common.MemorySectionStrategies)
	if len(got) != 2 || !strings.Contains(strings.Join(got, "\n"), "demoted and disabled: flake rate 0.30") {
		t.Fatalf("MEMORY strategies = %q, want the demotion with its rate", got)
	}
}

func TestLearn_AC4_demotionNeedsEnoughRunsAndAppliesToPromotedSkills(t *testing.T) {
	r := newRig(t, nil, experimental("new"), InstalledSkill{Key: "learned-ok", Maturity: common.MaturityApproved, Enabled: true, Origin: OriginLearned}, InstalledSkill{Key: "bundled", Maturity: common.MaturityApproved, Enabled: true, Origin: "bundled"})
	skillRuns(t, r, "new", "flaky", "flaky")
	if got := r.registry.get("new"); got.Maturity != common.MaturityExperimental {
		t.Errorf("two flaky runs demoted the skill: %+v", got)
	}
	skillRuns(t, r, "learned-ok", "flaky", "flaky", "green")
	if got := r.registry.get("learned-ok"); got.Maturity != common.MaturityProposed || got.Enabled {
		t.Errorf("a promoted learned skill with flake 0.67 = %+v, want demoted", got)
	}
	skillRuns(t, r, "bundled", repeat(5, "flaky")...)
	if got := r.registry.get("bundled"); got.Maturity != common.MaturityApproved {
		t.Errorf("a bundled skill was demoted: %+v", got)
	}
}

func TestLearn_AC4_projectConfigurationOverridesThresholds(t *testing.T) {
	r := newRig(t, nil, experimental("fast"))
	r.config.Set(projectID, common.ProjectConfig{Learning: &common.SkillLearning{PromoteAfterGreenRuns: 2, DemoteOnFlakeRate: 0.5}}, common.ConfigSources{})
	skillRuns(t, r, "fast", "green", "green")
	if got := r.registry.get("fast"); got.Maturity != common.MaturityApproved {
		t.Errorf("maturity = %s, want approved after the configured 2 green runs", got.Maturity)
	}
}

func TestLearn_AC4_skillManifestThresholdsApplyWithoutProjectConfig(t *testing.T) {
	s := experimental("own")
	s.Learning = &common.SkillLearning{PromoteAfterGreenRuns: 1, DemoteOnFlakeRate: 0.9}
	r := newRig(t, nil, s)
	skillRuns(t, r, "own", "green")
	if got := r.registry.get("own"); got.Maturity != common.MaturityApproved {
		t.Errorf("maturity = %s, want approved after the skill's own 1 green run", got.Maturity)
	}
}

func TestLearn_AC4_countersRestartAfterAChangeAndIgnoreRepeatedRuns(t *testing.T) {
	r := newRig(t, nil, experimental("again"))
	ctx := context.Background()
	skillRuns(t, r, "again", repeat(5, "green")...)
	if _, err := r.OnRunFinished(ctx, RunFinished{Run: run(fmt.Sprintf("again-run-%d", runSeq)), SkillRuns: []SkillRun{{SkillKey: "again", Flaky: true}}}); err != nil {
		t.Fatal(err)
	}
	if st, _ := r.store.SkillStats(ctx, projectID, "again"); st.Runs != 0 {
		t.Errorf("stats after a promotion = %+v, want a fresh record", st)
	}
	if err := r.registry.SetMaturity(ctx, projectID, "again", common.MaturityExperimental); err != nil {
		t.Fatal(err)
	}
	if changes, err := r.Promote(ctx, projectID); err != nil || len(changes) != 0 {
		t.Errorf("Promote on a fresh record = %v, %v; want no change", changes, err)
	}
}

func TestLearn_AC4_promoteNeedsARegistry(t *testing.T) {
	e, _ := New(Deps{Store: NewMemStore()})
	if _, err := e.Promote(context.Background(), projectID); err == nil || !strings.Contains(err.Error(), "Registry") {
		t.Errorf("Promote = %v, want a missing Registry error", err)
	}
	if _, err := New(Deps{}); err == nil {
		t.Error("New without a Store succeeded")
	}
}

func TestLearn_AC4_registryFailureIsReported(t *testing.T) {
	r := newRig(t, nil, experimental("stuck"))
	r.registry.failOn = "setmaturity"
	for i := 1; i <= 5; i++ {
		rf := RunFinished{Run: run(fmt.Sprintf("stuck-run-%d", i)), SkillRuns: []SkillRun{{SkillKey: "stuck", Green: true}}}
		_, err := r.OnRunFinished(context.Background(), rf)
		if i < 5 && err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if i == 5 && (err == nil || !strings.Contains(err.Error(), "set maturity of stuck")) {
			t.Fatalf("run 5 = %v, want the registry error", err)
		}
	}
	if got := memoryBodies(t, r, common.MemorySectionStrategies); len(got) != 0 {
		t.Errorf("a failed promotion was recorded: %q", got)
	}
	r.registry.failOn = ""
	if changes, err := r.Promote(context.Background(), projectID); err != nil || len(changes) != 1 {
		t.Errorf("retry Promote = %v, %v; want the promotion to go through", changes, err)
	}
}

func TestLearn_AC4_failedDisableDoesNotLeaveADemotedSkillEnabled(t *testing.T) {
	r := newRig(t, nil, experimental("shaky"))
	for i := 1; i <= 10; i++ {
		if err := r.store.RecordSkillRun(context.Background(), projectID, fmt.Sprintf("old-%d", i), "shaky", i <= 7, i > 7); err != nil {
			t.Fatal(err)
		}
	}
	r.registry.failOn = "disable"
	if _, err := r.Promote(context.Background(), projectID); err == nil || !strings.Contains(err.Error(), "disable shaky") {
		t.Fatalf("Promote = %v, want the disable error", err)
	}
	if got := r.registry.get("shaky"); got.Maturity != common.MaturityExperimental || !got.Enabled {
		t.Fatalf("shaky = %+v, want unchanged (experimental) while it is still enabled", got)
	}
	r.registry.failOn = ""
	if changes, err := r.Promote(context.Background(), projectID); err != nil || len(changes) != 1 {
		t.Fatalf("retry Promote = %v, %v; want the demotion to go through", changes, err)
	}
	if got := r.registry.get("shaky"); got.Maturity != common.MaturityProposed || got.Enabled {
		t.Errorf("shaky = %+v, want proposed and disabled", got)
	}
}
