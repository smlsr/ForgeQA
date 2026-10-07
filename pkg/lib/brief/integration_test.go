//go:build integration

package brief_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/brief"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL. Nothing the test writes survives it.
func TestBriefIntegration_saveReplacesTheBriefOfARunAndByRunReadsItBack(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		r := models.Run{ID: "r-b1", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-B", Pass: 1, Mode: "fresh", Status: "running", Trigger: "manual"}
		if err := tx.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	})
	st := brief.NewGormStore(env.DB)
	ctx := context.Background()

	if got, err := st.ByRun(ctx, dbtest.ProjectHOS, "r-b1"); err != nil || got != nil {
		t.Fatalf("ByRun before Save = %v, %v", got, err)
	}
	b := validBrief()
	b.WallMs = 1200
	b.Normalize()
	if err := st.Save(ctx, dbtest.ProjectHOS, "r-b1", b, brief.Usage{TokensIn: 900, TokensOut: 90}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	b.TestingRisks = []string{"redis must be up"}
	if err := st.Save(ctx, dbtest.ProjectHOS, "r-b1", b, brief.Usage{TokensIn: 1000, TokensOut: 100}); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	env.Admin(func(tx *gorm.DB) {
		var rows []models.CodeBrief
		if err := tx.Where("run_id = ?", "r-b1").Find(&rows).Error; err != nil || len(rows) != 1 {
			t.Fatalf("qa_code_briefs rows = %d err %v, want exactly one", len(rows), err)
		}
		if *rows[0].TokensIn != 1000 || *rows[0].TokensOut != 100 || *rows[0].WallMs != 1200 {
			t.Errorf("columns = %d/%d/%d", *rows[0].TokensIn, *rows[0].TokensOut, *rows[0].WallMs)
		}
		var body brief.Brief
		if err := json.Unmarshal(rows[0].Body, &body); err != nil || len(body.TestingRisks) != 1 {
			t.Errorf("body = %s (%v)", rows[0].Body, err)
		}
	})
	got, err := st.ByRun(ctx, dbtest.ProjectHOS, "r-b1")
	if err != nil || got == nil || got.HowTo.Test != "make test" || got.HowTo.Sources["test"] != "memory" {
		t.Fatalf("ByRun = %+v, %v", got, err)
	}

	if err := st.Save(ctx, dbtest.ProjectLoom, "r-b1", b, brief.Usage{}); !errors.Is(err, brief.ErrRunNotFound) {
		t.Errorf("a run of another project: err = %v, want ErrRunNotFound", err)
	}
	b.Tokens = -1
	if err := st.Save(ctx, dbtest.ProjectHOS, "r-b1", b, brief.Usage{}); err == nil {
		t.Error("a brief that violates schemas/code-brief.json was stored")
	}
}
