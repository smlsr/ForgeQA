package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Store persists qa_memory_entries. The engine reads and writes entries only
// through it; the GORM implementation lives with the database layer.
type Store interface {
	// List returns every entry of a project in any status, oldest id first.
	List(ctx context.Context, projectID string) ([]common.MemoryEntry, error)
	// Get returns one entry. An unknown id returns ports.ErrNotFound.
	Get(ctx context.Context, id string) (common.MemoryEntry, error)
	// Save inserts the entry, or replaces the one with the same id.
	Save(ctx context.Context, e common.MemoryEntry) error
}

// MemStore is an in-memory Store for tests and local runs.
type MemStore struct {
	mu      sync.Mutex
	entries map[string]common.MemoryEntry
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{entries: map[string]common.MemoryEntry{}} }

// List implements Store.
func (s *MemStore) List(_ context.Context, projectID string) ([]common.MemoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []common.MemoryEntry
	for _, e := range s.entries {
		if e.ProjectID == projectID {
			out = append(out, clone(e))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Get implements Store.
func (s *MemStore) Get(_ context.Context, id string) (common.MemoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[id]
	if !ok {
		return common.MemoryEntry{}, fmt.Errorf("%w: memory entry %s", ports.ErrNotFound, id)
	}
	return clone(e), nil
}

// Save implements Store.
func (s *MemStore) Save(_ context.Context, e common.MemoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[e.ID] = clone(e)
	return nil
}

func clone(e common.MemoryEntry) common.MemoryEntry {
	if e.Source != nil {
		src := *e.Source
		e.Source = &src
	}
	if e.UpdatedAt != nil {
		ts := *e.UpdatedAt
		e.UpdatedAt = &ts
	}
	return e
}
