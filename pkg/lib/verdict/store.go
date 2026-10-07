package verdict

import (
	"context"
	"errors"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ErrRunNotFound is returned by a Store for a run the project does not hold.
var ErrRunNotFound = errors.New("verdict: run not found")

// Store is the part of the database S10 writes and reads: qa_verdicts,
// qa_run_cases and the previous pass of the ticket.
type Store interface {
	// Save writes the verdict of its run (replacing an earlier one: a run has
	// exactly one) and sets the status of the qa_run_cases rows in rows,
	// creating a row that does not exist yet. The payload is validated against
	// schemas/verdict.json. A run of another project returns ErrRunNotFound.
	Save(ctx context.Context, projectID string, v common.Verdict, rows []RunCaseRow) error
	// Previous returns the latest earlier pass of the ticket that has a
	// verdict, or nil when there is none.
	Previous(ctx context.Context, projectID, ticketRef string, beforePass int) (*Previous, error)
}

// MemStore is an in-memory Store for tests.
type MemStore struct {
	mu       sync.Mutex
	verdicts map[string]common.Verdict
	rows     map[string][]RunCaseRow
	prev     map[string]*Previous
	runs     map[string]string
}

// NewMemStore returns an empty store that holds every run of every project.
func NewMemStore() *MemStore {
	return &MemStore{
		verdicts: map[string]common.Verdict{}, rows: map[string][]RunCaseRow{},
		prev: map[string]*Previous{}, runs: map[string]string{},
	}
}

// AddPrevious seeds the previous pass of a ticket.
func (m *MemStore) AddPrevious(projectID, ticketRef string, p *Previous) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prev[projectID+"/"+ticketRef] = p
}

// Save implements Store.
func (m *MemStore) Save(_ context.Context, projectID string, v common.Verdict, rows []RunCaseRow) error {
	if v.ProjectID != projectID {
		return ErrRunNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.verdicts[v.RunID] = v
	m.rows[v.RunID] = append([]RunCaseRow(nil), rows...)
	return nil
}

// Previous implements Store.
func (m *MemStore) Previous(_ context.Context, projectID, ticketRef string, _ int) (*Previous, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prev[projectID+"/"+ticketRef], nil
}

// Verdict returns the verdict saved for a run.
func (m *MemStore) Verdict(runID string) (common.Verdict, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.verdicts[runID]
	return v, ok
}

// Rows returns the qa_run_cases updates saved for a run, sorted.
func (m *MemStore) Rows(runID string) []RunCaseRow {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]RunCaseRow(nil), m.rows[runID]...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].ACID != out[j].ACID {
			return out[i].ACID < out[j].ACID
		}
		return out[i].SkillKey < out[j].SkillKey
	})
	return out
}
