package evidence

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// MemoryIndex is an Index in memory, for dev runs without a database and for
// tests. It knows only the projects and runs it is told about.
type MemoryIndex struct {
	mu       sync.Mutex
	projects map[string]memProject
	runs     map[string]string
	arts     map[string]Artifact
	byKey    map[string]string
	refs     map[string]bool
}

type memProject struct {
	tenant  string
	ttlDays int
}

var _ Index = (*MemoryIndex)(nil)

// NewMemoryIndex returns an empty index.
func NewMemoryIndex() *MemoryIndex {
	return &MemoryIndex{
		projects: map[string]memProject{}, runs: map[string]string{},
		arts: map[string]Artifact{}, byKey: map[string]string{}, refs: map[string]bool{},
	}
}

// AddProject registers a project and its tenant. ttlDays > 0 is its
// evidence.ttlDays override.
func (m *MemoryIndex) AddProject(projectID, tenantID string, ttlDays int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects[projectID] = memProject{tenant: tenantID, ttlDays: ttlDays}
}

// AddRun registers a run of a project.
func (m *MemoryIndex) AddRun(runID, projectID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[runID] = projectID
}

// Reference marks an object key as referenced by an approved library asset or
// an accepted manual review, which the Sweeper never expires.
func (m *MemoryIndex) Reference(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refs[key] = true
}

// Len is the number of rows.
func (m *MemoryIndex) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.arts)
}

// Tenant implements Index.
func (m *MemoryIndex) Tenant(_ context.Context, projectID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.projects[projectID]
	if !ok {
		return "", fmt.Errorf("%w: project %s", ports.ErrNotFound, projectID)
	}
	return p.tenant, nil
}

// Insert implements Index.
func (m *MemoryIndex) Insert(_ context.Context, a Artifact) (Artifact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rowKey := a.RunID + "\x00" + a.Key
	if id, ok := m.byKey[rowKey]; ok {
		old := m.arts[id]
		old.Kind, old.SHA256, old.Bytes = a.Kind, a.SHA256, a.Bytes
		m.arts[id] = old
		return old, nil
	}
	m.arts[a.ID] = a
	m.byKey[rowKey] = a.ID
	m.runs[a.RunID] = a.ProjectID
	return a, nil
}

// Get implements Index.
func (m *MemoryIndex) Get(_ context.Context, id string) (Artifact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.arts[id]
	if !ok {
		return Artifact{}, fmt.Errorf("%w: artifact %s", ports.ErrNotFound, id)
	}
	return a, nil
}

// RunProject implements Index.
func (m *MemoryIndex) RunProject(_ context.Context, runID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.runs[runID]
	if !ok {
		return "", fmt.Errorf("%w: run %s", ports.ErrNotFound, runID)
	}
	return p, nil
}

func (m *MemoryIndex) sorted(keep func(Artifact) bool) []Artifact {
	var out []Artifact
	for _, a := range m.arts {
		if keep(a) {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ByRun implements Index.
func (m *MemoryIndex) ByRun(_ context.Context, runID, kind string) ([]Artifact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sorted(func(a Artifact) bool { return a.RunID == runID && (kind == "" || a.Kind == kind) }), nil
}

// Expired implements Index.
func (m *MemoryIndex) Expired(_ context.Context, projectID string, before time.Time, afterID string, limit int) ([]Artifact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.sorted(func(a Artifact) bool {
		return a.ProjectID == projectID && a.ID > afterID && a.CreatedAt.Before(before) && !m.refs[a.Key]
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ProjectTTLDays implements Index.
func (m *MemoryIndex) ProjectTTLDays(_ context.Context, projectID string) (int, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.projects[projectID]
	return p.ttlDays, p.ttlDays > 0, nil
}

// Delete implements Index.
func (m *MemoryIndex) Delete(_ context.Context, a Artifact) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if stored, ok := m.arts[a.ID]; ok {
		delete(m.byKey, stored.RunID+"\x00"+stored.Key)
		delete(m.arts, a.ID)
	}
	return nil
}
