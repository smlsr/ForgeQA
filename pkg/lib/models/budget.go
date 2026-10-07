package models

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

// DefaultRunBudgetMicros is $25, the QA_RUN_BUDGET_USD_MICROS_DEFAULT default.
const DefaultRunBudgetMicros int64 = 25_000_000

// Budget stops a run that has spent, or is about to spend, its per-run budget.
type Budget struct {
	// Spend totals the run's ledger.
	Spend SpendReader
	// DefaultMicros is QA_RUN_BUDGET_USD_MICROS_DEFAULT. Zero means DefaultRunBudgetMicros.
	DefaultMicros int64
	// Limit returns the project's budget.perRunUsd in micros. ok false means
	// the project sets none. Nil means no project override.
	Limit func(ctx context.Context, projectID string) (micros int64, ok bool, err error)
}

var _ ports.Budget = (*Budget)(nil)

// Check implements ports.Budget: it fails once the run has spent its budget.
func (b *Budget) Check(ctx context.Context, runID string) error {
	return b.CheckEstimate(ctx, runID, 0)
}

// CheckEstimate fails with ErrBudgetExceeded when the run's spend plus the
// priced estimate of the next call would pass the per-run budget. The project
// comes from the Scope on ctx. A stop increments forgeqa_budget_stops_total.
func (b *Budget) CheckEstimate(ctx context.Context, runID string, estimateMicros int64) error {
	if runID == "" {
		return fmt.Errorf("%w: run id is empty", ErrInvalid)
	}
	projectID := ScopeFrom(ctx).ProjectID
	if projectID == "" {
		return fmt.Errorf("%w: no project in context", ErrInvalid)
	}
	limit, err := b.limit(ctx, projectID)
	if err != nil {
		return fmt.Errorf("models: read budget: %w", err)
	}
	spent, err := b.Spend.RunSpend(ctx, projectID, runID)
	if err != nil {
		return fmt.Errorf("models: read run spend: %w", err)
	}
	if spent+estimateMicros > limit || (estimateMicros == 0 && spent >= limit) {
		otel.Counter("forgeqa_budget_stops_total").Add(ctx, 1, otel.Labels{"project_id": projectID})
		return fmt.Errorf("%w: run %s spent %d of %d micros", ErrBudgetExceeded, runID, spent, limit)
	}
	return nil
}

func (b *Budget) limit(ctx context.Context, projectID string) (int64, error) {
	if b.Limit != nil {
		micros, ok, err := b.Limit(ctx, projectID)
		if err != nil {
			return 0, err
		}
		if ok {
			return micros, nil
		}
	}
	if b.DefaultMicros > 0 {
		return b.DefaultMicros, nil
	}
	return DefaultRunBudgetMicros, nil
}
