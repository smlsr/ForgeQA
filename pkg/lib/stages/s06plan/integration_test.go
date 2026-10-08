//go:build integration

package s06plan_test

import (
	"context"
	"errors"
	"sort"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s06plan"
)

type row struct{ ac, skill, decision, asset, status string }

func rowsOf(t *testing.T, env *dbtest.Env, runID string) []row {
	t.Helper()
	var got []models.RunCase
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Where("run_id = ?", runID).Find(&got).Error; err != nil {
			t.Fatal(err)
		}
	})
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	var out []row
	for _, r := range got {
		out = append(out, row{r.ACID, s(r.SkillKey), s(r.Decision), s(r.AssetID), s(r.Status)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ac != out[j].ac {
			return out[i].ac < out[j].ac
		}
		return out[i].skill < out[j].skill
	})
	return out
}

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL. Nothing the test writes survives it.
func TestS06PlanIntegration_AC5_saveCasesWritesReplacesAndKeepsResults(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Create(&models.Run{ID: "r-s6", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-S6", Pass: 1, Mode: "fresh", Status: "running", Trigger: "manual"}).Error; err != nil {
			t.Fatal(err)
		}
		dec, passed := "new", "pass"
		if err := tx.Create(&models.RunCase{ID: "rc-bare", RunID: "r-s6", ACID: "AC-1", Decision: &dec}).Error; err != nil {
			t.Fatal(err)
		}
		skill := "old-skill"
		if err := tx.Create(&models.RunCase{ID: "rc-stale", RunID: "r-s6", ACID: "AC-2", SkillKey: &skill}).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Create(&models.RunCase{ID: "rc-done", RunID: "r-s6", ACID: "AC-3", SkillKey: &skill, Status: &passed}).Error; err != nil {
			t.Fatal(err)
		}
	})
	st := s06plan.NewGormCaseStore(env.DB)
	ctx := context.Background()

	plan := []s06plan.CaseRow{
		{ACID: "AC-1", CaseID: "c1", SkillKey: "gotest-unit", AssetID: "asset-1", Decision: common.DecisionAmend},
		{ACID: "AC-1", CaseID: "c2", SkillKey: "gotest-unit", Decision: common.DecisionAmend},
		{ACID: "AC-1", CaseID: "c3", SkillKey: "gotest-integration", Decision: common.DecisionAmend},
		{ACID: "AC-2", CaseID: "c4", SkillKey: "gotest-unit", Decision: common.DecisionNew},
		{ACID: "AC-3", CaseID: "c5", SkillKey: "gotest-unit", Decision: common.DecisionReuse},
	}
	if err := st.SaveCases(ctx, dbtest.ProjectHOS, "r-s6", plan); err != nil {
		t.Fatalf("SaveCases: %v", err)
	}
	want := []row{
		{"AC-1", "gotest-integration", "amend", "", ""},
		{"AC-1", "gotest-unit", "amend", "asset-1", ""},
		{"AC-2", "gotest-unit", "new", "", ""},
		{"AC-3", "gotest-unit", "reuse", "", ""},
		{"AC-3", "old-skill", "", "", "pass"},
	}
	got := rowsOf(t, env, "r-s6")
	if len(got) != len(want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	if err := st.SaveCases(ctx, dbtest.ProjectHOS, "r-s6", plan); err != nil {
		t.Fatalf("second SaveCases: %v", err)
	}
	if again := rowsOf(t, env, "r-s6"); len(again) != len(want) {
		t.Errorf("a second identical save changed the rows: %+v", again)
	}

	if err := st.SaveCases(ctx, dbtest.ProjectHOS, "r-s6", plan[:1]); err != nil {
		t.Fatal(err)
	}
	for _, r := range rowsOf(t, env, "r-s6") {
		if r.ac == "AC-1" && r.skill == "gotest-integration" {
			t.Errorf("a skill dropped from the plan kept its row: %+v", r)
		}
	}

	if err := st.SaveCases(ctx, dbtest.ProjectHOS, "no-such-run", plan); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown run error = %v, want ErrNotFound", err)
	}
}
