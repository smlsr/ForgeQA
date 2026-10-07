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

// ScoutRun is one qa_scout_runs row. The table has no status column: a run is
// pending while Report holds {"status":"pending"} and done once the worker
// has stored its report under the same id.
type ScoutRun struct {
	ID        string
	ProjectID string
	SCM       common.ScmKind
	// Report is the JSON document of schemas/scout-report.json, plus the keys
	// status and applied that this API adds.
	Report    json.RawMessage
	CreatedAt time.Time
}

// ScoutStore persists scout runs. Every method is scoped to a project: a run
// of another project is ports.ErrNotFound.
type ScoutStore interface {
	// Create inserts a run.
	Create(ctx context.Context, run ScoutRun) error
	// Get returns one run, or ports.ErrNotFound.
	Get(ctx context.Context, projectID, id string) (ScoutRun, error)
	// List returns the project's runs, newest first.
	List(ctx context.Context, projectID string) ([]ScoutRun, error)
	// Update replaces the report of a run, or returns ports.ErrNotFound.
	Update(ctx context.Context, projectID, id string, report json.RawMessage) error
}

// MemScoutStore is an in-memory ScoutStore for tests and dev runs.
type MemScoutStore struct {
	mu   sync.Mutex
	runs map[string]ScoutRun
}

var _ ScoutStore = (*MemScoutStore)(nil)

// NewMemScoutStore returns an empty store.
func NewMemScoutStore() *MemScoutStore { return &MemScoutStore{runs: map[string]ScoutRun{}} }

// Create implements ScoutStore.
func (s *MemScoutStore) Create(_ context.Context, run ScoutRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.runs[run.ID]; ok {
		return fmt.Errorf("%w: scout run %s exists", ports.ErrConflict, run.ID)
	}
	run.Report = append(json.RawMessage(nil), run.Report...)
	s.runs[run.ID] = run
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
	run.Report = append(json.RawMessage(nil), run.Report...)
	return run, nil
}

// List implements ScoutStore.
func (s *MemScoutStore) List(_ context.Context, projectID string) ([]ScoutRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ScoutRun
	for _, run := range s.runs {
		if run.ProjectID == projectID {
			run.Report = append(json.RawMessage(nil), run.Report...)
			out = append(out, run)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// Update implements ScoutStore.
func (s *MemScoutStore) Update(_ context.Context, projectID, id string, report json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs[id]
	if !ok || run.ProjectID != projectID {
		return fmt.Errorf("%w: scout run %s", ports.ErrNotFound, id)
	}
	run.Report = append(json.RawMessage(nil), report...)
	s.runs[id] = run
	return nil
}
