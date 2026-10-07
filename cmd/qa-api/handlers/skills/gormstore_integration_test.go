//go:build integration

package skills_test

import (
	"context"
	"encoding/json"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/skills"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// Needs the compose Postgres with db/migrations applied through 009 (make schema);
// DATABASE_URL overrides the default URL.
func TestSkillsIntegration_GormStoreRoundTripsCatalogPinsReferencesAndSelftests(t *testing.T) {
	env := dbtest.New(t)
	claims := dbtest.Claims(dbtest.TenantOne, "")
	ctx := auth.WithClaims(context.Background(), claims)
	store := skills.NewGormStore(env.DB, auth.ClaimsFrom)

	m := manifestOf("redis-inject", common.CostClassLow)
	entry := skills.CatalogEntry{
		Key: m.Key, Version: m.Version, Maturity: string(common.MaturityProposed), Title: m.Title, Proves: m.Proves,
		Origin: skills.OriginImported, SourceDigest: "abc", CostClass: common.CostClassLow, ProjectID: dbtest.ProjectHOS, Manifest: m,
	}
	entry.Manifest.Maturity = common.MaturityProposed
	if err := store.InsertSkill(ctx, entry); err != nil {
		t.Fatalf("InsertSkill: %v", err)
	}
	if err := store.InsertSkill(ctx, entry); err != skills.ErrDuplicate {
		t.Fatalf("second InsertSkill = %v, want ErrDuplicate", err)
	}
	got, found, err := store.Skill(ctx, "redis-inject")
	if err != nil || !found || got.Origin != "imported" || got.SourceDigest != "abc" || got.Maturity != "proposed" || got.ProjectID != dbtest.ProjectHOS || got.CostClass != common.CostClassLow {
		t.Fatalf("Skill = %+v, %v, %v", got, found, err)
	}
	if err := store.SetMaturity(ctx, "redis-inject", "deprecated"); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := store.Skill(ctx, "redis-inject"); got.Maturity != "deprecated" || got.Manifest.Maturity != common.MaturityDeprecated {
		t.Errorf("after SetMaturity = %+v", got)
	}
	if err := store.SetMaturity(ctx, "nope", "approved"); err != skills.ErrNotFound {
		t.Errorf("SetMaturity unknown = %v", err)
	}
	if cat, err := store.Catalog(ctx); err != nil || len(cat) != 1 {
		t.Errorf("Catalog = %v, %v", cat, err)
	}

	pin := skills.Pin{ProjectID: dbtest.ProjectHOS, Key: "redis-inject", Version: "1.2.0", Enabled: true, Origin: "imported", SourceDigest: "abc"}
	for i := 0; i < 2; i++ {
		if err := store.SavePin(ctx, pin); err != nil {
			t.Fatalf("SavePin #%d: %v", i+1, err)
		}
	}
	pin.Enabled = false
	if err := store.SavePin(ctx, pin); err != nil {
		t.Fatal(err)
	}
	if p, ok, err := store.Pin(ctx, dbtest.ProjectHOS, "redis-inject"); err != nil || !ok || p.Enabled {
		t.Errorf("Pin = %+v, %v, %v", p, ok, err)
	}
	if pins, _ := store.Pins(ctx, dbtest.ProjectHOS); len(pins) != 1 {
		t.Errorf("Pins = %v", pins)
	}

	env.Admin(func(tx *gorm.DB) {
		run := models.Run{ID: "r-sk", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-1", Pass: 1, Mode: "fresh", Status: "queued", Trigger: "manual"}
		if err := tx.Create(&run).Error; err != nil {
			t.Fatal(err)
		}
		key := "redis-inject"
		if err := tx.Create(&models.RunCase{ID: "rc-sk", RunID: "r-sk", ACID: "AC-1", SkillKey: &key}).Error; err != nil {
			t.Fatal(err)
		}
	})
	refs, err := store.References(ctx, "redis-inject")
	if err != nil || refs != (skills.Refs{RunCases: 1}) {
		t.Fatalf("References = %+v, %v, want one run case and no enabled pin", refs, err)
	}

	st := skills.Selftest{ID: "st-1", ProjectID: dbtest.ProjectHOS, SkillKey: "redis-inject", Version: "1.2.0", Status: skills.StatusRunning}
	if err := store.InsertSelftest(ctx, st); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateSelftest(ctx, "st-1", skills.StatusOK, []byte(`{"status":"pass"}`)); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateSelftest(ctx, "st-none", skills.StatusOK, nil); err != skills.ErrNotFound {
		t.Errorf("UpdateSelftest unknown = %v", err)
	}
	latest, ok, err := store.LatestSelftest(ctx, dbtest.ProjectHOS, "redis-inject")
	if err != nil || !ok || latest.Status != "ok" || string(latest.Output) != `{"status": "pass"}` && string(latest.Output) != `{"status":"pass"}` {
		t.Fatalf("LatestSelftest = %+v, %v, %v", latest, ok, err)
	}

	env.Admin(func(tx *gorm.DB) {
		if err := tx.Where("id = ?", "rc-sk").Delete(&models.RunCase{}).Error; err != nil {
			t.Fatal(err)
		}
	})
	if err := store.DeleteSkill(ctx, "redis-inject"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Skill(ctx, "redis-inject"); found {
		t.Error("the row survived DeleteSkill")
	}
	if _, ok, _ := store.LatestSelftest(ctx, dbtest.ProjectHOS, "redis-inject"); ok {
		t.Error("self-tests survived DeleteSkill")
	}
	if _, ok, _ := store.Pin(ctx, dbtest.ProjectHOS, "redis-inject"); ok {
		t.Error("the disabled pin survived DeleteSkill")
	}
}

func TestSkillsIntegration_SelftestRowsAreTenantIsolated(t *testing.T) {
	env := dbtest.New(t)
	one := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantOne, ""))
	two := auth.WithClaims(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""))
	store := skills.NewGormStore(env.DB, auth.ClaimsFrom)

	env.Admin(func(tx *gorm.DB) {
		m := manifestOf("gotest-unit", common.CostClassLow)
		raw, _ := json.Marshal(m)
		if err := tx.Create(&models.Skill{ID: "sk-iso", SkillKey: m.Key, Version: m.Version, Maturity: "approved", Manifest: raw, Origin: "bundled"}).Error; err != nil {
			t.Fatal(err)
		}
	})
	if err := store.InsertSelftest(one, skills.Selftest{ID: "st-iso", ProjectID: dbtest.ProjectHOS, SkillKey: "gotest-unit", Version: "1.2.0", Status: skills.StatusOK}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.LatestSelftest(two, dbtest.ProjectHOS, "gotest-unit"); err != nil || ok {
		t.Errorf("tenant two read tenant one's self-test: %v, %v", ok, err)
	}
	if _, ok, _ := store.LatestSelftest(one, dbtest.ProjectHOS, "gotest-unit"); !ok {
		t.Error("tenant one cannot read its own self-test")
	}
	if cat, _ := store.Catalog(two); len(cat) != 1 || cat[0].Key != "gotest-unit" {
		t.Errorf("a platform catalog row (project_id null) must be visible to every tenant: %v", cat)
	}
}
