//go:build integration

package tickets_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/tickets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	libtickets "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
)

func dbRecord(t *testing.T, ref string) tickets.Record {
	t.Helper()
	tk, _, err := libtickets.Parse(common.TicketSourcePasted, []byte(goodMarkdown(longWhy)))
	if err != nil {
		t.Fatal(err)
	}
	return tickets.Record{Ref: ref, Source: common.TicketSourcePasted, RawText: "raw", Ticket: tk, GateStatus: tickets.GatePass}
}

func TestTickets_AC6_dbStoreRoundTripAndIsolation(t *testing.T) {
	env := dbtest.New(t)
	store := tickets.NewDBStore(env.DB)
	ctx := context.Background()
	c1 := dbtest.Claims(dbtest.TenantOne, "")
	c2 := dbtest.Claims(dbtest.TenantTwo, "")

	a, err := store.Create(ctx, c1, dbtest.ProjectHOS, dbRecord(t, ""))
	if err != nil || a.Ref != "LOCAL-1" || a.UpdatedAt.IsZero() {
		t.Fatalf("first create: %+v %v", a, err)
	}
	b, err := store.Create(ctx, c1, dbtest.ProjectHOS, dbRecord(t, ""))
	if err != nil || b.Ref != "LOCAL-2" {
		t.Fatalf("second create: %+v %v", b, err)
	}
	loom, err := store.Create(ctx, c1, dbtest.ProjectLoom, dbRecord(t, ""))
	if err != nil || loom.Ref != "LOCAL-1" {
		t.Fatalf("LOCAL-n is per project: %+v %v", loom, err)
	}
	if _, err := store.Create(ctx, c1, dbtest.ProjectHOS, dbRecord(t, "LOCAL-1")); !errors.Is(err, tickets.ErrExists) {
		t.Errorf("duplicate ref: %v", err)
	}

	got, err := store.Get(ctx, c1, dbtest.ProjectHOS, "LOCAL-1")
	if err != nil || got.Ticket.Summary != "Retry count" || got.RawText != "raw" || got.GateStatus != tickets.GatePass || len(got.Ticket.AcceptanceCriteria) != 5 {
		t.Fatalf("get: %+v %v", got, err)
	}
	if _, err := store.Get(ctx, c1, dbtest.ProjectLoom, "LOCAL-2"); !errors.Is(err, tickets.ErrNotFound) {
		t.Errorf("a ticket of another project: %v", err)
	}
	if _, err := store.Get(ctx, c2, dbtest.ProjectHOS, "LOCAL-1"); !errors.Is(err, tickets.ErrNotFound) {
		t.Errorf("a ticket of another tenant: %v", err)
	}

	got.JiraKey = "HOS-5"
	got.Ticket.Key = "HOS-5"
	updated, err := store.Update(ctx, c1, dbtest.ProjectHOS, got, a.UpdatedAt)
	if err != nil || updated.JiraKey != "HOS-5" || !updated.UpdatedAt.After(a.UpdatedAt) {
		t.Fatalf("update: %+v %v", updated, err)
	}
	if _, err := store.Update(ctx, c1, dbtest.ProjectHOS, updated, a.UpdatedAt); !errors.Is(err, tickets.ErrStale) {
		t.Errorf("stale update: %v", err)
	}
	if byKey, err := store.Get(ctx, c1, dbtest.ProjectHOS, "HOS-5"); err != nil || byKey.Ref != "LOCAL-1" {
		t.Errorf("get by Jira key: %+v %v", byKey, err)
	}
	if _, err := store.Create(ctx, c1, dbtest.ProjectHOS, dbRecord(t, "HOS-5")); !errors.Is(err, tickets.ErrExists) {
		t.Errorf("a ref equal to a linked key: %v", err)
	}

	recs, next, err := store.List(ctx, c1, dbtest.ProjectHOS, tickets.ListFilter{Limit: 1})
	if err != nil || len(recs) != 1 || next == "" || recs[0].Ref != "LOCAL-1" {
		t.Fatalf("page 1: %+v %q %v", recs, next, err)
	}
	recs, next, err = store.List(ctx, c1, dbtest.ProjectHOS, tickets.ListFilter{Limit: 1, Cursor: next})
	if err != nil || len(recs) != 1 || next != "" || recs[0].Ref != "LOCAL-2" {
		t.Fatalf("page 2: %+v %q %v", recs, next, err)
	}
	if recs, _, _ := store.List(ctx, c1, dbtest.ProjectHOS, tickets.ListFilter{Limit: 10, GateStatus: tickets.GateFail}); len(recs) != 0 {
		t.Errorf("filter: %+v", recs)
	}

	if err := store.Audit(ctx, c1, dbtest.ProjectHOS, tickets.ActionLinkJira, map[string]any{"ref": "LOCAL-1"}); err != nil {
		t.Fatalf("audit: %v", err)
	}
	var rows int64
	if err := env.WithTenant(ctx, c1, func(tx *gorm.DB) error {
		return tx.Model(&models.Audit{}).Where("action = ?", tickets.ActionLinkJira).Count(&rows).Error
	}); err != nil || rows != 1 {
		t.Errorf("audit rows %d %v", rows, err)
	}
}

