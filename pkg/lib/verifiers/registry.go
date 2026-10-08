package verifiers

import (
	"context"
	"fmt"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Record is one qa_custom_verifiers row.
type Record struct {
	ProjectID   string
	Name        string
	Path        string
	Manifest    common.VerifierManifest
	Fingerprint string
	Approved    bool
}

// Registry stores registered verifiers. The production implementation is the
// qa_custom_verifiers table behind the A-022 API; MemRegistry serves tests and
// single-process use.
type Registry interface {
	// Register upserts the verifier. A new verifier, or one whose fingerprint
	// changed, is stored with Approved=false; an unchanged one keeps its flag.
	// It returns the stored row.
	Register(ctx context.Context, rec Record) (Record, error)
	// Get returns the row, or ports.ErrNotFound.
	Get(ctx context.Context, projectID, name string) (Record, error)
	// Approve marks the verifier approved when fingerprint is the registered
	// one; a different fingerprint is ports.ErrInvalidState, because the human
	// approved code that is no longer the code in the repository.
	Approve(ctx context.Context, projectID, name, fingerprint string) error
}

// MemRegistry is an in-memory Registry.
type MemRegistry struct {
	mu   sync.Mutex
	rows map[string]Record
}

var _ Registry = (*MemRegistry)(nil)

// NewMemRegistry returns an empty registry.
func NewMemRegistry() *MemRegistry { return &MemRegistry{rows: map[string]Record{}} }

func key(projectID, name string) string { return projectID + "\x00" + name }

// Register implements Registry.
func (r *MemRegistry) Register(_ context.Context, rec Record) (Record, error) {
	if rec.Name == "" || rec.Fingerprint == "" {
		return Record{}, fmt.Errorf("%w: a verifier record needs a name and a fingerprint", ports.ErrInvalid)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(rec.ProjectID, rec.Name)
	old, ok := r.rows[k]
	rec.Approved = ok && old.Approved && old.Fingerprint == rec.Fingerprint
	rec.Manifest.Approved = rec.Approved
	r.rows[k] = rec
	return rec, nil
}

// Get implements Registry.
func (r *MemRegistry) Get(_ context.Context, projectID, name string) (Record, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.rows[key(projectID, name)]
	if !ok {
		return Record{}, fmt.Errorf("%w: verifier %s", ports.ErrNotFound, name)
	}
	return rec, nil
}

// Approve implements Registry.
func (r *MemRegistry) Approve(_ context.Context, projectID, name, fingerprint string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.rows[key(projectID, name)]
	if !ok {
		return fmt.Errorf("%w: verifier %s", ports.ErrNotFound, name)
	}
	if rec.Fingerprint != fingerprint {
		return fmt.Errorf("%w: verifier %s changed since it was registered", ports.ErrInvalidState, name)
	}
	rec.Approved = true
	rec.Manifest.Approved = true
	r.rows[key(projectID, name)] = rec
	return nil
}
