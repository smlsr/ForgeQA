//go:build integration

package s11dispose_test

import (
	"context"
	"encoding/json"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s11dispose"
)

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL. The test rolls back what it writes.
func TestS11Integration_AC1_rendersHistoryAndInventoryPersistInPostgres(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	const ref = "FQA-IT-S11"
	runs := []models.Run{
		{ID: "r-s11-1", ProjectID: dbtest.ProjectHOS, TicketRef: ref, Pass: 1, Mode: "fresh", Status: "fail", Trigger: "manual"},
		{ID: "r-s11-2", ProjectID: dbtest.ProjectHOS, TicketRef: ref, Pass: 2, Mode: "fresh", Status: "running", Trigger: "manual"},
	}
	env.Admin(func(tx *gorm.DB) {
		for _, r := range runs {
			if err := tx.Create(&r).Error; err != nil {
				t.Fatal(err)
			}
		}
		payload, _ := json.Marshal(common.Verdict{RunID: "r-s11-1", ProjectID: dbtest.ProjectHOS, TicketRef: ref, Pass: 1, Overall: common.OverallFail})
		if err := tx.Create(&models.Verdict{ID: "v-s11-1", RunID: "r-s11-1", Overall: "fail", Payload: payload}).Error; err != nil {
			t.Fatal(err)
		}
	})
	store := s11dispose.NewGormStore(env.DB)

	id1, err := store.SaveRender(ctx, dbtest.ProjectHOS, s11dispose.Render{RunID: "r-s11-2", Kind: render.KindJiraComment, Body: "first"})
	if err != nil {
		t.Fatal(err)
	}
	id2, err := store.SaveRender(ctx, dbtest.ProjectHOS, s11dispose.Render{RunID: "r-s11-2", Kind: render.KindJiraComment, Body: "second"})
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 {
		t.Errorf("a second save must update the row: %s vs %s", id1, id2)
	}
	env.Admin(func(tx *gorm.DB) {
		var rows []models.OutputRender
		if err := tx.Where("run_id = ?", "r-s11-2").Find(&rows).Error; err != nil || len(rows) != 1 || rows[0].Body != "second" {
			t.Errorf("qa_output_renders = %+v (%v)", rows, err)
		}
	})

	prev, err := store.PreviousVerdicts(ctx, dbtest.ProjectHOS, ref, 2)
	if err != nil || len(prev) != 1 || prev[0].Pass != 1 || prev[0].Overall != common.OverallFail {
		t.Errorf("previous verdicts = %+v (%v)", prev, err)
	}
	if prev, _ := store.PreviousVerdicts(ctx, dbtest.ProjectHOS, ref, 1); len(prev) != 0 {
		t.Errorf("no verdict precedes pass 1: %+v", prev)
	}

	link := s11dispose.ACLink{Path: "tests/it_test.go", TicketRef: ref, ACIDs: []string{"AC-1", "AC-2"}}
	for range 2 {
		if err := store.LinkACs(ctx, dbtest.ProjectHOS, link); err != nil {
			t.Fatal(err)
		}
	}
	env.Admin(func(tx *gorm.DB) {
		var n int64
		if err := tx.Model(&models.InventoryACMap{}).Where("ticket_ref = ?", ref).Count(&n).Error; err != nil || n != 2 {
			t.Errorf("qa_inventory_ac_map rows = %d (%v), want 2", n, err)
		}
		var files int64
		tx.Model(&models.InventoryFile{}).Where("project_id = ? AND path = ?", dbtest.ProjectHOS, "tests/it_test.go").Count(&files)
		if files != 1 {
			t.Errorf("qa_inventory_files rows = %d, want 1", files)
		}
	})
}
