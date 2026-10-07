package voice

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Scenario statuses stored in qa_voice_scenarios.status.
const (
	StatusDraft    = "draft"
	StatusCompiled = "compiled"
	StatusRun      = "run"
	StatusPromoted = "promoted"
)

// Scenario is one qa_voice_scenarios row as the API shows it.
type Scenario struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Route       string               `json:"route"`
	Status      string               `json:"status"`
	WavKey      string               `json:"wavKey,omitempty"`
	TemplateKey string               `json:"templateKey,omitempty"`
	LastRunID   string               `json:"lastRunId,omitempty"`
	Timeline    common.VoiceScenario `json:"timeline"`
}

// Route is one row of the route catalog (qa_voice_routes).
type Route struct {
	Dest             string   `json:"dest"`
	Features         []string `json:"features"`
	Languages        []string `json:"languages"`
	Vendors          []string `json:"vendors"`
	RequiredSecrets  []string `json:"requiredSecrets"`
	EnabledIn        []string `json:"enabledIn"`
	CostClass        string   `json:"costClass"`
	GreetingLeadInMs *int     `json:"greetingLeadInMs,omitempty"`
	Notes            string   `json:"notes,omitempty"`
}

// WellKnownPath is a path an expectation may address in an artifact. It reads
// from a bare string or from {"path","valueType"}.
type WellKnownPath struct {
	Path      string `json:"path"`
	ValueType string `json:"valueType,omitempty"`
}

// UnmarshalJSON accepts "a.b" and {"path":"a.b","valueType":"int"}.
func (p *WellKnownPath) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) == nil {
		*p = WellKnownPath{Path: s}
		return nil
	}
	type plain WellKnownPath
	var v plain
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("a well-known path is a string or {path, valueType}: %w", err)
	}
	*p = WellKnownPath(v)
	return nil
}

// ArtifactSource is one row of the artifact registry (qa_voice_artifact_sources).
type ArtifactSource struct {
	Source         string            `json:"source"`
	ObjectSuffix   string            `json:"objectSuffix"`
	Required       bool              `json:"required"`
	FieldMap       map[string]string `json:"fieldMap"`
	WellKnownPaths []WellKnownPath   `json:"wellKnownPaths"`
	SampleKey      string            `json:"sampleKey,omitempty"`
}

// Store is the persistence of the voice API. Every method acts inside one
// project and one tenant; the SQL implementation gets the tenant from the
// caller's claims on ctx, so row level security applies.
type Store interface {
	// ListScenarios returns one page after cursor and the next cursor ("" on the last page).
	ListScenarios(ctx context.Context, projectID, cursor string, limit int) ([]Scenario, string, error)
	// GetScenario returns the scenario or ports.ErrNotFound.
	GetScenario(ctx context.Context, projectID, id string) (Scenario, error)
	// CreateScenario inserts s or returns ports.ErrConflict when the id exists.
	CreateScenario(ctx context.Context, projectID string, s Scenario) error
	// UpdateScenario replaces the row of s.ID or returns ports.ErrNotFound.
	UpdateScenario(ctx context.Context, projectID string, s Scenario) error
	// DeleteScenario removes the row or returns ports.ErrNotFound.
	DeleteScenario(ctx context.Context, projectID, id string) error

	// ListRoutes returns the catalog ordered by dest.
	ListRoutes(ctx context.Context, projectID string) ([]Route, error)
	// CreateRoute inserts r or returns ports.ErrConflict when dest exists.
	CreateRoute(ctx context.Context, projectID string, r Route) error
	// UpdateRoute replaces the row of r.Dest or returns ports.ErrNotFound.
	UpdateRoute(ctx context.Context, projectID string, r Route) error

	// ListArtifactSources returns the registry ordered by source.
	ListArtifactSources(ctx context.Context, projectID string) ([]ArtifactSource, error)
	// CreateArtifactSource inserts a or returns ports.ErrConflict when the source exists.
	CreateArtifactSource(ctx context.Context, projectID string, a ArtifactSource) error

	// SeedCatalog inserts the routes and sources only when the project has
	// neither, and reports whether it did.
	SeedCatalog(ctx context.Context, projectID string, routes []Route, sources []ArtifactSource) (bool, error)
}