func TestTickets_AC6_dbStoreActivityReadsRunsStepsAndStageOutputs(t *testing.T) {
	env := dbtest.New(t)
	store := tickets.NewDBStore(env.DB)
	ctx := context.Background()
	c1 := dbtest.Claims(dbtest.TenantOne, "")
	rec, err := store.Create(ctx, c1, dbtest.ProjectHOS, dbRecord(t, ""))
	if err != nil {
		t.Fatal(err)
	}

	empty, err := store.Activity(ctx, c1, dbtest.ProjectHOS, rec.Ref)
	if err != nil || len(empty.Runs) != 0 || empty.Steps != nil || empty.Completeness != nil {
		t.Fatalf("before any run: %+v %v", empty, err)
	}

	report, _ := json.Marshal(common.CompletenessReport{Passed: false, Score: 0.5, Missing: []common.MissingField{{Field: "why", Kind: "malformed"}}})
	assess, _ := json.Marshal(common.AcAssessment{Passed: true, Mean: 4})
	steps, _ := json.Marshal(common.TestStepSet{Revision: 2, Status: "accepted", Source: "human", Steps: []common.Step{{ID: "s1", ACID: "AC-1", Order: 1, Action: "a", Expected: "e", Kind: "manual"}}})
	env.Admin(func(tx *gorm.DB) {
		start := time.Now().UTC()
		for _, r := range []models.Run{
			{ID: "run-1", ProjectID: dbtest.ProjectHOS, TicketRef: rec.Ref, Pass: 1, Mode: "server", Status: "finished", Trigger: "manual", StartedAt: start.Add(-time.Hour)},
			{ID: "run-2", ProjectID: dbtest.ProjectHOS, TicketRef: rec.Ref, Pass: 2, Mode: "server", Status: "running", Trigger: "manual", StartedAt: start},
		} {
			if err := tx.Create(&r).Error; err != nil {
				t.Fatalf("run: %v", err)
			}
		}
		for _, sr := range []models.StageResult{
			{ID: "sr-1", RunID: "run-1", Stage: "S01", Status: "done", Output: datatypes.JSON(report), StartedAt: start.Add(-time.Hour)},
			{ID: "sr-2", RunID: "run-1", Stage: "S02", Status: "done", Output: datatypes.JSON(assess), StartedAt: start.Add(-time.Hour)},
		} {
			if err := tx.Create(&sr).Error; err != nil {
				t.Fatalf("stage result: %v", err)
			}
		}
		if err := tx.Create(&models.TestStepSet{ID: "ts-1", ProjectID: dbtest.ProjectHOS, RunID: "run-1", TicketRef: rec.Ref, Revision: 2, Status: "accepted", Source: "human", Body: datatypes.JSON(steps)}).Error; err != nil {
			t.Fatalf("steps: %v", err)
		}
	})

	act, err := store.Activity(ctx, c1, dbtest.ProjectHOS, rec.Ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(act.Runs) != 2 || act.Runs[0].ID != "run-2" {
		t.Errorf("runs newest first: %+v", act.Runs)
	}
	if act.Steps == nil || act.Steps.Revision != 2 || act.Steps.Status != "accepted" {
		t.Errorf("steps %+v", act.Steps)
	}
	if act.Completeness == nil || act.Completeness.Passed || act.Assessment == nil || !act.Assessment.Passed || act.GateRunID != "run-1" {
		t.Errorf("gate outputs: %+v %+v run %q", act.Completeness, act.Assessment, act.GateRunID)
	}
	if _, err := store.Activity(ctx, c1, dbtest.ProjectLoom, rec.Ref); !errors.Is(err, tickets.ErrNotFound) {
		t.Errorf("activity of another project: %v", err)
	}
}
