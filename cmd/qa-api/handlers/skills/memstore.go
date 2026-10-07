package skills

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// MemoryStore is an in-memory Store for tests and QA_ENV=dev. The Add* methods
// seed the tables the API only reads (run cases and test assets).
type MemoryStore struct {
	mu       sync.Mutex
	skills   map[string]CatalogEntry
	pins     map[string]Pin
	selftest []Selftest
	runCases map[string]int
	assets   map[string]int
	now      func() time.Time
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		skills: map[string]CatalogEntry{}, pins: map[string]Pin{},
		runCases: map[string]int{}, assets: map[string]int{}, now: time.Now,
	}
}

// AddRunCaseRef records n run cases that use key.
func (m *MemoryStore) AddRunCaseRef(key string, n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runCases[key] += n
}

// AddTestAssetRef records n test assets that use key.
func (m *MemoryStore) AddTestAssetRef(key string, n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.assets[key] += n
}

func pinKey(projectID, key string) string { return projectID + "\x00" + key }

// Catalog implements Store.
func (m *MemoryStore) Catalog(context.Context) ([]CatalogEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]CatalogEntry, 0, len(m.skills))
	for _, e := range m.skills {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// Skill implements Store.
func (m *MemoryStore) Skill(_ context.Context, key string) (CatalogEntry, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.skills[key]
	return e, ok, nil
}

// InsertSkill implements Store.
func (m *MemoryStore) InsertSkill(_ context.Context, e CatalogEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.skills[e.Key]; ok {
		return ErrDuplicate
	}
	m.skills[e.Key] = e
	return nil
}

// SetMaturity implements Store.
func (m *MemoryStore) SetMaturity(_ context.Context, key, maturity string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.skills[key]
	if !ok {
		return ErrNotFound
	}
	e.Maturity = maturity
	e.Manifest.Maturity = common.Maturity(maturity)
	m.skills[key] = e
	return nil
}

// DeleteSkill implements Store.
func (m *MemoryStore) DeleteSkill(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.skills, key)
	for k, p := range m.pins {
		if p.Key == key && !p.Enabled {
			delete(m.pins, k)
		}
	}
	m.selftest = slices.DeleteFunc(m.selftest, func(s Selftest) bool { return s.SkillKey == key })
	return nil
}

// Pins implements Store.
func (m *MemoryStore) Pins(_ context.Context, projectID string) ([]Pin, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Pin
	for _, p := range m.pins {
		if p.ProjectID == projectID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// Pin implements Store.
func (m *MemoryStore) Pin(_ context.Context, projectID, key string) (Pin, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pins[pinKey(projectID, key)]
	return p, ok, nil
}

// SavePin implements Store.
func (m *MemoryStore) SavePin(_ context.Context, p Pin) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pins[pinKey(p.ProjectID, p.Key)] = p
	return nil
}

// References implements Store.
func (m *MemoryStore) References(_ context.Context, key string) (Refs, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := Refs{RunCases: m.runCases[key], TestAssets: m.assets[key]}
	for _, p := range m.pins {
		if p.Key == key && p.Enabled {
			r.ProjectSkills++
		}
	}
	return r, nil
}

// InsertSelftest implements Store.
func (m *MemoryStore) InsertSelftest(_ context.Context, s Selftest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.CreatedAt.IsZero() {
		s.CreatedAt = m.now()
	}
	m.selftest = append(m.selftest, s)
	return nil
}

// UpdateSelftest implements Store.
func (m *MemoryStore) UpdateSelftest(_ context.Context, id, status string, output []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.selftest {
		if m.selftest[i].ID == id {
			m.selftest[i].Status = status
			m.selftest[i].Output = slices.Clone(output)
			return nil
		}
	}
	return ErrNotFound
}

// LatestSelftest implements Store.
func (m *MemoryStore) LatestSelftest(_ context.Context, projectID, key string) (Selftest, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.selftest) - 1; i >= 0; i-- {
		if s := m.selftest[i]; s.ProjectID == projectID && s.SkillKey == key {
			return s, true, nil
		}
	}
	return Selftest{}, false, nil
}
