package models_test

import (
	"context"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func spend(t *testing.T, l *models.MemoryLedger, run string, micros int64) {
	t.Helper()
	e := common.LedgerEntry{ProjectID: project, RunID: run, Kind: models.KindModelCall, CostUsdMicros: micros}
	if err := l.Append(context.Background(), e); err != nil {
		t.Fatal(err)
	}
}

func TestModels_AC3_BudgetCheckIsPerRun(t *testing.T) {
	ledger := &models.MemoryLedger{}
	counters := models.NewCounters()
	b := models.NewBudget(ledger, models.FixedLimit(1_000_000), counters)
	ctx := models.WithWork(context.Background(), models.Work{ProjectID: project})

	spend(t, ledger, "r-a", 999_999)
	spend(t, ledger, "r-b", 5_000_000)
	if err := b.Check(ctx, "r-a"); err != nil {
		t.Fatalf("under the limit: %v", err)
	}
	spend(t, ledger, "r-a", 1)
	if err := b.Check(ctx, "r-a"); !errors.Is(err, models.ErrBudgetExceeded) {
		t.Fatalf("at the limit: err = %v, want ErrBudgetExceeded", err)
	}
	if err := b.Check(ctx, "r-new"); err != nil {
		t.Fatalf("a fresh run: %v", err)
	}
	if err := b.Check(ctx, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("empty run id: err = %v, want ErrInvalid", err)
	}
	mustEqual(t, "stops counted", counters.Value(models.MetricBudgetStops, project), int64(1))
}

func TestModels_AC3_ConfigLimitUsesTheProjectBudgetThenTheDefault(t *testing.T) {
	cfgs := map[string]common.ProjectConfig{
		"p-big":   {Budget: &common.BudgetConfig{PerRunUsd: 40}},
		"p-zero":  {Budget: &common.BudgetConfig{}},
		"p-plain": {},
	}
	reader := configReader(cfgs)
	limit := models.ConfigLimit(reader, 25_000_000)
	for project, want := range map[string]int64{"p-big": 40_000_000, "p-zero": 25_000_000, "p-plain": 25_000_000, "p-unknown": 25_000_000, "": 25_000_000} {
		got, err := limit(models.WithWork(context.Background(), models.Work{ProjectID: project}))
		if err != nil {
			t.Fatal(err)
		}
		mustEqual(t, "limit of "+project, got, want)
	}
	zeroDefault, _ := models.ConfigLimit(nil, 0)(context.Background())
	mustEqual(t, "built-in default", zeroDefault, models.DefaultRunBudgetMicros)
}

type configReader map[string]common.ProjectConfig

func (c configReader) Effective(_ context.Context, project string) (common.ProjectConfig, common.ConfigSources, error) {
	cfg, ok := c[project]
	if !ok {
		return common.ProjectConfig{}, nil, ports.ErrNotFound
	}
	return cfg, nil, nil
}

func TestModels_AC3_BudgetPassesThePortConformanceSuite(t *testing.T) {
	portstest.BudgetSuite(t, func() ports.Budget {
		return models.NewBudget(&models.MemoryLedger{}, models.FixedLimit(models.DefaultRunBudgetMicros), nil)
	})
}
