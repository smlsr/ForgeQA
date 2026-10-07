package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Scout run statuses.
const (
	// ScoutPending is a run that was requested and has no report yet.
	ScoutPending = "pending"
	// ScoutFinished is a run whose report the worker stored.
	ScoutFinished = "finished"
	// ScoutFailed is a run whose request could not be handed to the worker.
	ScoutFailed = "failed"
)

// ScoutRun is one scout run of a project. It maps to a qa_scout_runs row: the
// table has no status column, so a DB-backed ScoutStore keeps Status, Repos,
// Full, RequestedBy and Applied next to the scout report inside the row's
// report JSON, which allows extra properties.
type ScoutRun struct {
	// ID is the scout run id (ULID).
	ID string `json:"id"`
	// ProjectID is the project the run belongs to.
	ProjectID string `json:"-"`
	// Status is ScoutPending, ScoutFinished or ScoutFailed.
	Status string `json:"status"`
	// Repos are the repositories the caller asked for; empty means the project's own.
	Repos []string `json:"repos,omitempty"`
	// Full lifts the scan's file and depth limits.
	Full bool `json:"full"`
	// RequestedBy is the subject that asked for the run.
	RequestedBy string `json:"requestedBy"`
	// CreatedAt is when the run was requested (UTC).
	CreatedAt time.Time `json:"createdAt"`
	// Report is the scout.Report JSON the worker stored; nil while pending.
	Report json.RawMessage `json:"-"`
	// Applied holds the ids of the proposals already applied.
	Applied []string `json:"-"`
}

// ScoutStore persists scout runs for the handlers. The worker writes the
// report through the same store; the API sets Status, Applied and the request.
type ScoutStore interface {
	// Save inserts the run or replaces the one with the same id.
	Save(ctx context.Context, run ScoutRun) error
	// Get returns a run of the project; another project's id is ports.ErrNotFound.
	Get(ctx context.Context, projectID, id string) (ScoutRun, error)
	// List returns the project's runs, newest first.
	List(ctx context.Context, projectID string) ([]ScoutRun, error)
}

// MemScoutStore is an in-memory ScoutStore for tests and local runs.
type MemScoutStore struct {
	mu   sync.Mutex
	runs map[string]ScoutRun
}

var _ ScoutStore = (*MemScoutStore)(nil)

// NewMemScoutStore returns an empty store.
func NewMemScoutStore() *MemScoutStore { return &MemScoutStore{runs: map[string]ScoutRun{}} }

// Save implements ScoutStore.
func (s *MemScoutStore) Save(_ context.Context, run ScoutRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[run.ID] = copyRun(run)
	return nil
}

// Get implements ScoutStore.
func (s *MemScoutStore) Get(_ context.Context, projectID, id string) (ScoutRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs[id]
	if !ok || run.ProjectID != projectID {
		return ScoutRun{}, fmt.Errorf("%w: scout run %s", ports.ErrNotFound, id)
	}
	return copyRun(run), nil
}

// List implements ScoutStore.
func (s *MemScoutStore) List(_ context.Context, projectID string) ([]ScoutRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ScoutRun
	for _, run := range s.runs {
		if run.ProjectID == projectID {
			out = append(out, copyRun(run))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func copyRun(r ScoutRun) ScoutRun {
	r.Repos = append([]string(nil), r.Repos...)
	r.Applied = append([]string(nil), r.Applied...)
	r.Report = append(json.RawMessage(nil), r.Report...)
	return r
}

// Applier creates the row behind one applied scout proposal that is not a
// memory entry: an environment, an area, a test command, a connector or a
// skill. Memory proposals go through Entries.ProposeFromScout instead.
type Applier interface {
	// Apply creates the row and returns true, or returns false when the project
	// already has it. A table with a status column gets the row as proposed;
	// any other table gets the row directly and the caller audits it.
	Apply(ctx context.Context, projectID string, p common.ScoutProposal) (created bool, err error)
}

// MemApplier is an in-memory Applier that records what it created.
type MemApplier struct {
	mu   sync.Mutex
	rows map[string][]common.ScoutProposal
}

var _ Applier = (*MemApplier)(nil)

// NewMemApplier returns an empty applier.
func NewMemApplier() *MemApplier { return &MemApplier{rows: map[string][]common.ScoutProposal{}} }

// Apply implements Applier.
func (a *MemApplier) Apply(_ context.Context, projectID string, p common.ScoutProposal) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, have := range a.rows[projectID] {
		if have.Kind == p.Kind && have.Body == p.Body {
			return false, nil
		}
	}
	a.rows[projectID] = append(a.rows[projectID], p)
	return true, nil
}

// Rows returns what was created for the project and kind ("" means every kind).
func (a *MemApplier) Rows(projectID, kind string) []common.ScoutProposal {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []common.ScoutProposal
	for _, p := range a.rows[projectID] {
		if kind == "" || p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}
