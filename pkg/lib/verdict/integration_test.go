//go:build integration

package verdict_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL. Nothing the test writes survives it.
func TestVerdictIntegration_AC7_SaveReplacesTheVerdictAndUpdatesRunCases(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		for _, r := range []models.Run{
			{ID: "r-v1", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-V", Pass: 1, Mode: "fresh", Status: "risk", Trigger: "manual"},
			{ID: "r-v2", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-V", Pass: 2, Mode: "fresh", Status: "running", Trigger: "manual"},
		} {
			if err := tx.Create(&r).Error; err != nil {
				t.Fatal(err)
			}
		}
		skill, status := "gotest-unit", "pending"
		if err := tx.Create(&models.RunCase{ID: "rc-v2-1", RunID: "r-v2", ACID: "AC-1", SkillKey: &skill, Status: &status}).Error; err != nil {
			t.Fatal(err)
		}
	})
	st := verdict.NewGormStore(env.DB)
	ctx := context.Background()

	in := input([]string{"AC-1", "AC-2"}, passing("AC-1"), failing("AC-2", common.ClassProduct))
	in.RunID, in.ProjectID, in.TicketRef, in.Pass = "r-v2", dbtest.ProjectHOS, "FQA-V", 2
	res := compute(t, in)
	if err := st.Save(ctx, dbtest.ProjectHOS, res.Verdict, res.Rows); err != nil {
		t.Fatalf("Save: %v", err)
	}
	second := res
	second.Verdict.Overall = common.OverallRisk
	if err := st.Save(ctx, dbtest.ProjectHOS, second.Verdict, second.Rows); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	env.Admin(func(tx *gorm.DB) {
		var rows []models.Verdict
		if err := tx.Where("run_id = ?", "r-v2").Find(&rows).Error; err != nil || len(rows) != 1 {
			t.Fatalf("verdict rows = %d err %v, want exactly one", len(rows), err)
		}
		if rows[0].Overall != "risk" {
			t.Errorf("overall column = %s, want the replacing verdict", rows[0].Overall)
		}
		var got common.Verdict
		if err := json.Unmarshal(rows[0].Payload, &got); err != nil || got.RunID != "r-v2" {
			t.Errorf("payload = %s (%v)", rows[0].Payload, err)
		}
		var cases []models.RunCase
		if err := tx.Where("run_id = ?", "r-v2").Order("ac_id").Find(&cases).Error; err != nil {
			t.Fatal(err)
		}
		if len(cases) != 2 || *cases[0].Status != "pass" || cases[0].ID != "rc-v2-1" || *cases[1].Status != "fail" || cases[1].ACID != "AC-2" {
			t.Errorf("qa_run_cases = %+v", cases)
		}
	})

	if err := st.Save(ctx, dbtest.ProjectLoom, res.Verdict, res.Rows); !errors.Is(err, verdict.ErrRunNotFound) {
		t.Errorf("a run of another project: err = %v, want ErrRunNotFound", err)
	}
	bad := res.Verdict
	bad.Overall = "maybe"
	if err := st.Save(ctx, dbtest.ProjectHOS, bad, nil); err == nil {
		t.Error("a verdict that violates schemas/verdict.json was stored")
	}
}

func TestVerdictIntegration_AC4_PreviousReadsTheEarlierVerdictAndTests(t *testing.T) {
	env := dbtest.New(t)
	exec, _ := json.Marshal(common.ExecutionResult{Suites: []common.SuiteResult{{
		SkillKey: "gotest-unit", Status: common.TestStatusFail,
		Tests: []common.TestResult{{ID: "X", Name: "X", Status: common.TestStatusPass}, {ID: "Y", Name: "Y", Status: common.TestStatusFail}},
	}}})
	prev := common.Verdict{RunID: "r-p1", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-P", Pass: 1, Overall: common.OverallFail, CostUsdMicros: 700}
	env.Admin(func(tx *gorm.DB) {
		for _, r := range []models.Run{
			{ID: "r-p1", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-P", Pass: 1, Mode: "fresh", Status: "fail", Trigger: "manual"},
			{ID: "r-p2", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-P", Pass: 2, Mode: "fresh", Status: "running", Trigger: "manual"},
		} {
			if err := tx.Create(&r).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Create(&models.StageResult{ID: "sr-p1", RunID: "r-p1", Stage: "S09", Status: "ok", Output: exec}).Error; err != nil {
			t.Fatal(err)
		}
	})
	st := verdict.NewGormStore(env.DB)
	ctx := context.Background()
	if p, err := st.Previous(ctx, dbtest.ProjectHOS, "FQA-P", 2); err != nil || p != nil {
		t.Fatalf("a pass without a verdict: previous = %+v err %v, want nil", p, err)
	}
	if err := st.Save(ctx, dbtest.ProjectHOS, prev, nil); err != nil {
		t.Fatal(err)
	}
	p, err := st.Previous(ctx, dbtest.ProjectHOS, "FQA-P", 2)
	if err != nil || p == nil {
		t.Fatalf("previous = %+v err %v", p, err)
	}
	if p.Verdict.CostUsdMicros != 700 || p.Tests["X"] != common.TestStatusPass || p.Tests["Y"] != common.TestStatusFail {
		t.Errorf("previous = %+v", p)
	}
	if p, err := st.Previous(ctx, dbtest.ProjectHOS, "FQA-P", 1); err != nil || p != nil {
		t.Errorf("before pass 1: previous = %+v err %v, want nil", p, err)
	}
}
