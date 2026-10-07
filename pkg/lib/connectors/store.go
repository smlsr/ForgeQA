package connectors

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Row is one qa_connectors row as the registry reads it.
type Row struct {
	ID          string
	ProjectID   string
	Kind        string
	Name        string
	SecretRef   string
	Config      json.RawMessage
	Enabled     bool
	LastProbeOK *bool
	LastProbeAt *time.Time
}

// Store is the registry's view of qa_connectors. GormStore is the production
// implementation and MemoryStore the test double.
type Store interface {
	// Connectors returns every row of the project, enabled or not, ordered by id.
	Connectors(ctx context.Context, projectID string) ([]Row, error)
	// Connector returns one row of the project. An unknown id returns ports.ErrNotFound.
	Connector(ctx context.Context, projectID, id string) (Row, error)
	// SaveProbe stores the outcome of a probe on the row.
	SaveProbe(ctx context.Context, projectID, id string, ok bool, at time.Time) error
}

// MemoryStore is an in-memory Store.
type MemoryStore struct {
	mu   sync.Mutex
	rows map[string]Row
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns a store holding rows.
func NewMemoryStore(rows ...Row) *MemoryStore {
	s := &MemoryStore{rows: map[string]Row{}}
	for _, r := range rows {
		s.rows[r.ID] = r
	}
	return s
}

// Put adds or replaces a row.
func (s *MemoryStore) Put(r Row) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[r.ID] = r
}

// Connectors implements Store.
func (s *MemoryStore) Connectors(_ context.Context, projectID string) ([]Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Row
	for _, r := range s.rows {
		if r.ProjectID == projectID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Connector implements Store.
func (s *MemoryStore) Connector(_ context.Context, projectID, id string) (Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[id]
	if !ok || r.ProjectID != projectID {
		return Row{}, fmt.Errorf("%w: connector %s", ports.ErrNotFound, id)
	}
	return r, nil
}

// SaveProbe implements Store.
func (s *MemoryStore) SaveProbe(_ context.Context, projectID, id string, ok bool, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, found := s.rows[id]
	if !found || r.ProjectID != projectID {
		return fmt.Errorf("%w: connector %s", ports.ErrNotFound, id)
	}
	r.LastProbeOK, r.LastProbeAt = &ok, &at
	s.rows[id] = r
	return nil
}
