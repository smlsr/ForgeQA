package pipeline

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// MemStore is an in-memory Store for tests. It records the order rows were
// first written in and the locks that were released.
type MemStore struct {
	mu       sync.Mutex
	runs     map[string]common.Run
	tickets  map[string]common.Ticket
	results  map[string][]common.StageResult
	locks    map[string]bool
	released []string
	saves    int
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{
		runs: map[string]common.Run{}, tickets: map[string]common.Ticket{},
		results: map[string][]common.StageResult{}, locks: map[string]bool{},
	}
}

// AddRun seeds a run.
func (m *MemStore) AddRun(run common.Run) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[run.ID] = run
}

// AddTicket seeds the local ticket of a ticket reference.
func (m *MemStore) AddTicket(ticketRef string, t common.Ticket) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tickets[ticketRef] = t
}

// AddResult seeds a stage row, for example from an earlier pass.
func (m *MemStore) AddResult(res common.StageResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if res.ID == "" {
		res.ID = ids.New()
	}
	m.results[res.RunID] = append(m.results[res.RunID], res)
}

// Lock seeds a held per-ticket lock.
func (m *MemStore) Lock(projectID, ticketRef string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.locks[projectID+"/"+ticketRef] = true
}

// Locked reports whether the lock is still held.
func (m *MemStore) Locked(projectID, ticketRef string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.locks[projectID+"/"+ticketRef]
}

// Run returns the stored run.
func (m *MemStore) Run(runID string) (common.Run, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[runID]
	return r, ok
}

// SetRunStatus changes a run behind the runner's back, as the API does when a
// person cancels.
func (m *MemStore) SetRunStatus(runID string, status common.RunStatus) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.runs[runID]
	r.Status = status
	m.runs[runID] = r
}

// Results returns the rows of a run in the order they were first written.
func (m *MemStore) Results(runID string) []common.StageResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]common.StageResult(nil), m.results[runID]...)
}

// Saves counts SaveStageResult calls, so a test can tell a rewrite from a skip.
func (m *MemStore) Saves() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.saves
}

// Released lists the "project/ticket" locks that were released.
func (m *MemStore) Released() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.released...)
}

// LoadRun implements Store.
func (m *MemStore) LoadRun(_ context.Context, _, runID string) (common.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[runID]
	if !ok {
		return common.Run{}, fmt.Errorf("%w: %s", ErrRunNotFound, runID)
	}
	return r, nil
}

// UpdateRun implements Store.
func (m *MemStore) UpdateRun(_ context.Context, _, runID string, u RunUpdate) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[runID]
	if !ok {
		return fmt.Errorf("%w: %s", ErrRunNotFound, runID)
	}
	if u.Status != "" {
		r.Status = u.Status
	}
	if u.CostUSDMicros != nil {
		r.CostUsdMicros = *u.CostUSDMicros
	}
	m.runs[runID] = r
	return nil
}

// LoadTicket implements Store.
func (m *MemStore) LoadTicket(_ context.Context, _, ticketRef string) (*common.Ticket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tickets[ticketRef]
	if !ok {
		return nil, nil
	}
	return &t, nil
}

// StageResults implements Store.
func (m *MemStore) StageResults(_ context.Context, _, runID string) ([]common.StageResult, error) {
	rows := m.Results(runID)
	sort.SliceStable(rows, func(i, j int) bool { return stageIndex(rows[i].Stage) < stageIndex(rows[j].Stage) })
	return rows, nil
}

// SaveStageResult implements Store.
func (m *MemStore) SaveStageResult(_ context.Context, _ string, res common.StageResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saves++
	rows := m.results[res.RunID]
	for i := range rows {
		if rows[i].Stage == res.Stage {
			res.ID = rows[i].ID
			rows[i] = res
			return nil
		}
	}
	if res.ID == "" {
		res.ID = ids.New()
	}
	m.results[res.RunID] = append(rows, res)
	return nil
}

// ReleaseLock implements Store.
func (m *MemStore) ReleaseLock(_ context.Context, projectID, ticketRef string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := projectID + "/" + ticketRef
	delete(m.locks, key)
	m.released = append(m.released, key)
	return nil
}
