package library

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// MemStore is a Store in memory, for tests and for processes with no database.
type MemStore struct {
	mu       sync.Mutex
	records  map[string]Record
	order    []string
	versions map[string][]Version
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{records: map[string]Record{}, versions: map[string][]Version{}}
}

// Find implements Store.
func (s *MemStore) Find(_ context.Context, projectID, path, name string) (Record, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.order {
		a := s.records[id].Asset
		if a.ProjectID == projectID && a.Path == path && a.Name == name {
			return clone(s.records[id]), true, nil
		}
	}
	return Record{}, false, nil
}

// Get implements Store.
func (s *MemStore) Get(_ context.Context, assetID string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[assetID]
	if !ok {
		return Record{}, fmt.Errorf("%w: asset %s", ports.ErrNotFound, assetID)
	}
	return clone(rec), nil
}

// List implements Store.
func (s *MemStore) List(_ context.Context, projectID string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, id := range s.order {
		if rec := s.records[id]; rec.Asset.ProjectID == projectID {
			out = append(out, clone(rec))
		}
	}
	return out, nil
}

// Save implements Store.
func (s *MemStore) Save(_ context.Context, rec Record, v *Version) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.records[rec.Asset.ID]; !ok {
		s.order = append(s.order, rec.Asset.ID)
	}
	s.records[rec.Asset.ID] = clone(rec)
	if v != nil {
		s.versions[rec.Asset.ID] = append(s.versions[rec.Asset.ID], *v)
	}
	return nil
}

// Versions implements Store.
func (s *MemStore) Versions(_ context.Context, assetID string) ([]Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.versions[assetID]), nil
}

// clone copies the pointers and slices a Record holds so a caller cannot
// change what the store keeps.
func clone(r Record) Record {
	if p := r.Asset.Provenance; p != nil {
		cp := *p
		cp.ACIDs = slices.Clone(p.ACIDs)
		r.Asset.Provenance = &cp
	}
	if st := r.Asset.Stats; st != nil {
		cp := *st
		if st.LastUsedAt != nil {
			ts := *st.LastUsedAt
			cp.LastUsedAt = &ts
		}
		r.Asset.Stats = &cp
	}
	r.ACTexts = slices.Clone(r.ACTexts)
	return r
}
