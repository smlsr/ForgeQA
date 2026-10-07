package models

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// LimitFunc returns the per-run spend limit in USD micros for the project on ctx.
type LimitFunc func(ctx context.Context) (int64, error)

// FixedLimit is a LimitFunc that always returns micros.
func FixedLimit(micros int64) LimitFunc {
	return func(context.Context) (int64, error) { return micros, nil }
}

// ConfigLimit reads budget.perRunUsd of the project on ctx through reader and
// falls back to def when the project sets none, sets zero, or cannot be read.
// A zero or negative def becomes DefaultRunBudgetMicros.
func ConfigLimit(reader ports.ConfigReader, def int64) LimitFunc {
	if def <= 0 {
		def = DefaultRunBudgetMicros
	}
	return func(ctx context.Context) (int64, error) {
		project := WorkFrom(ctx).ProjectID
		if reader == nil || project == "" {
			return def, nil
		}
		cfg, _, err := reader.Effective(ctx, project)
		if err != nil || cfg.Budget == nil || cfg.Budget.PerRunUsd <= 0 {
			return def, nil
		}
		return int64(cfg.Budget.PerRunUsd * 1_000_000), nil
	}
}

// Budget stops a run that has spent, or is about to spend, its USD budget. It
// implements ports.Budget.
type Budget struct {
	spend   SpendReader
	limit   LimitFunc
	metrics Metrics
}

var _ ports.Budget = (*Budget)(nil)

// NewBudget returns a Budget that reads spend from spend and the limit from
// limit. A nil metrics sink counts nothing.
func NewBudget(spend SpendReader, limit LimitFunc, metrics Metrics) *Budget {
	if limit == nil {
		limit = FixedLimit(DefaultRunBudgetMicros)
	}
	return &Budget{spend: spend, limit: limit, metrics: metrics}
}

// Check implements ports.Budget: it fails with ErrBudgetExceeded once the run's
// ledger total has reached the limit.
func (b *Budget) Check(ctx context.Context, runID string) error {
	return b.CheckAhead(ctx, runID, 0)
}

// CheckAhead fails with ErrBudgetExceeded when the run's ledger total plus the
// estimated cost of the next call would pass the limit. An empty runID returns
// ports.ErrInvalid. A refusal increments forgeqa_budget_stops_total.
func (b *Budget) CheckAhead(ctx context.Context, runID string, estimateMicros int64) error {
	if runID == "" {
		return fmt.Errorf("%w: budget check needs a run id", ports.ErrInvalid)
	}
	project := WorkFrom(ctx).ProjectID
	limit, err := b.limit(ctx)
	if err != nil {
		return fmt.Errorf("models: read budget limit: %w", err)
	}
	spent, err := b.spend.RunSpend(ctx, project, runID)
	if err != nil {
		return err
	}
	over := spent+estimateMicros > limit
	if estimateMicros <= 0 {
		over = spent >= limit
	}
	if !over {
		return nil
	}
	if b.metrics != nil {
		b.metrics.BudgetStop(ctx, project)
	}
	return fmt.Errorf("%w: run %s has spent %d of %d USD micros", ErrBudgetExceeded, runID, spent, limit)
}
