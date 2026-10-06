package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// LedgerSink keeps appended entries in memory.
type LedgerSink struct {
	base
	entries []common.LedgerEntry
}

var _ ports.LedgerSink = (*LedgerSink)(nil)

// NewLedgerSink returns an empty sink.
func NewLedgerSink() *LedgerSink { return &LedgerSink{} }

// Append implements ports.LedgerSink.
func (f *LedgerSink) Append(_ context.Context, e common.LedgerEntry) error {
	unlock, err := f.begin("Append", e.RunID, e.Kind)
	if err != nil {
		return err
	}
	defer unlock()
	if e.ProjectID == "" || e.Kind == "" {
		return fmt.Errorf("%w: ledger entry needs projectId and kind", ports.ErrInvalid)
	}
	f.entries = append(f.entries, e)
	return nil
}

// Entries returns every appended entry in order.
func (f *LedgerSink) Entries() []common.LedgerEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]common.LedgerEntry(nil), f.entries...)
}

// Total returns the summed cost, in USD micros, of the entries of a run.
func (f *LedgerSink) Total(runID string) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	var sum int64
	for _, e := range f.entries {
		if e.RunID == runID {
			sum += e.CostUsdMicros
		}
	}
	return sum
}
