package datasets

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	libds "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Catalog is the dataset engine's catalog plus the project-wide listing of
// GET /v1/datasets.
type Catalog interface {
	libds.Catalog
	// ListAll returns every stored version of the project's datasets. The
	// records need no Schema.
	ListAll(ctx context.Context, projectID string) ([]libds.Record, error)
}

// MemCatalog is a Catalog in memory, for tests and dev runs.
type MemCatalog struct {
	*libds.MemoryCatalog

	mu    sync.Mutex
	names map[string]map[string]bool
}

var _ Catalog = (*MemCatalog)(nil)

// NewMemCatalog returns an empty catalog.
func NewMemCatalog() *MemCatalog {
	return &MemCatalog{MemoryCatalog: libds.NewMemoryCatalog(), names: map[string]map[string]bool{}}
}

// Create implements libds.Catalog and remembers the name for ListAll.
func (c *MemCatalog) Create(ctx context.Context, r libds.Record) (libds.Record, error) {
	out, err := c.MemoryCatalog.Create(ctx, r)
	if err != nil {
		return out, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.names[r.ProjectID] == nil {
		c.names[r.ProjectID] = map[string]bool{}
	}
	c.names[r.ProjectID][r.Name] = true
	return out, nil
}

// ListAll implements Catalog.
func (c *MemCatalog) ListAll(ctx context.Context, projectID string) ([]libds.Record, error) {
	c.mu.Lock()
	names := make([]string, 0, len(c.names[projectID]))
	for n := range c.names[projectID] {
		names = append(names, n)
	}
	c.mu.Unlock()
	sort.Strings(names)
	var out []libds.Record
	for _, n := range names {
		rows, err := c.MemoryCatalog.List(ctx, projectID, n)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

// Verifier is one qa_custom_verifiers row.
type Verifier struct {
	ID          string
	ProjectID   string
	Name        string
	Path        string
	Manifest    common.VerifierManifest
	Fingerprint string
	Approved    bool
}

// VerifierStore stores registered verifiers. Every method is scoped to one
// project; a row of another project is ports.ErrNotFound.
type VerifierStore interface {
	// Upsert registers v by (project, name). A new verifier gets a new id and
	// Approved=false. An existing one keeps its id; it keeps Approved only when
	// its fingerprint is unchanged. It returns the stored row.
	Upsert(ctx context.Context, v Verifier) (Verifier, error)
	// List returns the project's verifiers ordered by name.
	List(ctx context.Context, projectID string) ([]Verifier, error)
	// Get returns one verifier by id, or ports.ErrNotFound.
	Get(ctx context.Context, projectID, id string) (Verifier, error)
	// Approve sets Approved on the verifier and returns the row.
	Approve(ctx context.Context, projectID, id string) (Verifier, error)
	// Delete removes the verifier; an unknown id is ports.ErrNotFound.
	Delete(ctx context.Context, projectID, id string) error
}

// VerifierUsage tells whether any run case references a verifier.
type VerifierUsage interface {
	// Referenced reports whether a run case of the project uses the verifier id.
	Referenced(ctx context.Context, projectID, id string) (bool, error)
}

// MemVerifierStore is a VerifierStore in memory, for tests and dev runs.
type MemVerifierStore struct {
	mu   sync.Mutex
	rows map[string]Verifier
}

var _ VerifierStore = (*MemVerifierStore)(nil)

// NewMemVerifierStore returns an empty store.
func NewMemVerifierStore() *MemVerifierStore { return &MemVerifierStore{rows: map[string]Verifier{}} }

// Upsert implements VerifierStore.
func (s *MemVerifierStore) Upsert(_ context.Context, v Verifier) (Verifier, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, old := range s.rows {
		if old.ProjectID == v.ProjectID && old.Name == v.Name {
			v.ID = id
			v.Approved = old.Approved && old.Fingerprint == v.Fingerprint
			s.rows[id] = v
			return v, nil
		}
	}
	v.ID = ids.New()
	v.Approved = false
	s.rows[v.ID] = v
	return v, nil
}

// List implements VerifierStore.
func (s *MemVerifierStore) List(_ context.Context, projectID string) ([]Verifier, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Verifier
	for _, v := range s.rows {
		if v.ProjectID == projectID {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Get implements VerifierStore.
func (s *MemVerifierStore) Get(_ context.Context, projectID, id string) (Verifier, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.rows[id]
	if !ok || v.ProjectID != projectID {
		return Verifier{}, fmt.Errorf("%w: verifier %s", ports.ErrNotFound, id)
	}
	return v, nil
}

// Approve implements VerifierStore.
func (s *MemVerifierStore) Approve(_ context.Context, projectID, id string) (Verifier, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.rows[id]
	if !ok || v.ProjectID != projectID {
		return Verifier{}, fmt.Errorf("%w: verifier %s", ports.ErrNotFound, id)
	}
	v.Approved = true
	s.rows[id] = v
	return v, nil
}

// Delete implements VerifierStore.
func (s *MemVerifierStore) Delete(_ context.Context, projectID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.rows[id]
	if !ok || v.ProjectID != projectID {
		return fmt.Errorf("%w: verifier %s", ports.ErrNotFound, id)
	}
	delete(s.rows, id)
	return nil
}

// MemUsage is a VerifierUsage in memory: Use marks a verifier id as referenced.
type MemUsage struct {
	mu   sync.Mutex
	used map[string]bool
}

var _ VerifierUsage = (*MemUsage)(nil)

// NewMemUsage returns a usage check that references nothing.
func NewMemUsage() *MemUsage { return &MemUsage{used: map[string]bool{}} }

// Use records that a run case references verifier id in project.
func (u *MemUsage) Use(projectID, id string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.used[projectID+"\x00"+id] = true
}

// Referenced implements VerifierUsage.
func (u *MemUsage) Referenced(_ context.Context, projectID, id string) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.used[projectID+"\x00"+id], nil
}
