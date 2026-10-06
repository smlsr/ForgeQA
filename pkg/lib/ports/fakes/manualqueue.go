package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ManualQueue accepts pass and risk verdicts and refuses every other one (Q6).
type ManualQueue struct {
	base
	items []common.Verdict
}

var _ ports.ManualQueue = (*ManualQueue)(nil)

// NewManualQueue returns an empty queue.
func NewManualQueue() *ManualQueue { return &ManualQueue{} }

// Enqueue implements ports.ManualQueue.
func (f *ManualQueue) Enqueue(_ context.Context, v common.Verdict) (string, error) {
	unlock, err := f.begin("Enqueue", v.RunID, string(v.Overall))
	if err != nil {
		return "", err
	}
	defer unlock()
	if v.Overall != common.OverallPass && v.Overall != common.OverallRisk {
		return "", fmt.Errorf("%w: verdict %q for run %s", ports.ErrNotQueueable, v.Overall, v.RunID)
	}
	f.items = append(f.items, v)
	return f.id(), nil
}

// Items returns the queued verdicts in order.
func (f *ManualQueue) Items() []common.Verdict {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]common.Verdict(nil), f.items...)
}
