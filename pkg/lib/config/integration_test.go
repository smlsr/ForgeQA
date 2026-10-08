//go:build integration

package config_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/config"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	dbmodels "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// Integration tests need the compose Postgres with db/migrations applied
// (make compose-up schema); dbtest rolls every write back.

func TestConfig_AC2_Postgres_PutWritesTheRevisionRowAndTheSettingsSnapshot(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	engine, err := config.New(config.Options{Store: config.DBStore{DB: env.DB}, Bus: bus.NewFakeBus("qa-api")})
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.Put(ctx, dbtest.ProjectHOS, config.KindThresholds, []byte(`{"coverageChangedPct":85}`), "user-7")
	if err != nil || !res.Created {
		t.Fatalf("Put = %+v, %v", res, err)
	}
	if _, err := engine.Put(ctx, dbtest.ProjectHOS, config.KindQA, []byte(`{"manualQueue":{"slaHours":48}}`), "user-7"); err != nil {
		t.Fatal(err)
	}

	var rows []dbmodels.ConfigRevision
	var proj dbmodels.Project
	if err := env.DB.WithSystem(ctx, dbtest.ProjectHOS, func(tx *gorm.DB) error {
		if err := tx.Where("project_id = ?", dbtest.ProjectHOS).Order("created_at").Find(&rows).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", dbtest.ProjectHOS).Take(&proj).Error
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Kind != "thresholds" || rows[0].Actor == nil || *rows[0].Actor != "user-7" {
		t.Fatalf("rows = %+v", rows)
	}
	var settings struct {
		ManualQueue struct {
			SLAHours int `json:"slaHours"`
		} `json:"manualQueue"`
		Budget struct {
			PerRunUsd float64 `json:"perRunUsd"`
		} `json:"budget"`
	}
	if err := json.Unmarshal(proj.Settings, &settings); err != nil || settings.ManualQueue.SLAHours != 48 || settings.Budget.PerRunUsd != 25 {
		t.Errorf("qa_projects.settings = %s (%v)", proj.Settings, err)
	}

	cfg, sources, err := engine.Effective(ctx, dbtest.ProjectHOS)
	if err != nil || cfg.Docs[config.KindThresholds]["coverageChangedPct"] != 85.0 || sources["thresholds.coverageChangedPct"] != "revision:"+res.Revision.ID {
		t.Errorf("Effective = %v %v %v", cfg.Docs[config.KindThresholds]["coverageChangedPct"], sources["thresholds.coverageChangedPct"], err)
	}
}

func TestConfig_AC5_Postgres_RollbackIsANewRowThatRemembersItsTarget(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	engine, _ := config.New(config.Options{Store: config.DBStore{DB: env.DB}, Clock: tickClock{}})
	first, err := engine.Put(ctx, dbtest.ProjectHOS, config.KindThresholds, []byte(`{"coverageChangedPct":85}`), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Put(ctx, dbtest.ProjectHOS, config.KindThresholds, []byte(`{"coverageChangedPct":90}`), "u1"); err != nil {
		t.Fatal(err)
	}
	rb, err := engine.Rollback(ctx, dbtest.ProjectHOS, first.Revision.ID, "u2")
	if err != nil || !rb.Created {
		t.Fatalf("Rollback = %+v, %v", rb, err)
	}
	items, _, err := engine.Revisions(ctx, dbtest.ProjectHOS, config.KindThresholds, 10, "")
	if err != nil || len(items) != 3 || items[0].ID != rb.Revision.ID || items[0].RollbackOf != first.Revision.ID || items[0].Actor != "u2" {
		t.Fatalf("revisions = %+v, %v", items, err)
	}
	view, _ := engine.EffectiveKind(ctx, dbtest.ProjectHOS, config.KindThresholds)
	if view.Config["coverageChangedPct"] != 85.0 {
		t.Errorf("after rollback = %v", view.Config["coverageChangedPct"])
	}
}

func TestConfig_AC3_Postgres_AnInvalidBodyWritesNoRowAndAnUnknownProjectIsNotFound(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	engine, _ := config.New(config.Options{Store: config.DBStore{DB: env.DB}})
	if _, err := engine.Put(ctx, dbtest.ProjectHOS, config.KindQA, []byte(`{"pipeline":{"planApproval":"maybe"}}`), "u"); err == nil {
		t.Fatal("invalid body accepted")
	}
	var n int64
	err := env.DB.WithSystem(ctx, dbtest.ProjectHOS, func(tx *gorm.DB) error {
		return tx.Model(&dbmodels.ConfigRevision{}).Where("project_id = ?", dbtest.ProjectHOS).Count(&n).Error
	})
	if err != nil || n != 0 {
		t.Errorf("%d rows after an invalid PUT (%v)", n, err)
	}
	if _, _, err := engine.Effective(ctx, "p-missing"); !errors.Is(err, config.ErrNotFound) {
		t.Errorf("unknown project: %v", err)
	}
}

// tickClock returns a later instant on every call, so created_at orders rows
// that one test writes within the same transaction (now() is constant there).
type tickClock struct{}

var tick = time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)

func (tickClock) Now() time.Time                             { tick = tick.Add(time.Second); return tick }
func (tickClock) Sleep(context.Context, time.Duration) error { return nil }
