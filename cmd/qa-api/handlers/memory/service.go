package memory

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	memlib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Entries is the memory behaviour the handlers call. Every method is scoped to
// one project: Get and Update answer ports.ErrNotFound for an entry of another
// project, so a foreign id is indistinguishable from a missing one.
type Entries interface {
	// List returns every entry of the project in any status, oldest id first.
	List(ctx context.Context, projectID string) ([]common.MemoryEntry, error)
	// Get returns one entry of the project.
	Get(ctx context.Context, projectID, id string) (common.MemoryEntry, error)
	// Add stores an active entry with confidence 1.0 by a person.
	Add(ctx context.Context, projectID string, section common.MemorySection, body, actor string) (common.MemoryEntry, error)
	// Update replaces the body and section of an entry and raises its version.
	Update(ctx context.Context, projectID, id string, section common.MemorySection, body string) (common.MemoryEntry, error)
	// Retire takes an entry out of use; it can be repeated.
	Retire(ctx context.Context, id, actor string) (common.MemoryEntry, error)
	// Confirm makes a proposed entry active with confidence 1.0.
	Confirm(ctx context.Context, id, actor string) (common.MemoryEntry, error)
	// Reject retires a proposed entry.
	Reject(ctx context.Context, id, actor string) (common.MemoryEntry, error)
	// ProposeFromScout stores a scout proposal as a proposed entry; a fact the
	// project already has is not stored twice.
	ProposeFromScout(ctx context.Context, projectID, scoutRunID string, section common.MemorySection, body string) (common.MemoryEntry, error)
	// Render returns the active entries as MEMORY.md.
	Render(ctx context.Context, projectID string) (string, error)
	// Import proposes one entry per bullet of a MEMORY.md.
	Import(ctx context.Context, projectID, markdown string) (memlib.ImportResult, error)
	// Sync moves MEMORY.md between the store and the repository; direction is
	// pull or push.
	Sync(ctx context.Context, projectID, direction string) (SyncResult, error)
}

// SyncResult is the answer of POST /v1/memory/sync.
type SyncResult struct {
	// Direction is pull or push.
	Direction string `json:"direction"`
	// Status is synced, or up_to_date when push found the repository current.
	Status string `json:"status"`
	// Proposals counts the entries a pull proposed.
	Proposals int `json:"proposals,omitempty"`
	// Warnings lists what a pull could not read.
	Warnings []string `json:"warnings,omitempty"`
	// PullRequest is the pull request a push opened or updated.
	PullRequest *common.PullRequest `json:"pullRequest,omitempty"`
}

// EntriesAdapter implements Entries over the memory engine and its store.
type EntriesAdapter struct {
	engine *memlib.Engine
	store  memlib.Store
	clock  clock.Clock
	mu     sync.Mutex
}

var _ Entries = (*EntriesAdapter)(nil)

// NewEntries returns the Entries of engine, reading and writing entries through
// store, which must be the store the engine was built with. A nil clk means the
// wall clock.
func NewEntries(engine *memlib.Engine, store memlib.Store, clk clock.Clock) *EntriesAdapter {
	if clk == nil {
		clk = clock.Real{}
	}
	return &EntriesAdapter{engine: engine, store: store, clock: clk}
}

// List implements Entries.
func (s *EntriesAdapter) List(ctx context.Context, projectID string) ([]common.MemoryEntry, error) {
	return s.store.List(ctx, projectID)
}

// Get implements Entries.
func (s *EntriesAdapter) Get(ctx context.Context, projectID, id string) (common.MemoryEntry, error) {
	e, err := s.store.Get(ctx, id)
	if err != nil {
		return common.MemoryEntry{}, err
	}
	if e.ProjectID != projectID {
		return common.MemoryEntry{}, fmt.Errorf("%w: memory entry %s", ports.ErrNotFound, id)
	}
	return e, nil
}

// Add implements Entries.
func (s *EntriesAdapter) Add(ctx context.Context, projectID string, section common.MemorySection, body, actor string) (common.MemoryEntry, error) {
	return s.engine.Add(ctx, projectID, section, body, actor)
}

// Update implements Entries. The engine has no edit operation, so the entry is
// rewritten in the store and the engine's cache of the project is dropped.
func (s *EntriesAdapter) Update(ctx context.Context, projectID, id string, section common.MemorySection, body string) (common.MemoryEntry, error) {
	if !section.Valid() {
		return common.MemoryEntry{}, fmt.Errorf("%w: unknown memory section %q", ports.ErrInvalid, section)
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return common.MemoryEntry{}, fmt.Errorf("%w: memory entry needs a body", ports.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.Get(ctx, projectID, id)
	if err != nil {
		return common.MemoryEntry{}, err
	}
	if cur.Status == common.MemoryStatusRetired {
		return common.MemoryEntry{}, fmt.Errorf("%w: memory entry %s is retired", ports.ErrInvalid, id)
	}
	if cur.Section == section && cur.Body == body {
		return cur, nil
	}
	cur.Section, cur.Body = section, body
	cur.Version++
	ts := common.NewTimestamp(s.clock.Now().UTC())
	cur.UpdatedAt = &ts
	if err := s.store.Save(ctx, cur); err != nil {
		return common.MemoryEntry{}, err
	}
	s.engine.Invalidate(projectID)
	return cur, nil
}

// Retire implements Entries.
func (s *EntriesAdapter) Retire(ctx context.Context, id, actor string) (common.MemoryEntry, error) {
	return s.engine.Retire(ctx, id, actor)
}

// Confirm implements Entries.
func (s *EntriesAdapter) Confirm(ctx context.Context, id, actor string) (common.MemoryEntry, error) {
	return s.engine.Confirm(ctx, id, actor)
}

// Reject implements Entries.
func (s *EntriesAdapter) Reject(ctx context.Context, id, actor string) (common.MemoryEntry, error) {
	return s.engine.Reject(ctx, id, actor)
}

// ProposeFromScout implements Entries.
func (s *EntriesAdapter) ProposeFromScout(ctx context.Context, projectID, scoutRunID string, section common.MemorySection, body string) (common.MemoryEntry, error) {
	return s.engine.ProposeFact(ctx, projectID, section, body, common.MemorySource{Kind: common.MemorySourceKindScout, RunID: scoutRunID})
}

// Render implements Entries.
func (s *EntriesAdapter) Render(ctx context.Context, projectID string) (string, error) {
	return s.engine.Render(ctx, projectID)
}

// Import implements Entries.
func (s *EntriesAdapter) Import(ctx context.Context, projectID, markdown string) (memlib.ImportResult, error) {
	return s.engine.Import(ctx, projectID, markdown, "import")
}

// Sync implements Entries.
func (s *EntriesAdapter) Sync(ctx context.Context, projectID, direction string) (SyncResult, error) {
	res := SyncResult{Direction: direction, Status: "synced"}
	if direction == "pull" {
		imported, err := s.engine.SyncFromRepo(ctx, projectID, "")
		if err != nil {
			return SyncResult{}, err
		}
		res.Proposals, res.Warnings = len(imported.Proposals), imported.Warnings
		return res, nil
	}
	pr, err := s.engine.PushToRepo(ctx, projectID, "")
	switch {
	case errors.Is(err, memlib.ErrUpToDate):
		res.Status = "up_to_date"
	case err != nil:
		return SyncResult{}, err
	default:
		res.PullRequest = &pr
	}
	return res, nil
}

func pathID(r *http.Request) string { return chi.URLParam(r, "id") }
