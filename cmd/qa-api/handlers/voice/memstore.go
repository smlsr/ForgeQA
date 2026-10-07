package voice

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/q"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// MemStore is the in-memory Store of a dev run without a database and of tests.
type MemStore struct {
	mu        sync.Mutex
	scenarios map[string]Scenario
	routes    map[string]map[string]Route
	sources   map[string]map[string]Source
	sourceOrd map[string][]string
	routeOrd  map[string][]string
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{
		scenarios: map[string]Scenario{},
		routes:    map[string]map[string]Route{},
		sources:   map[string]map[string]Source{},
		sourceOrd: map[string][]string{},
		routeOrd:  map[string][]string{},
	}
}

// ListScenarios implements Store.
func (m *MemStore) ListScenarios(_ context.Context, projectID, cursor string, limit int) ([]Scenario, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []Scenario
	for _, s := range m.scenarios {
		if s.ProjectID == projectID && s.ID > cursor {
			all = append(all, cloneScenario(s))
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	page, next := q.Trim(all, limit, func(s Scenario) string { return s.ID })
	return page, next, nil
}

// GetScenario implements Store.
func (m *MemStore) GetScenario(_ context.Context, projectID, id string) (Scenario, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scenarios[id]
	if !ok || s.ProjectID != projectID {
		return Scenario{}, fmt.Errorf("%w: scenario %s", ports.ErrNotFound, id)
	}
	return cloneScenario(s), nil
}

// CreateScenario implements Store.
func (m *MemStore) CreateScenario(_ context.Context, s Scenario) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.scenarios[s.ID]; ok {
		return fmt.Errorf("%w: scenario %s", ports.ErrConflict, s.ID)
	}
	m.scenarios[s.ID] = cloneScenario(s)
	return nil
}

// UpdateScenario implements Store.
func (m *MemStore) UpdateScenario(_ context.Context, s Scenario) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.scenarios[s.ID]
	if !ok || cur.ProjectID != s.ProjectID {
		return fmt.Errorf("%w: scenario %s", ports.ErrNotFound, s.ID)
	}
	m.scenarios[s.ID] = cloneScenario(s)
	return nil
}

// DeleteScenario implements Store.
func (m *MemStore) DeleteScenario(_ context.Context, projectID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scenarios[id]
	if !ok || s.ProjectID != projectID {
		return fmt.Errorf("%w: scenario %s", ports.ErrNotFound, id)
	}
	delete(m.scenarios, id)
	return nil
}

// ListRoutes implements Store.
func (m *MemStore) ListRoutes(_ context.Context, projectID string) ([]Route, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Route, 0, len(m.routes[projectID]))
	for _, dest := range m.routeOrd[projectID] {
		out = append(out, cloneRoute(m.routes[projectID][dest]))
	}
	return out, nil
}

// GetRoute implements Store.
func (m *MemStore) GetRoute(_ context.Context, projectID, dest string) (Route, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.routes[projectID][dest]
	if !ok {
		return Route{}, fmt.Errorf("%w: route %s", ports.ErrNotFound, dest)
	}
	return cloneRoute(r), nil
}

// CreateRoute implements Store.
func (m *MemStore) CreateRoute(_ context.Context, projectID string, r Route) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.routes[projectID][r.Dest]; ok {
		return fmt.Errorf("%w: route %s", ports.ErrConflict, r.Dest)
	}
	m.putRoute(projectID, r)
	return nil
}

// UpdateRoute implements Store.
func (m *MemStore) UpdateRoute(_ context.Context, projectID string, r Route) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.routes[projectID][r.Dest]; !ok {
		return fmt.Errorf("%w: route %s", ports.ErrNotFound, r.Dest)
	}
	m.putRoute(projectID, r)
	return nil
}

func (m *MemStore) putRoute(projectID string, r Route) {
	if m.routes[projectID] == nil {
		m.routes[projectID] = map[string]Route{}
	}
	if _, ok := m.routes[projectID][r.Dest]; !ok {
		m.routeOrd[projectID] = append(m.routeOrd[projectID], r.Dest)
	}
	m.routes[projectID][r.Dest] = cloneRoute(r)
}

// ListSources implements Store.
func (m *MemStore) ListSources(_ context.Context, projectID string) ([]Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Source, 0, len(m.sources[projectID]))
	for _, name := range m.sourceOrd[projectID] {
		out = append(out, cloneSource(m.sources[projectID][name]))
	}
	return out, nil
}

// CreateSource implements Store.
func (m *MemStore) CreateSource(_ context.Context, projectID string, s Source) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sources[projectID][s.Source]; ok {
		return fmt.Errorf("%w: artifact source %s", ports.ErrConflict, s.Source)
	}
	m.putSource(projectID, s)
	return nil
}

func (m *MemStore) putSource(projectID string, s Source) {
	if m.sources[projectID] == nil {
		m.sources[projectID] = map[string]Source{}
	}
	m.sourceOrd[projectID] = append(m.sourceOrd[projectID], s.Source)
	m.sources[projectID][s.Source] = cloneSource(s)
}

// Seed implements Store.
func (m *MemStore) Seed(_ context.Context, projectID string, routes []Route, sources []Source) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.routes[projectID]) > 0 || len(m.sources[projectID]) > 0 {
		return false, nil
	}
	for _, r := range routes {
		m.putRoute(projectID, r)
	}
	for _, s := range sources {
		m.putSource(projectID, s)
	}
	return true, nil
}

func cloneScenario(s Scenario) Scenario {
	s.Timeline.Turns = slices.Clone(s.Timeline.Turns)
	s.Timeline.Expectations = slices.Clone(s.Timeline.Expectations)
	s.Timeline.AgentAssertions = slices.Clone(s.Timeline.AgentAssertions)
	s.Timeline.ACIDs = slices.Clone(s.Timeline.ACIDs)
	return s
}

func cloneRoute(r Route) Route {
	r.Features = slices.Clone(r.Features)
	r.Languages = slices.Clone(r.Languages)
	r.Vendors = slices.Clone(r.Vendors)
	r.RequiredSecrets = slices.Clone(r.RequiredSecrets)
	r.EnabledIn = slices.Clone(r.EnabledIn)
	return r
}

func cloneSource(s Source) Source {
	s.FieldMap = maps.Clone(s.FieldMap)
	s.WellKnownPaths = slices.Clone(s.WellKnownPaths)
	return s
}
