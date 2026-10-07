package workqueue

import (
	"context"
	"fmt"
	"sync"
)

type key struct{ project, run string }

// MemStore is an in-memory Store for tests and the FakeBus harness.
type MemStore struct {
	mu    sync.Mutex
	items map[key]Item
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{items: map[key]Item{}} }

// Get implements Store.
func (m *MemStore) Get(_ context.Context, projectID, runID string) (Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.items[key{projectID, runID}]
	if !ok {
		return Item{}, fmt.Errorf("%w: run %s", ErrNotFound, runID)
	}
	return it, nil
}

// Insert implements Store.
func (m *MemStore) Insert(_ context.Context, item Item) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key{item.ProjectID, item.RunID}
	if _, dup := m.items[k]; dup {
		return fmt.Errorf("workqueue: run %s already has an item", item.RunID)
	}
	m.items[k] = item
	return nil
}

// Update implements Store.
func (m *MemStore) Update(_ context.Context, from State, next Item) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key{next.ProjectID, next.RunID}
	cur, ok := m.items[k]
	if !ok {
		return false, fmt.Errorf("%w: run %s", ErrNotFound, next.RunID)
	}
	if cur.State != from {
		return false, nil
	}
	m.items[k] = next
	return true, nil
}
