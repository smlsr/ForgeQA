//go:build integration

package queue

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL.

func seedRun(t *testing.T, tx *gorm.DB, project, id, ticket string, pass int, mode, phase string) {
	t.Helper()
	p := phase
	run := models.Run{ID: id, ProjectID: project, TicketRef: ticket, Pass: pass, Mode: mode, Status: "running", Trigger: "manual", Phase: &p}
	if err := tx.Create(&run).Error; err != nil {
		t.Fatal(err)
	}
}

func seedItem(t *testing.T, tx *gorm.DB, project, id, run, ticket string, state common.WorkState, stage, reason string, at time.Time) {
	t.Helper()
	item := models.WorkQueueItem{ID: id, ProjectID: project, RunID: &run, TicketRef: ticket, State: string(state), UpdatedAt: at}
	if stage != "" {
		item.Stage = &stage
	}
	if reason != "" {
		item.Reason = &reason
	}
	if err := tx.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
}

func seedWorkQueue(t *testing.T, env *dbtest.Env) time.Time {
	t.Helper()
	base := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
	env.Admin(func(tx *gorm.DB) {
		seedRun(t, tx, dbtest.ProjectHOS, "r-run", "FQA-1", 2, "retest", "B")
		seedRun(t, tx, dbtest.ProjectHOS, "r-clar", "FQA-2", 1, "fresh", "A")
		seedRun(t, tx, dbtest.ProjectHOS, "r-plan", "FQA-3", 1, "fresh", "B")
		seedRun(t, tx, dbtest.ProjectHOS, "r-steps", "FQA-4", 1, "fresh", "B")
		seedRun(t, tx, dbtest.ProjectHOS, "r-old", "FQA-5", 1, "fresh", "C")
		seedRun(t, tx, dbtest.ProjectOther, "r-other", "OTH-1", 1, "fresh", "A")

		seedItem(t, tx, dbtest.ProjectHOS, "w-run", "r-run", "FQA-1", common.WorkStateRunning, "S05", "", base.Add(5*time.Minute))
		seedItem(t, tx, dbtest.ProjectHOS, "w-clar", "r-clar", "FQA-2", common.WorkStateAwaitingClarification, "S02", "need the target environment", base.Add(4*time.Minute))
		seedItem(t, tx, dbtest.ProjectHOS, "w-plan", "r-plan", "FQA-3", common.WorkStateAwaitingPlanApproval, "S06", "plan_approval", base.Add(3*time.Minute))
		seedItem(t, tx, dbtest.ProjectHOS, "w-steps", "r-steps", "FQA-4", common.WorkStateAwaitingStepsAccept, "S07", "steps_accept", base.Add(2*time.Minute))
		seedItem(t, tx, dbtest.ProjectHOS, "w-old", "r-old", "FQA-5", common.WorkStateKickedBack, "S09", "ac gaps", base.Add(time.Minute))
		seedItem(t, tx, dbtest.ProjectOther, "w-other", "r-other", "OTH-1", common.WorkStateRunning, "S01", "", base)

		for _, c := range []models.Clarification{
			{ID: "cl-answered", ProjectID: dbtest.ProjectHOS, RunID: "r-clar", Stage: "S02", Questions: []byte(`[]`), Status: "answered", CreatedAt: base.Add(-2 * time.Hour)},
			{ID: "cl-open", ProjectID: dbtest.ProjectHOS, RunID: "r-clar", Stage: "S02", Questions: []byte(`[]`), Status: "open", CreatedAt: base.Add(-time.Hour)},
		} {
			if err := tx.Create(&c).Error; err != nil {
				t.Fatal(err)
			}
		}
		run := func(s string) *string { return &s }
		for _, a := range []models.Approval{
			{ID: "ap-decided", ProjectID: dbtest.ProjectHOS, RunID: run("r-plan"), Kind: "plan", State: "approved", RequestedBy: "agent", CreatedAt: base.Add(-2 * time.Hour)},
			{ID: "ap-plan", ProjectID: dbtest.ProjectHOS, RunID: run("r-plan"), Kind: "plan", State: "pending", RequestedBy: "agent", CreatedAt: base.Add(-time.Hour)},
			{ID: "ap-steps", ProjectID: dbtest.ProjectHOS, RunID: run("r-steps"), Kind: "steps", State: "pending", RequestedBy: "agent", CreatedAt: base.Add(-time.Hour)},
		} {
			if err := tx.Create(&a).Error; err != nil {
				t.Fatal(err)
			}
		}
	})
	return base
}

func byID(items []Item) map[string]Item {
	m := map[string]Item{}
	for _, it := range items {
		m[it.ID] = it
	}
	return m
}

