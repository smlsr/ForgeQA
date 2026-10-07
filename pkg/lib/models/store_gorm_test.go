//go:build integration

package models_test

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	dbmodels "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
)

func TestModels_AC6_GormRouteStoreAndLedgerUnderRLS(t *testing.T) {
	e := dbtest.New(t)
	other := dbtest.ProjectLoom
	hos := dbtest.ProjectHOS
	e.Admin(func(tx *gorm.DB) {
		rows := []dbmodels.ModelRoute{
			{ID: "r-platform-judge", Logical: models.QAJudge, Provider: models.ProviderMock, Model: "platform"},
			{ID: "r-other-judge", ProjectID: &other, Logical: models.QAJudge, Provider: models.ProviderOpenAI, Model: "other"},
		}
		for _, r := range rows {
			if err := tx.Create(&r).Error; err != nil {
				t.Fatal(err)
			}
		}
	})
	ctx := context.Background()
	store := models.NewGormRouteStore(e.DB)

	got, err := store.Routes(ctx, hos)
	if err != nil {
		t.Fatalf("Routes: %v", err)
	}
	if len(got) != 1 || got[0].Model != "platform" || got[0].ProjectID != "" {
		t.Fatalf("p-hos sees %+v, want only the platform row", got)
	}

	temp := 0.25
	mine := []models.Route{{Logical: models.QAJudge, Provider: models.ProviderAnthropic, Model: "claude", MaxTokens: 900, Temperature: &temp, PriceInMicrosPer1k: 3000, PriceOutMicrosPer1k: 15000}}
	if err := store.ReplaceRoutes(ctx, hos, mine); err != nil {
		t.Fatalf("ReplaceRoutes: %v", err)
	}
	resolved, err := models.NewResolver(store, models.Config{}).Resolve(ctx, hos, models.QAJudge)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Source != models.SourceProject || resolved.Model != "claude" || resolved.MaxTokens != 900 ||
		resolved.Temperature == nil || *resolved.Temperature != 0.25 || resolved.PriceOutMicrosPer1k != 15000 {
		t.Fatalf("resolved = %+v", resolved)
	}
	if err := store.ReplaceRoutes(ctx, hos, nil); err != nil {
		t.Fatal(err)
	}
	back, _ := models.NewResolver(store, models.Config{}).Resolve(ctx, hos, models.QAJudge)
	if back.Source != models.SourcePlatform {
		t.Fatalf("after clearing the project rows resolution gave %+v, want the platform default", back)
	}

	ledger := models.NewGormLedger(e.DB)
	for _, cost := range []int64{1_500_000, 2_000_000} {
		entry := common.LedgerEntry{ProjectID: hos, RunID: "run-sum", Kind: models.KindModelCall, Model: models.QAJudge, Stage: "S10", TokensIn: 10, TokensOut: 5, CostUsdMicros: cost, WallMs: 12}
		if err := ledger.Append(ctx, entry); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	if err := ledger.Append(ctx, common.LedgerEntry{ProjectID: hos, RunID: "run-other", Kind: models.KindModelCall, CostUsdMicros: 9}); err != nil {
		t.Fatal(err)
	}
	total, err := ledger.RunSpend(ctx, hos, "run-sum")
	if err != nil || total != 3_500_000 {
		t.Fatalf("RunSpend = %d, %v, want 3500000", total, err)
	}
	if err := ledger.Append(ctx, common.LedgerEntry{RunID: "r", Kind: "model_call"}); err == nil {
		t.Fatal("an entry without a project must be refused")
	}

	budget := models.NewBudget(ledger, models.FixedLimit(3_500_000), nil)
	if err := budget.Check(models.WithWork(ctx, models.Work{ProjectID: hos}), "run-sum"); err == nil {
		t.Fatal("budget at its limit must stop the run")
	}
}