// MemStore is an in-memory Store for tests and for a dev run without a database.
type MemStore struct {
	mu        sync.Mutex
	scenarios map[string][]Scenario
	routes    map[string]map[string]Route
	sources   map[string]map[string]ArtifactSource
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore {
	return &MemStore{
		scenarios: map[string][]Scenario{},
		routes:    map[string]map[string]Route{},
		sources:   map[string]map[string]ArtifactSource{},
	}
}

func (m *MemStore) index(projectID, id string) int {
	for i, s := range m.scenarios[projectID] {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// ListScenarios implements Store. Ids are ULIDs, so id order is creation order.
func (m *MemStore) ListScenarios(_ context.Context, projectID, cursor string, limit int) ([]Scenario, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := append([]Scenario(nil), m.scenarios[projectID]...)
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	var page []Scenario
	for _, s := range all {
		if cursor == "" || s.ID > cursor {
			page = append(page, s)
		}
	}
	if len(page) <= limit {
		return page, "", nil
	}
	return page[:limit], page[limit-1].ID, nil
}

// GetScenario implements Store.
func (m *MemStore) GetScenario(_ context.Context, projectID, id string) (Scenario, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.index(projectID, id); i >= 0 {
		return m.scenarios[projectID][i], nil
	}
	return Scenario{}, ports.ErrNotFound
}

// CreateScenario implements Store.
func (m *MemStore) CreateScenario(_ context.Context, projectID string, s Scenario) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.index(projectID, s.ID) >= 0 {
		return ports.ErrConflict
	}
	m.scenarios[projectID] = append(m.scenarios[projectID], s)
	return nil
}

// UpdateScenario implements Store.
func (m *MemStore) UpdateScenario(_ context.Context, projectID string, s Scenario) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.index(projectID, s.ID)
	if i < 0 {
		return ports.ErrNotFound
	}
	m.scenarios[projectID][i] = s
	return nil
}

// DeleteScenario implements Store.
func (m *MemStore) DeleteScenario(_ context.Context, projectID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.index(projectID, id)
	if i < 0 {
		return ports.ErrNotFound
	}
	list := m.scenarios[projectID]
	m.scenarios[projectID] = append(list[:i:i], list[i+1:]...)
	return nil
}

// ListRoutes implements Store.
func (m *MemStore) ListRoutes(_ context.Context, projectID string) ([]Route, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Route, 0, len(m.routes[projectID]))
	for _, r := range m.routes[projectID] {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dest < out[j].Dest })
	return out, nil
}

// CreateRoute implements Store.
func (m *MemStore) CreateRoute(_ context.Context, projectID string, r Route) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.routes[projectID][r.Dest]; ok {
		return ports.ErrConflict
	}
	if m.routes[projectID] == nil {
		m.routes[projectID] = map[string]Route{}
	}
	m.routes[projectID][r.Dest] = r
	return nil
}

// UpdateRoute implements Store.
func (m *MemStore) UpdateRoute(_ context.Context, projectID string, r Route) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.routes[projectID][r.Dest]; !ok {
		return ports.ErrNotFound
	}
	m.routes[projectID][r.Dest] = r
	return nil
}

// ListArtifactSources implements Store.
func (m *MemStore) ListArtifactSources(_ context.Context, projectID string) ([]ArtifactSource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ArtifactSource, 0, len(m.sources[projectID]))
	for _, a := range m.sources[projectID] {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Source < out[j].Source })
	return out, nil
}

// CreateArtifactSource implements Store.
func (m *MemStore) CreateArtifactSource(_ context.Context, projectID string, a ArtifactSource) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sources[projectID][a.Source]; ok {
		return ports.ErrConflict
	}
	if m.sources[projectID] == nil {
		m.sources[projectID] = map[string]ArtifactSource{}
	}
	m.sources[projectID][a.Source] = a
	return nil
}

// SeedCatalog implements Store.
func (m *MemStore) SeedCatalog(_ context.Context, projectID string, routes []Route, sources []ArtifactSource) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.routes[projectID]) > 0 || len(m.sources[projectID]) > 0 {
		return false, nil
	}
	m.routes[projectID] = map[string]Route{}
	for _, r := range routes {
		m.routes[projectID][r.Dest] = r
	}
	m.sources[projectID] = map[string]ArtifactSource{}
	for _, a := range sources {
		m.sources[projectID][a.Source] = a
	}
	return true, nil
}
