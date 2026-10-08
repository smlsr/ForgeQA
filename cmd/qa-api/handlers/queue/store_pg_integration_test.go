//go:build integration

package queue_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/queue"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
)

func mustExec(t *testing.T, tx *gorm.DB, sql string, args ...any) {
	t.Helper()
	if err := tx.Exec(sql, args...).Error; err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func seedRun(t *testing.T, tx *gorm.DB, id, project, ticket string, pass int, phase string) {
	t.Helper()
	mustExec(t, tx, `INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger, phase)
		VALUES (?, ?, ?, ?, 'server', 'running', 'api', ?)`, id, project, ticket, pass, phase)
}

func seedItem(t *testing.T, tx *gorm.DB, id, project, runID, ticket, state, reason string, at time.Time) {
	t.Helper()
	mustExec(t, tx, `INSERT INTO qa_work_queue (id, project_id, run_id, ticket_ref, state, reason, stage, updated_at)
		VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), 'S05', ?)`, id, project, runID, ticket, state, reason, at)
}

func TestWork_AC1_PostgresJoinsRunsAndTheAwaitedClarificationOrApproval(t *testing.T) {
	env := dbtest.New(t)
	at := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
	env.Admin(func(tx *gorm.DB) {
		seedRun(t, tx, "r-run", dbtest.ProjectHOS, "FQA-1", 1, "B")
		seedRun(t, tx, "r-clar", dbtest.ProjectHOS, "FQA-2", 2, "A")
		seedRun(t, tx, "r-plan", dbtest.ProjectHOS, "FQA-3", 1, "B")
		seedRun(t, tx, "r-steps", dbtest.ProjectHOS, "FQA-4", 1, "B")
		seedRun(t, tx, "r-other", dbtest.ProjectOther, "OTH-1", 1, "B")
		seedItem(t, tx, "w-run", dbtest.ProjectHOS, "r-run", "FQA-1", "running", "", at)
		seedItem(t, tx, "w-clar", dbtest.ProjectHOS, "r-clar", "FQA-2", "awaiting_clarification", "clarification", at.Add(-time.Minute))
		seedItem(t, tx, "w-plan", dbtest.ProjectHOS, "r-plan", "FQA-3", "awaiting_plan_approval", "plan_approval", at.Add(-2*time.Minute))
		seedItem(t, tx, "w-steps", dbtest.ProjectHOS, "r-steps", "FQA-4", "awaiting_steps_accept", "steps_accept", at.Add(-3*time.Minute))
		seedItem(t, tx, "w-other", dbtest.ProjectOther, "r-other", "OTH-1", "running", "", at)
		mustExec(t, tx, `INSERT INTO qa_clarifications (id, project_id, run_id, stage, questions, status) VALUES
			('c-old', ?, 'r-clar', 'S01', '[]', 'answered'), ('c-open', ?, 'r-clar', 'S01', '[]', 'open')`, dbtest.ProjectHOS, dbtest.ProjectHOS)
		mustExec(t, tx, `INSERT INTO qa_approvals (id, project_id, run_id, kind, state, requested_by) VALUES
			('a-plan', ?, 'r-plan', 'plan', 'pending', 'agent'), ('a-done', ?, 'r-plan', 'plan', 'approved', 'agent'),
			('a-steps', ?, 'r-steps', 'steps', 'pending', 'agent'), ('a-risk', ?, 'r-steps', 'risk', 'pending', 'agent')`,
			dbtest.ProjectHOS, dbtest.ProjectHOS, dbtest.ProjectHOS, dbtest.ProjectHOS)
	})

	store := queue.NewPGStore(env.DB)
	claims := dbtest.Claims(dbtest.TenantOne, "")
	items, err := store.List(context.Background(), claims, dbtest.ProjectHOS, queue.Filter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]queue.Item{}
	var order []string
	for _, it := range items {
		got[it.ID] = it
		order = append(order, it.ID)
	}
	if len(items) != 4 || order[0] != "w-run" || order[3] != "w-steps" {
		t.Fatalf("items %v, want the four p-hos items newest first (p-other is another project)", order)
	}
	if it := got["w-run"]; it.TicketRef != "FQA-1" || it.State != common.WorkStateRunning || it.Stage != "S05" || it.Pass != 1 ||
		it.Mode != "server" || it.Phase != "B" || it.RunID != "r-run" || it.ClarificationID != "" || it.ApprovalID != "" {
		t.Errorf("running item = %+v", it)
	}
	if it := got["w-clar"]; it.State != common.WorkStateAwaitingClarification || it.ClarificationID != "c-open" || it.Reason != "clarification" || it.Pass != 2 || it.Phase != "A" {
		t.Errorf("clarification item = %+v", it)
	}
	if it := got["w-plan"]; it.ApprovalID != "a-plan" || it.ClarificationID != "" {
		t.Errorf("plan approval item = %+v", it)
	}
	if it := got["w-steps"]; it.ApprovalID != "a-steps" {
		t.Errorf("steps accept item = %+v (a risk approval must not be picked)", it)
	}
	if !got["w-run"].UpdatedAt.Equal(at) {
		t.Errorf("updatedAt = %v, want %v", got["w-run"].UpdatedAt, at)
	}

	byState, err := store.List(context.Background(), claims, dbtest.ProjectHOS, queue.Filter{State: common.WorkStateAwaitingClarification, Limit: 10})
	if err != nil || len(byState) != 1 || byState[0].ID != "w-clar" {
		t.Errorf("state filter = %v, %v", byState, err)
	}
	byPhase, err := store.List(context.Background(), claims, dbtest.ProjectHOS, queue.Filter{Phase: common.PhaseA, Limit: 10})
	if err != nil || len(byPhase) != 1 || byPhase[0].ID != "w-clar" {
		t.Errorf("phase filter = %v, %v", byPhase, err)
	}

	first, err := store.List(context.Background(), claims, dbtest.ProjectHOS, queue.Filter{Limit: 2})
	if err != nil || len(first) != 2 {
		t.Fatalf("first page = %v, %v", first, err)
	}
	rest, err := store.List(context.Background(), claims, dbtest.ProjectHOS, queue.Filter{Limit: 10,
		After: &queue.Position{UpdatedAt: first[1].UpdatedAt, ID: first[1].ID}})
	if err != nil || len(rest) != 2 || rest[0].ID != "w-plan" || rest[1].ID != "w-steps" {
		t.Errorf("keyset page = %v, %v", rest, err)
	}
}

func TestWork_AC2_PostgresHidesOtherTenantsRows(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		seedRun(t, tx, "r-hos", dbtest.ProjectHOS, "FQA-1", 1, "B")
		seedItem(t, tx, "w-hos", dbtest.ProjectHOS, "r-hos", "FQA-1", "running", "", time.Now())
	})
	store := queue.NewPGStore(env.DB)
	items, err := store.List(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""), dbtest.ProjectHOS, queue.Filter{Limit: 10})
	if err != nil || len(items) != 0 {
		t.Errorf("tenant t2 reads %v, %v from a t1 project", items, err)
	}
	empty, err := store.List(context.Background(), dbtest.Claims(dbtest.TenantOne, ""), dbtest.ProjectLoom, queue.Filter{Limit: 10})
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("empty project = %v, %v", empty, err)
	}
}

func TestWork_AC4_PostgresRoundTripThroughTheHandler(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		seedRun(t, tx, "r-1", dbtest.ProjectHOS, "FQA-1", 1, "B")
		seedItem(t, tx, "w-1", dbtest.ProjectHOS, "r-1", "FQA-1", "kicked-back", "gate failed", time.Now().UTC())
	})
	h := newHandler(t, queue.NewPGStore(env.DB))
	rec := get(h, "/v1/queue/work?state=kicked-back", "tok-t1-qa", dbtest.ProjectHOS)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if p := decodePage(t, rec); len(p.Items) != 1 || p.Items[0]["reason"] != "gate failed" {
		t.Errorf("page = %+v", p)
	}
	if rec := get(h, "/v1/queue/work?state=teleporting", "tok-t1-qa", dbtest.ProjectHOS); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("teleporting = %d", rec.Code)
	}
}
