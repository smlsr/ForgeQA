package clarify

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// MemStore is a Store in memory, for tests and for processes with no database.
type MemStore struct {
	mu    sync.Mutex
	rows  map[string]Record
	order []string
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{rows: map[string]Record{}} }

func cloneRecord(r Record) Record {
	r.Questions = slices.Clone(r.Questions)
	r.Answers = slices.Clone(r.Answers)
	r.Channels = slices.Clone(r.Channels)
	r.Assumptions = slices.Clone(r.Assumptions)
	if r.ExpiresAt != nil {
		t := *r.ExpiresAt
		r.ExpiresAt = &t
	}
	return r
}

// Get implements Store.
func (s *MemStore) Get(_ context.Context, id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[id]
	if !ok {
		return Record{}, fmt.Errorf("%w: clarification %s", ports.ErrNotFound, id)
	}
	return cloneRecord(r), nil
}

// Save implements Store.
func (s *MemStore) Save(_ context.Context, rec Record) error {
	if rec.ID == "" {
		return fmt.Errorf("%w: clarification needs an id", ports.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rows[rec.ID]; !ok {
		s.order = append(s.order, rec.ID)
	}
	s.rows[rec.ID] = cloneRecord(rec)
	return nil
}

// FindOpen implements Store.
func (s *MemStore) FindOpen(_ context.Context, runID string, stage common.StageID) (Record, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.order {
		r := s.rows[id]
		if r.RunID == runID && r.Stage == stage && r.Status == common.ClarificationStatusOpen {
			return cloneRecord(r), true, nil
		}
	}
	return Record{}, false, nil
}

// ListExpired implements Store.
func (s *MemStore) ListExpired(_ context.Context, now time.Time) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, id := range s.order {
		r := s.rows[id]
		if r.Status == common.ClarificationStatusOpen && r.ExpiresAt != nil && !r.ExpiresAt.After(now) {
			out = append(out, cloneRecord(r))
		}
	}
	return out, nil
}

// ListByRun implements Store.
func (s *MemStore) ListByRun(_ context.Context, runID string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, id := range s.order {
		if r := s.rows[id]; r.RunID == runID {
			out = append(out, cloneRecord(r))
		}
	}
	return out, nil
}
