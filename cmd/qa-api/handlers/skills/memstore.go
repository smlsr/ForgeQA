package skills

import (
	"context"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// MemStore is an in-memory Store. It is safe for concurrent use.
type MemStore struct {
	mu         sync.Mutex
	catalog    []CatalogEntry
	pins       map[string]map[string]Pin
	runCases   map[string]int
	testAssets map[string]int
	selftests  []SelfTest
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{pins: map[string]map[string]Pin{}, runCases: map[string]int{}, testAssets: map[string]int{}}
}

// AddRunCase records one qa_run_cases row that references key.
func (s *MemStore) AddRunCase(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runCases[key]++
}

// RemoveRunCases removes every qa_run_cases reference to key.
func (s *MemStore) RemoveRunCases(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runCases, key)
}

// AddTestAsset records one qa_test_assets row that references key.
func (s *MemStore) AddTestAsset(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.testAssets[key]++
}

// CatalogRows implements Store.
func (s *MemStore) CatalogRows(_ context.Context, projectID, key string) ([]CatalogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []CatalogEntry
	for _, e := range s.catalog {
		if (e.ProjectID == "" || e.ProjectID == projectID) && (key == "" || e.Key == key) {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return compareVersions(out[i].Version, out[j].Version) < 0
	})
	return out, nil
}

// InsertCatalog implements Store.
func (s *MemStore) InsertCatalog(_ context.Context, e CatalogEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, have := range s.catalog {
		if have.Key != e.Key {
			continue
		}
		if have.Version == e.Version || (e.SourceDigest != "" && have.SourceDigest == e.SourceDigest) {
			return ErrDuplicate
		}
	}
	s.catalog = append(s.catalog, e)
	return nil
}

// SetMaturity implements Store.
func (s *MemStore) SetMaturity(_ context.Context, key string, maturity common.Maturity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for i := range s.catalog {
		if s.catalog[i].Key == key {
			s.catalog[i].Maturity = maturity
			s.catalog[i].Manifest.Maturity = s.catalog[i].Maturity
			found = true
		}
	}
	if !found {
		return ErrNotFound
	}
	return nil
}

// DeleteImported implements Store.
func (s *MemStore) DeleteImported(_ context.Context, projectID, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.catalog[:0:0]
	found := false
	for _, e := range s.catalog {
		if e.Key == key && e.ProjectID == projectID {
			found = true
			continue
		}
		kept = append(kept, e)
	}
	if !found {
		return ErrNotFound
	}
	s.catalog = kept
	return nil
}

// Pins implements Store.
func (s *MemStore) Pins(_ context.Context, projectID string) ([]Pin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Pin, 0, len(s.pins[projectID]))
	for _, p := range s.pins[projectID] {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// SavePin implements Store.
func (s *MemStore) SavePin(_ context.Context, projectID string, p Pin) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pins[projectID] == nil {
		s.pins[projectID] = map[string]Pin{}
	}
	s.pins[projectID][p.Key] = p
	return nil
}

// References implements Store.
func (s *MemStore) References(_ context.Context, key string) (Refs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := Refs{RunCases: s.runCases[key], TestAssets: s.testAssets[key]}
	for _, pins := range s.pins {
		if _, ok := pins[key]; ok {
			r.ProjectSkills++
		}
	}
	return r, nil
}

// InsertSelfTest implements Store.
func (s *MemStore) InsertSelfTest(_ context.Context, t SelfTest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.selftests = append(s.selftests, t)
	return nil
}

// UpdateSelfTest implements Store.
func (s *MemStore) UpdateSelfTest(_ context.Context, t SelfTest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.selftests {
		if s.selftests[i].ID == t.ID {
			s.selftests[i] = t
			return nil
		}
	}
	return ErrNotFound
}

// LatestSelfTest implements Store.
func (s *MemStore) LatestSelfTest(_ context.Context, projectID, key string) (SelfTest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.selftests) - 1; i >= 0; i-- {
		if t := s.selftests[i]; t.ProjectID == projectID && t.SkillKey == key {
			return t, nil
		}
	}
	return SelfTest{}, ErrNotFound
}