func TestWorkIntegration_AC1_ListJoinsRunsAndAwaitingIds(t *testing.T) {
	env := dbtest.New(t)
	base := seedWorkQueue(t, env)
	store := NewGormStore(env.DB)
	ctx := context.Background()

	items, err := store.List(ctx, dbtest.Claims(dbtest.TenantOne, ""), Query{ProjectID: dbtest.ProjectHOS, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 {
		t.Fatalf("items = %d, want the 5 of p-hos only", len(items))
	}
	for i, id := range []string{"w-run", "w-clar", "w-plan", "w-steps", "w-old"} {
		if items[i].ID != id {
			t.Errorf("position %d = %s, want %s (newest first)", i, items[i].ID, id)
		}
	}
	got := byID(items)

	run := got["w-run"]
	if run.TicketRef != "FQA-1" || run.State != common.WorkStateRunning || run.Stage != "S05" || run.Pass == nil || *run.Pass != 2 ||
		run.Mode == nil || *run.Mode != "retest" || run.Phase != "B" || run.RunID != "r-run" || !run.UpdatedAt.Equal(base.Add(5*time.Minute)) {
		t.Errorf("running item = %+v", run)
	}
	if run.ClarificationID != "" || run.ApprovalID != "" || run.AwaitingReason != "" {
		t.Errorf("a running item carries awaiting data: %+v", run)
	}
	clar := got["w-clar"]
	if clar.State != common.WorkStateAwaitingClarification || clar.ClarificationID != "cl-open" || clar.AwaitingReason != "need the target environment" || clar.ApprovalID != "" {
		t.Errorf("clarification item = %+v", clar)
	}
	if plan := got["w-plan"]; plan.ApprovalID != "ap-plan" || plan.ClarificationID != "" {
		t.Errorf("plan item = %+v", plan)
	}
	if steps := got["w-steps"]; steps.ApprovalID != "ap-steps" {
		t.Errorf("steps item = %+v", steps)
	}
	if old := got["w-old"]; old.ApprovalID != "" || old.ClarificationID != "" || old.Reason != "ac gaps" || old.AwaitingReason != "" {
		t.Errorf("kicked-back item = %+v", old)
	}
}

func TestWorkIntegration_AC5_FiltersAndKeysetPaging(t *testing.T) {
	env := dbtest.New(t)
	seedWorkQueue(t, env)
	store := NewGormStore(env.DB)
	ctx := context.Background()
	claims := dbtest.Claims(dbtest.TenantOne, "")

	running, err := store.List(ctx, claims, Query{ProjectID: dbtest.ProjectHOS, State: common.WorkStateRunning, Limit: 50})
	if err != nil || len(running) != 1 || running[0].ID != "w-run" {
		t.Fatalf("state filter = %+v, %v", running, err)
	}
	phaseB, err := store.List(ctx, claims, Query{ProjectID: dbtest.ProjectHOS, Phase: common.PhaseB, Limit: 50})
	if err != nil || len(phaseB) != 3 {
		t.Fatalf("phase filter = %d items, %v (want the three phase B runs)", len(phaseB), err)
	}

	first, err := store.List(ctx, claims, Query{ProjectID: dbtest.ProjectHOS, Limit: 2})
	if err != nil || len(first) != 3 {
		t.Fatalf("first page asks for limit+1: %d, %v", len(first), err)
	}
	next, err := store.List(ctx, claims, Query{ProjectID: dbtest.ProjectHOS, Limit: 2, After: &Position{UpdatedAt: first[1].UpdatedAt, ID: first[1].ID}})
	if err != nil || len(next) != 3 || next[0].ID != "w-plan" || next[2].ID != "w-old" {
		t.Fatalf("second page = %+v, %v", next, err)
	}

	empty, err := store.List(ctx, claims, Query{ProjectID: dbtest.ProjectLoom, Limit: 50})
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty project = %+v, %v", empty, err)
	}
}

func TestWorkIntegration_AC2_OtherTenantSeesNothing(t *testing.T) {
	env := dbtest.New(t)
	seedWorkQueue(t, env)
	store := NewGormStore(env.DB)

	items, err := store.List(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""), Query{ProjectID: dbtest.ProjectHOS, Limit: 50})
	if err != nil || len(items) != 0 {
		t.Fatalf("tenant t2 reads p-hos: %+v, %v", items, err)
	}
	other, err := store.List(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""), Query{ProjectID: dbtest.ProjectOther, Limit: 50})
	if err != nil || len(other) != 1 || other[0].TicketRef != "OTH-1" {
		t.Fatalf("tenant t2 reads its own project: %+v, %v", other, err)
	}
}

func TestWorkIntegration_AC1_HTTPOverPostgres(t *testing.T) {
	env := dbtest.New(t)
	seedWorkQueue(t, env)
	h := router(t, NewGormStore(env.DB))

	rec := get(h, WorkPath+"?state=awaiting_clarification", "tok-t1-qa", dbtest.ProjectHOS)
	p := decode(t, rec)
	if rec.Code != 200 || len(p.Items) != 1 || p.Items[0]["state"] != "awaiting_clarification" || p.Items[0]["clarificationId"] != "cl-open" || p.Items[0]["ticketRef"] != "FQA-2" {
		t.Fatalf("parked run: %d %s", rec.Code, rec.Body)
	}
	rec = get(h, WorkPath+"?state=running", "tok-t1-qa", dbtest.ProjectHOS)
	p = decode(t, rec)
	if len(p.Items) != 1 || p.Items[0]["stage"] != "S05" || p.Items[0]["pass"] != float64(2) {
		t.Fatalf("running run: %d %s", rec.Code, rec.Body)
	}
	if rec := get(h, WorkPath, "tok-t2-qa", dbtest.ProjectHOS); rec.Code != 404 {
		t.Fatalf("other tenant: %d %s", rec.Code, rec.Body)
	}
	rec = get(h, WorkPath, "tok-t1-loom", dbtest.ProjectLoom)
	if rec.Code != 200 || rec.Body.String() != "{\"items\":[],\"nextCursor\":null}" {
		t.Fatalf("empty project: %d %q", rec.Code, rec.Body)
	}
}
