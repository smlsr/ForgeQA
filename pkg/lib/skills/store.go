package skills

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// CatalogRecord is one qa_skills row.
type CatalogRecord struct {
	Key      string
	Version  string
	Maturity string
	// Manifest is the skill.yaml document as JSON, with Maturity applied.
	Manifest []byte
	Digest   string
	Origin   string
	// ProjectID is empty for the platform catalog.
	ProjectID string
}

// Pin is one qa_project_skills row: a skill enabled or disabled for a project at a version.
type Pin struct {
	ProjectID string
	Key       string
	Version   string
	Enabled   bool
	Origin    string
	Digest    string
}

// Store is persistence for the catalog and the project pins. Row level
// security is the store's concern: DBStore writes platform rows as the table
// owner and project rows inside the project's tenant.
type Store interface {
	// SyncCatalog upserts platform rows by key.
	SyncCatalog(ctx context.Context, recs []CatalogRecord) error
	// PutProjectSkill upserts a project-scoped row by key.
	PutProjectSkill(ctx context.Context, rec CatalogRecord) error
	// Row returns the catalog row for key, or ports.ErrNotFound.
	Row(ctx context.Context, key string) (CatalogRecord, error)
	// ProjectCatalog returns the project-scoped rows of projectID.
	ProjectCatalog(ctx context.Context, projectID string) ([]CatalogRecord, error)
	// Pins returns every pin of the project.
	Pins(ctx context.Context, projectID string) ([]Pin, error)
	// SetPin upserts the pin by (project, key).
	SetPin(ctx context.Context, p Pin) error
	// SetMaturity changes the maturity of the catalog row (and its manifest) for key.
	SetMaturity(ctx context.Context, key, maturity string, manifest []byte) error
}

// MemStore is an in-memory Store.
type MemStore struct {
	mu      sync.Mutex
	rows    map[string]CatalogRecord
	pins    map[string]Pin
	syncs   int
	pinSets int
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{rows: map[string]CatalogRecord{}, pins: map[string]Pin{}}
}

func pinKey(project, key string) string { return project + "\x00" + key }

func clone(r CatalogRecord) CatalogRecord {
	r.Manifest = append([]byte(nil), r.Manifest...)
	return r
}

// SyncCatalog implements Store.
func (m *MemStore) SyncCatalog(_ context.Context, recs []CatalogRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.syncs++
	for _, r := range recs {
		if old, ok := m.rows[r.Key]; ok && old.ProjectID != "" {
			return fmt.Errorf("%w: skill %s is already a project skill of %s", ports.ErrConflict, r.Key, old.ProjectID)
		}
		r.ProjectID = ""
		m.rows[r.Key] = clone(r)
	}
	return nil
}

// PutProjectSkill implements Store.
func (m *MemStore) PutProjectSkill(_ context.Context, rec CatalogRecord) error {
	if rec.ProjectID == "" {
		return fmt.Errorf("%w: a project skill needs a project", ports.ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.rows[rec.Key]; ok && old.ProjectID != rec.ProjectID {
		return fmt.Errorf("%w: skill key %s is taken", ports.ErrConflict, rec.Key)
	}
	m.rows[rec.Key] = clone(rec)
	return nil
}

// Row implements Store.
func (m *MemStore) Row(_ context.Context, key string) (CatalogRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[key]
	if !ok {
		return CatalogRecord{}, fmt.Errorf("%w: skill %s", ports.ErrNotFound, key)
	}
	return clone(r), nil
}

// ProjectCatalog implements Store.
func (m *MemStore) ProjectCatalog(_ context.Context, projectID string) ([]CatalogRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []CatalogRecord
	for _, r := range m.rows {
		if r.ProjectID == projectID && projectID != "" {
			out = append(out, clone(r))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// Pins implements Store.
func (m *MemStore) Pins(_ context.Context, projectID string) ([]Pin, error) {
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

// SetPin implements Store.
func (m *MemStore) SetPin(_ context.Context, p Pin) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pinSets++
	m.pins[pinKey(p.ProjectID, p.Key)] = p
	return nil
}

// SetMaturity implements Store.
func (m *MemStore) SetMaturity(_ context.Context, key, maturity string, manifest []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[key]
	if !ok {
		return fmt.Errorf("%w: skill %s", ports.ErrNotFound, key)
	}
	r.Maturity = maturity
	if manifest != nil {
		r.Manifest = append([]byte(nil), manifest...)
	}
	m.rows[key] = r
	return nil
}

// Rows returns a copy of every row, for tests.
func (m *MemStore) Rows() []CatalogRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]CatalogRecord, 0, len(m.rows))
	for _, r := range m.rows {
		out = append(out, clone(r))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// Syncs returns how many times SyncCatalog ran, for tests.
func (m *MemStore) Syncs() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.syncs
}

// Tamper replaces the stored digest of key, for tests of the tamper check.
func (m *MemStore) Tamper(key, digest string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[key]
	r.Digest = digest
	m.rows[key] = r
}
