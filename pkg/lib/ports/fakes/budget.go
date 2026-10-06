package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Budget compares a run's spend, from Spend calls and an optional ledger, with its limit.
type Budget struct {
	base
	limits map[string]int64
	spent  map[string]int64
	ledger *LedgerSink
}

var _ ports.Budget = (*Budget)(nil)

// NewBudget returns a budget with no limits: every run passes Check.
func NewBudget() *Budget { return &Budget{limits: map[string]int64{}, spent: map[string]int64{}} }

// WithLedger counts the spend recorded in l as well.
func (f *Budget) WithLedger(l *LedgerSink) *Budget {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ledger = l
	return f
}

// SetLimit sets the USD-micro budget of a run.
func (f *Budget) SetLimit(runID string, usdMicros int64) *Budget {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.limits[runID] = usdMicros
	return f
}

// Spend adds USD micros to a run's total.
func (f *Budget) Spend(runID string, usdMicros int64) *Budget {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.spent[runID] += usdMicros
	return f
}

// Check implements ports.Budget: a run whose spend has reached its limit is over budget.
func (f *Budget) Check(_ context.Context, runID string) error {
	unlock, err := f.begin("Check", runID)
	if err != nil {
		return err
	}
	ledger := f.ledger
	spent, limit := f.spent[runID], f.limits[runID]
	unlock()
	if runID == "" {
		return fmt.Errorf("%w: run id is required", ports.ErrInvalid)
	}
	if ledger != nil {
		spent += ledger.Total(runID)
	}
	if limit > 0 && spent >= limit {
		return fmt.Errorf("%w: run %s spent %d of %d USD micros", ports.ErrBudgetExceeded, runID, spent, limit)
	}
	return nil
}
