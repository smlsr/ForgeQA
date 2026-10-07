package s10analyze

import (
	"context"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Store persists the verdict of a run. Both calls are idempotent: a second run
// of S10 for the same run replaces the first result.
type Store interface {
	// SaveVerdict upserts the qa_verdicts row of the run: overall plus the
	// verdict as payload.
	SaveVerdict(ctx context.Context, projectID string, v common.Verdict) error
	// SetCaseStatuses writes qa_run_cases.status for every criterion of the
	// run that has a row, from perAc.
	SetCaseStatuses(ctx context.Context, projectID, runID string, perAC []common.AcResult) error
}

// MemStore is an in-memory Store for tests and the in-process harness.
type MemStore struct {
	mu       sync.Mutex
	verdicts map[string]common.Verdict
	statuses map[string]map[string]common.AcStatus
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore {
	return &MemStore{verdicts: map[string]common.Verdict{}, statuses: map[string]map[string]common.AcStatus{}}
}

// SaveVerdict implements Store.
func (m *MemStore) SaveVerdict(_ context.Context, _ string, v common.Verdict) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.verdicts[v.RunID] = v
	return nil
}

// SetCaseStatuses implements Store.
func (m *MemStore) SetCaseStatuses(_ context.Context, _, runID string, perAC []common.AcResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.statuses[runID] = map[string]common.AcStatus{}
	for _, ac := range perAC {
		m.statuses[runID][ac.ACID] = ac.Status
	}
	return nil
}

// Verdict returns the stored verdict of a run.
func (m *MemStore) Verdict(runID string) (common.Verdict, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.verdicts[runID]
	return v, ok
}

// CaseStatuses returns the stored per-criterion statuses of a run.
func (m *MemStore) CaseStatuses(runID string) map[string]common.AcStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]common.AcStatus{}
	for k, v := range m.statuses[runID] {
		out[k] = v
	}
	return out
}
