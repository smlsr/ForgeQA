package brief

import (
	"context"
	"errors"
	"sync"
)

// ErrRunNotFound is returned by a Store for a run the project does not hold.
var ErrRunNotFound = errors.New("brief: run not found")

// Store persists qa_code_briefs.
type Store interface {
	// Save writes the brief of a run, replacing an earlier one: a run has one
	// brief. The payload is validated against schemas/code-brief.json. A run of
	// another project returns ErrRunNotFound.
	Save(ctx context.Context, projectID, runID string, b Brief, u Usage) error
	// ByRun returns the brief of a run, or nil when it has none.
	ByRun(ctx context.Context, projectID, runID string) (*Brief, error)
}

// MemStore is an in-memory Store for tests.
type MemStore struct {
	mu     sync.Mutex
	briefs map[string]Brief
	usage  map[string]Usage
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store that holds every run of every project.
func NewMemStore() *MemStore {
	return &MemStore{briefs: map[string]Brief{}, usage: map[string]Usage{}}
}

// Save implements Store.
func (m *MemStore) Save(_ context.Context, projectID, runID string, b Brief, u Usage) error {
	if err := b.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.briefs[projectID+"/"+runID], m.usage[projectID+"/"+runID] = b, u
	return nil
}

// ByRun implements Store.
func (m *MemStore) ByRun(_ context.Context, projectID, runID string) (*Brief, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.briefs[projectID+"/"+runID]
	if !ok {
		return nil, nil
	}
	return &b, nil
}

// Rows returns how many briefs the store holds.
func (m *MemStore) Rows() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.briefs)
}

// UsageOf returns the usage saved with the brief of a run.
func (m *MemStore) UsageOf(projectID, runID string) Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.usage[projectID+"/"+runID]
}
