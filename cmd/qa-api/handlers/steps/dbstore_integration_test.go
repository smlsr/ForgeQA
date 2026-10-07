//go:build integration

package steps

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func dbStep(id, ac string, order int, expected string) common.Step {
	return common.Step{ID: id, ACID: ac, Order: order, Action: "act " + id, Expected: expected, Kind: common.StepKindManual}
}

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL.
func TestSteps_DBStore_revisionsCommentsAcceptAndIsolation(t *testing.T) {
	env := dbtest.New(t)
	store := NewDBStore(env.DB)
	ctx := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantOne, ""))
	other := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""))
	now := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)

	env.Admin(func(tx *gorm.DB) {
		run := models.Run{ID: "r-steps", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-101", Pass: 1, Mode: "fresh", Status: "awaiting", Trigger: "manual"}
		if err := tx.Create(&run).Error; err != nil {
			t.Fatal(err)
		}
		row, err := rowOf(dbtest.ProjectHOS, Revision{Author: "ai", CreatedAt: now, Set: common.TestStepSet{
			ID: "set-1", RunID: "r-steps", TicketRef: "FQA-101", Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi,
			Steps: []common.Step{dbStep("st_A", "AC-1", 1, "one"), dbStep("st_B", "AC-2", 2, "two")},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	})

	got, err := store.Get(ctx, dbtest.ProjectHOS, "set-1")
	if err != nil || got.Set.Revision != 1 || got.Author != "ai" || len(got.Set.Steps) != 2 || got.Set.Status != common.StepSetStatusInReview {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := store.Get(other, dbtest.ProjectHOS, "set-1"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("another tenant read the set: %v", err)
	}
	if _, err := store.Get(ctx, dbtest.ProjectLoom, "set-1"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("another project read the set: %v", err)
	}

	diff := common.StepsDiff{Changes: []common.StepChange{{StepID: "st_B", Change: "changed"}}}
	next := Revision{Author: "u-qa", CreatedAt: now.Add(time.Minute), Diff: &diff, Set: common.TestStepSet{
		ID: "set-2", RunID: "r-steps", TicketRef: "FQA-101", Revision: 2, Status: common.StepSetStatusInReview, Source: common.StepSourceHuman,
		Steps: []common.Step{dbStep("st_A", "AC-1", 1, "one"), dbStep("st_B", "AC-2", 2, "two, edited")}, Notes: "edited",
	}}
	if err := store.Create(ctx, dbtest.ProjectHOS, "set-1", next); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := store.Create(ctx, dbtest.ProjectHOS, "set-1", next); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("editing a superseded revision: %v", err)
	}
	revs, err := store.List(ctx, dbtest.ProjectHOS, "FQA-101")
	if err != nil || len(revs) != 2 || revs[0].Set.Status != common.StepSetStatusSuperseded || revs[1].Set.Notes != "edited" ||
		revs[1].Author != "u-qa" || revs[1].Diff == nil || len(revs[1].Diff.Changes) != 1 {
		t.Fatalf("List = %+v, %v", revs, err)
	}

	for _, c := range []Comment{
		{ID: "c-1", StepSetID: "set-1", Author: "u-qa", Body: "whole set", CreatedAt: now.Add(2 * time.Minute)},
		{ID: "c-2", StepSetID: "set-1", StepID: "st_B", Author: "u-qa", Body: "one step", CreatedAt: now.Add(3 * time.Minute)},
	} {
		if err := store.AddComment(ctx, dbtest.ProjectHOS, c); err != nil {
			t.Fatalf("AddComment: %v", err)
		}
	}
	if err := store.AddComment(other, dbtest.ProjectHOS, Comment{ID: "c-x", StepSetID: "set-1", Author: "x", Body: "x"}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("another tenant commented: %v", err)
	}
	cs, err := store.Comments(ctx, dbtest.ProjectHOS, "FQA-101")
	if err != nil || len(cs) != 2 || cs[0].StepID != "" || cs[1].StepID != "st_B" || cs[0].ResolvedByRevision != nil {
		t.Fatalf("Comments = %+v, %v", cs, err)
	}

	// The bus handler has no claims on its context: the store falls back to the project.
	n, err := store.ResolveComments(context.Background(), dbtest.ProjectHOS, "FQA-101", 2)
	if err != nil || n != 2 {
		t.Fatalf("ResolveComments = %d, %v", n, err)
	}
	cs, _ = store.Comments(ctx, dbtest.ProjectHOS, "FQA-101")
	if cs[0].ResolvedByRevision == nil || *cs[0].ResolvedByRevision != 2 {
		t.Errorf("resolved = %+v", cs)
	}

	acc, changed, err := store.Accept(ctx, dbtest.ProjectHOS, "set-2", "u-appr", now.Add(time.Hour))
	if err != nil || !changed || acc.Set.Status != common.StepSetStatusAccepted || acc.Set.AcceptedBy != "u-appr" || acc.Set.AcceptedAt == nil {
		t.Fatalf("Accept = %+v %v %v", acc, changed, err)
	}
	if _, changed, err := store.Accept(ctx, dbtest.ProjectHOS, "set-2", "u-appr", now); err != nil || changed {
		t.Errorf("second Accept: changed %v err %v", changed, err)
	}
	if _, _, err := store.Accept(ctx, dbtest.ProjectHOS, "set-1", "u-appr", now); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("accepting a superseded revision: %v", err)
	}
	if _, err := store.Reject(ctx, dbtest.ProjectHOS, "set-2", Comment{ID: "c-r", Author: "u-appr", Body: rejectedPrefix + "late"}, now); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("rejecting an accepted revision: %v", err)
	}
}

func TestSteps_DBStore_aNewAcceptSupersedesTheOlderAcceptedAndRejectKeepsItsReason(t *testing.T) {
	env := dbtest.New(t)
	store := NewDBStore(env.DB)
	ctx := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantOne, ""))
	now := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)

	env.Admin(func(tx *gorm.DB) {
		for i, r := range []string{"r-a", "r-b"} {
			run := models.Run{ID: r, ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-202", Pass: i + 1, Mode: "fresh", Status: "awaiting", Trigger: "manual"}
			if err := tx.Create(&run).Error; err != nil {
				t.Fatal(err)
			}
		}
	})
	arrange := func(id, run string, revision int, source common.StepSource) {
		env.Admin(func(tx *gorm.DB) {
			row, err := rowOf(dbtest.ProjectHOS, Revision{Author: "ai", CreatedAt: now, Set: common.TestStepSet{
				ID: id, RunID: run, TicketRef: "FQA-202", Revision: revision, Status: common.StepSetStatusInReview, Source: source,
				Steps: []common.Step{dbStep("st_A", "AC-1", 1, "one")},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if err := tx.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
		})
	}
	arrange("a-1", "r-a", 1, common.StepSourceAi)
	if _, _, err := store.Accept(ctx, dbtest.ProjectHOS, "a-1", "u-appr", now); err != nil {
		t.Fatal(err)
	}
	arrange("a-2", "r-b", 2, common.StepSourceAiRework)
	if _, _, err := store.Accept(ctx, dbtest.ProjectHOS, "a-2", "u-appr", now); err != nil {
		t.Fatal(err)
	}
	revs, _ := store.List(ctx, dbtest.ProjectHOS, "FQA-202")
	if revs[0].Set.Status != common.StepSetStatusSuperseded || revs[1].Set.Status != common.StepSetStatusAccepted {
		t.Errorf("after the second accept: %s, %s", revs[0].Set.Status, revs[1].Set.Status)
	}

	arrange("a-3", "r-b", 3, common.StepSourceAiRework)
	rej, err := store.Reject(ctx, dbtest.ProjectHOS, "a-3", Comment{ID: "c-rej", Author: "u-appr", Body: rejectedPrefix + "AC-3 missing"}, now)
	if err != nil || rej.Set.Status != common.StepSetStatusRejected {
		t.Fatalf("Reject = %+v, %v", rej, err)
	}
	cs, _ := store.Comments(ctx, dbtest.ProjectHOS, "FQA-202")
	if rejectionReason(cs, "a-3") != "AC-3 missing" {
		t.Errorf("reason = %q", rejectionReason(cs, "a-3"))
	}
}
