//go:build integration

package learn_test

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/learn"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestLearn_AC5_dbStoreRoundTripsAProposal(t *testing.T) {
	env := dbtest.New(t)
	store := learn.DBStore{DB: env.DB}
	decided := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
	p := learn.Proposal{
		ID: "01JLEARN0000000000000000P1", ProjectID: dbtest.ProjectHOS, Kind: learn.KindGap, Status: learn.StatusProposed,
		Evidence:  []learn.Evidence{{RunID: "run-1", CaseID: "c1", Excerpt: "no skill fits"}},
		Draft:     learn.Draft{Signature: "gap:perf", Summary: "Enable k6-perf.", EnableSkill: "k6-perf", StrategyBody: &common.StrategyBody{Key: "pin", Title: "Pin", Status: common.StrategyStatusDraft}},
		CreatedAt: time.Date(2026, 10, 7, 8, 0, 0, 0, time.UTC),
	}
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	p.Status, p.Reviewer, p.ReviewComment, p.DecidedAt = learn.StatusApproved, "maria", "ok", &decided
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save again: %v", err)
	}

	got, err := store.Get(ctx, dbtest.ProjectHOS, p.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != learn.StatusApproved || got.Reviewer != "maria" || got.ReviewComment != "ok" || got.DecidedAt == nil || !got.DecidedAt.Equal(decided) {
		t.Errorf("got %+v", got)
	}
	if got.Draft.EnableSkill != "k6-perf" || got.Draft.StrategyBody == nil || got.Draft.Signature != "gap:perf" || len(got.Evidence) != 1 || got.Evidence[0].RunID != "run-1" {
		t.Errorf("draft or evidence lost: %+v", got)
	}
	list, err := store.List(ctx, dbtest.ProjectHOS)
	if err != nil || len(list) != 1 || list[0].ID != p.ID {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if other, err := store.List(ctx, dbtest.ProjectLoom); err != nil || len(other) != 0 {
		t.Errorf("another project sees %+v, %v", other, err)
	}
	if _, err := store.Get(ctx, dbtest.ProjectLoom, p.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Get from another project = %v, want ErrNotFound", err)
	}

	var rows []models.StrategyProposal
	err = env.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		return tx.Where("id = ?", p.ID).Find(&rows).Error
	})
	if err != nil || len(rows) != 1 || rows[0].Kind != "gap" || rows[0].Status != "approved" {
		t.Errorf("row = %+v, %v", rows, err)
	}
}

func TestLearn_AC5_engineRunsOnTheDBStore(t *testing.T) {
	env := dbtest.New(t)
	e := newEnv(t)
	eng, err := learn.New(learn.Deps{Store: learn.DBStore{DB: env.DB}, Source: e.src, Bus: e.bus}, learn.Options{Clock: e.clock})
	if err != nil {
		t.Fatal(err)
	}
	g := strategiesGap("c1")
	g.ProjectID = dbtest.ProjectHOS
	for i := 0; i < 2; i++ {
		if err := eng.ProposeGap(ctx, g); err != nil {
			t.Fatalf("ProposeGap: %v", err)
		}
	}
	list, err := learn.DBStore{DB: env.DB}.List(ctx, dbtest.ProjectHOS)
	if err != nil || len(list) != 1 || list[0].Kind != learn.KindGap {
		t.Fatalf("proposals = %+v, %v; want one", list, err)
	}
}
