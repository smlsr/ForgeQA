//go:build integration

package models_test

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	dbmodels "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Integration tests need the compose Postgres with db/migrations applied
// (make compose-up schema); dbtest rolls every write back.

const judgeSchema = `{"type":"object","required":["verdict"],"properties":{"verdict":{"enum":["PASS","FAIL"]}}}`

func TestModels_AC1_Postgres_RouteToMockWritesALedgerRowWithPricedCost(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	routes := models.DBRoutes{DB: env.DB}
	ledger := models.DBLedger{DB: env.DB}
	fb := bus.NewFakeBus("qa-worker")

	if err := routes.Upsert(ctx, dbtest.ProjectHOS, []models.Route{{
		Logical: models.LogicalJudge, Provider: models.ProviderMock, Model: "mock-judge",
		PriceInMicrosPer1k: 1_000_000, PriceOutMicrosPer1k: 2_000_000,
	}}); err != nil {
		t.Fatal(err)
	}
	mock := models.NewMock()
	schema := judgeSchema
	req := common.ModelRequest{
		Logical: models.LogicalJudge, RunID: "run-int-1", Stage: common.StageS10, JSONSchema: &schema,
		Messages: []common.ModelMessage{{Role: "user", Content: "Did the login work?"}},
	}
	mock.On(models.PromptHash(req), models.MockReply{Text: `{"verdict":"PASS"}`, TokensIn: 1200, TokensOut: 300})

	router, err := models.New(models.Options{
		Routes: routes, Providers: map[string]models.Provider{models.ProviderMock: mock}, Clock: clock.NewFake(clock.Real{}.Now()),
		Ledger: models.EventedSink{Inner: ledger, Publisher: fb},
		Budget: &models.Budget{Spend: ledger},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := router.Complete(models.WithScope(ctx, models.Scope{ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-1", PRRef: "pr-1"}), req)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if string(resp.JSON) != `{"verdict":"PASS"}` || resp.CostUsdMicros != 1_800_000 {
		t.Errorf("resp = %+v", resp)
	}

	var rows []dbmodels.WorkLedger
	if err := env.WithSystem(ctx, dbtest.ProjectHOS, func(tx *gorm.DB) error {
		return tx.Where("run_id = ?", "run-int-1").Find(&rows).Error
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("qa_work_ledger rows = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.Kind != "model_call" || *row.TokensIn != 1200 || *row.TokensOut != 300 || *row.CostUSDMicros != 1_800_000 ||
		*row.Model != models.LogicalJudge || *row.Stage != "S10" || *row.TicketRef != "FQA-1" || *row.PRRef != "pr-1" {
		t.Errorf("row = %+v", row)
	}
	if n := len(fb.EventsOfType(bus.TypeLedgerAppended)); n != 1 {
		t.Errorf("ledger events = %d, want 1", n)
	}
	if spent, err := ledger.RunSpend(models.WithScope(ctx, models.Scope{ProjectID: dbtest.ProjectHOS}), dbtest.ProjectHOS, "run-int-1"); err != nil || spent != 1_800_000 {
		t.Errorf("RunSpend = %d, %v", spent, err)
	}
}

func TestModels_AC3_Postgres_BudgetReadsTheRunTotalFromTheLedger(t *testing.T) {
	env := dbtest.New(t)
	ctx := models.WithScope(context.Background(), models.Scope{ProjectID: dbtest.ProjectHOS})
	ledger := models.DBLedger{DB: env.DB}
	if err := ledger.Append(ctx, common.LedgerEntry{ProjectID: dbtest.ProjectHOS, RunID: "run-int-2", Kind: models.KindModelCall, CostUsdMicros: 24_990_000}); err != nil {
		t.Fatal(err)
	}
	b := &models.Budget{Spend: ledger}
	if err := b.CheckEstimate(ctx, "run-int-2", 20_000); err == nil {
		t.Error("24.99 spent + 0.02 estimated must exceed 25")
	}
	if err := b.CheckEstimate(ctx, "run-int-2", 10_000); err != nil {
		t.Errorf("24.99 + 0.01 = 25.00 is within budget: %v", err)
	}
	if err := ledger.Append(ctx, common.LedgerEntry{RunID: "r", Kind: "model_call"}); err == nil {
		t.Error("an entry without a project must be refused")
	}
}

func TestModels_AC6_Postgres_ResolutionOrderAndUpsert(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	routes := models.DBRoutes{DB: env.DB}
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Exec(`DELETE FROM qa_model_routes WHERE project_id IS NULL AND logical = 'qa-judge'`).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Exec(`INSERT INTO qa_model_routes (id, project_id, logical, provider, model, price_in_micros_per_1k) VALUES ('mr-plat', NULL, 'qa-judge', 'mock', 'platform-model', 10)`).Error; err != nil {
			t.Fatal(err)
		}
	})
	res := models.Resolver{Store: routes, Defaults: models.Defaults{Provider: models.ProviderMock}}

	rt, err := res.Resolve(ctx, dbtest.ProjectHOS, models.LogicalJudge)
	if err != nil || rt.Source != models.SourcePlatform || rt.Model != "platform-model" || rt.PriceInMicrosPer1k != 10 {
		t.Fatalf("platform default = %+v, %v", rt, err)
	}
	temp := 0.25
	for _, model := range []string{"first", "second"} {
		if err := routes.Upsert(ctx, dbtest.ProjectHOS, []models.Route{{
			Logical: models.LogicalJudge, Provider: models.ProviderOpenAI, Model: model, MaxTokens: 900, Temperature: &temp,
			PriceInMicrosPer1k: 5, PriceOutMicrosPer1k: 7,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	rt, err = res.Resolve(ctx, dbtest.ProjectHOS, models.LogicalJudge)
	if err != nil || rt.Source != models.SourceProject || rt.Model != "second" || rt.MaxTokens != 900 ||
		rt.Temperature == nil || *rt.Temperature != 0.25 || rt.PriceOutMicrosPer1k != 7 {
		t.Fatalf("project route = %+v, %v", rt, err)
	}
	list, err := routes.List(ctx, dbtest.ProjectHOS)
	if err != nil {
		t.Fatal(err)
	}
	projectRows := 0
	for _, r := range list {
		if r.Logical == models.LogicalJudge && r.Source == models.SourceProject {
			projectRows++
		}
	}
	if projectRows != 1 {
		t.Errorf("upserting twice left %d project rows", projectRows)
	}
	if rt, _ = res.Resolve(ctx, dbtest.ProjectLoom, models.LogicalJudge); rt.Source != models.SourcePlatform {
		t.Errorf("another project sees %+v", rt)
	}
	if rt, _ = res.Resolve(ctx, dbtest.ProjectHOS, models.LogicalAuthor); rt.Source != models.SourceEnv {
		t.Errorf("env default = %+v", rt)
	}
	if rt, ok, err := routes.Find(ctx, "", models.LogicalJudge); err != nil || !ok || rt.Source != models.SourcePlatform {
		t.Errorf("platform lookup = %+v %v %v", rt, ok, err)
	}
}
