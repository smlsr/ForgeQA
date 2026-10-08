package tickets

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// LocalPrefix starts the ref of a ticket that has no Jira key: LOCAL-<n>, n
// counted per project.
const LocalPrefix = "LOCAL-"

// Record is one row of qa_tickets_local.
type Record struct {
	ID        string
	ProjectID string
	// Ref is the temp_or_key column: the Jira key, or LOCAL-<n>.
	Ref     string
	Source  common.TicketSource
	JiraKey string
	RawText string
	Payload common.Ticket
	// GateStatus is pass, fail or unknown.
	GateStatus string
	UpdatedAt  time.Time
}

// ETag is the entity tag of the record: its updated_at.
func (r Record) ETag() string {
	return `"` + r.UpdatedAt.UTC().Format(time.RFC3339Nano) + `"`
}

// ParseETag reads an If-Match value written by ETag. A weak prefix is accepted.
func ParseETag(v string) (time.Time, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "W/")
	v = strings.Trim(v, `"`)
	ts, err := time.Parse(time.RFC3339Nano, v)
	return ts, err == nil
}

// ListFilter selects and pages a list of tickets. Rows are in creation order.
type ListFilter struct {
	GateStatus string
	Source     common.TicketSource
	Limit      int
	Cursor     string
}

// RunInfo is the part of a qa_runs row the ticket view shows.
type RunInfo struct {
	ID            string     `json:"id"`
	Pass          int        `json:"pass"`
	Mode          string     `json:"mode"`
	Status        string     `json:"status"`
	Trigger       string     `json:"trigger,omitempty"`
	CostUsdMicros int64      `json:"costUsdMicros"`
	StartedAt     time.Time  `json:"startedAt"`
	EndedAt       *time.Time `json:"endedAt,omitempty"`
}

// StageOutput is the output of one stage of the latest run that has one.
type StageOutput struct {
	RunID  string          `json:"runId"`
	Stage  common.StageID  `json:"stage"`
	Status string          `json:"status"`
	Output json.RawMessage `json:"output"`
}

// StepsInfo is a revision of the English test steps of a ticket.
type StepsInfo struct {
	ID         string          `json:"id"`
	RunID      string          `json:"runId,omitempty"`
	Revision   int             `json:"revision"`
	Status     string          `json:"status"`
	Source     string          `json:"source,omitempty"`
	AcceptedAt *time.Time      `json:"acceptedAt,omitempty"`
	Body       json.RawMessage `json:"body,omitempty"`
}

// Store is the part of the database the tickets API needs. Every call names the
// project, so an implementation scopes the work to its tenant. A ref is a Jira
// key, a LOCAL-<n> ref, or the Jira key a local ticket was later linked to.
type Store interface {
	// Create inserts r. A record without a JiraKey gets the next LOCAL-<n> ref of
	// the project; with one, the key is the ref. A ref or key already in use
	// returns ports.ErrConflict.
	Create(ctx context.Context, projectID string, r Record) (Record, error)
	// Get reads one ticket, or returns ports.ErrNotFound.
	Get(ctx context.Context, projectID, ref string) (Record, error)
	// Update reads the ticket under a row lock, calls mutate and stores the
	// result. When ifMatch is set and differs from the stored updated_at it
	// returns ports.ErrConflict and does not call mutate.
	Update(ctx context.Context, projectID, ref string, ifMatch *time.Time, mutate func(*Record) error) (Record, error)
	// List returns one page of tickets and the cursor of the next page, "" on the last.
	List(ctx context.Context, projectID string, f ListFilter) ([]Record, string, error)
	// Runs lists the runs of the ticket, newest first.
	Runs(ctx context.Context, projectID string, r Record) ([]RunInfo, error)
	// LatestStage returns the output of stage from the most recent run of the
	// ticket that has one, or nil.
	LatestStage(ctx context.Context, projectID string, r Record, stage common.StageID) (*StageOutput, error)
	// LatestSteps returns the newest revision of the ticket's test steps, or nil.
	LatestSteps(ctx context.Context, projectID string, r Record) (*StepsInfo, error)
}

// MemoryStore is a Store in memory, for local runs and tests.
type MemoryStore struct {
	mu     sync.Mutex
	rows   map[string][]Record
	runs   map[string][]RunInfo
	stages map[string][]StageOutput
	steps  map[string][]StepsInfo
	now    func() time.Time
}

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		rows:   map[string][]Record{},
		runs:   map[string][]RunInfo{},
		stages: map[string][]StageOutput{},
		steps:  map[string][]StepsInfo{},
		now:    func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
	}
}

func (m *MemoryStore) find(projectID, ref string) int {
	for i, r := range m.rows[projectID] {
		if r.Ref == ref || (r.JiraKey != "" && r.JiraKey == ref) {
			return i
		}
	}
	return -1
}

func (m *MemoryStore) stamp(prev time.Time) time.Time {
	t := m.now()
	if !t.After(prev) {
		t = prev.Add(time.Microsecond)
	}
	return t
}

// Create implements Store.
func (m *MemoryStore) Create(_ context.Context, projectID string, r Record) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.JiraKey != "" {
		r.Ref = r.JiraKey
		if m.find(projectID, r.Ref) >= 0 {
			return Record{}, fmt.Errorf("%w: ticket %s already exists", ports.ErrConflict, r.Ref)
		}
	} else {
		n := 0
		for _, x := range m.rows[projectID] {
			if v, ok := strings.CutPrefix(x.Ref, LocalPrefix); ok {
				if k, err := strconv.Atoi(v); err == nil {
					n = max(n, k)
				}
			}
		}
		r.Ref = LocalPrefix + strconv.Itoa(n+1)
	}
	r.ID, r.ProjectID = ids.New(), projectID
	r.UpdatedAt = m.stamp(time.Time{})
	m.rows[projectID] = append(m.rows[projectID], clone(r))
	return clone(r), nil
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, projectID, ref string) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.find(projectID, ref)
	if i < 0 {
		return Record{}, fmt.Errorf("%w: ticket %s", ports.ErrNotFound, ref)
	}
	return clone(m.rows[projectID][i]), nil
}

// Update implements Store.
func (m *MemoryStore) Update(_ context.Context, projectID, ref string, ifMatch *time.Time, mutate func(*Record) error) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.find(projectID, ref)
	if i < 0 {
		return Record{}, fmt.Errorf("%w: ticket %s", ports.ErrNotFound, ref)
	}
	cur := clone(m.rows[projectID][i])
	if ifMatch != nil && !cur.UpdatedAt.Equal(*ifMatch) {
		return Record{}, fmt.Errorf("%w: ticket %s changed since it was read", ports.ErrConflict, ref)
	}
	next := clone(cur)
	if err := mutate(&next); err != nil {
		return Record{}, err
	}
	if next.JiraKey != "" && next.JiraKey != cur.JiraKey {
		for j, x := range m.rows[projectID] {
			if j != i && (x.Ref == next.JiraKey || x.JiraKey == next.JiraKey) {
				return Record{}, fmt.Errorf("%w: %s is already linked to %s", ports.ErrConflict, next.JiraKey, x.Ref)
			}
		}
	}
	next.ID, next.ProjectID, next.Ref = cur.ID, cur.ProjectID, cur.Ref
	next.UpdatedAt = m.stamp(cur.UpdatedAt)
	m.rows[projectID][i] = clone(next)
	return clone(next), nil
}

// List implements Store.
func (m *MemoryStore) List(_ context.Context, projectID string, f ListFilter) ([]Record, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	limit := f.Limit
	if limit < 1 {
		limit = 50
	}
	var out []Record
	for _, r := range m.rows[projectID] {
		if f.Cursor != "" && r.ID <= f.Cursor {
			continue
		}
		if f.GateStatus != "" && r.GateStatus != f.GateStatus {
			continue
		}
		if f.Source != "" && r.Source != f.Source {
			continue
		}
		out = append(out, clone(r))
	}
	slices.SortFunc(out, func(a, b Record) int { return strings.Compare(a.ID, b.ID) })
	if len(out) <= limit {
		return out, "", nil
	}
	return out[:limit], out[limit-1].ID, nil
}

func refKeys(projectID string, r Record) []string {
	keys := []string{projectID + "/" + r.Ref}
	if r.JiraKey != "" && r.JiraKey != r.Ref {
		keys = append(keys, projectID+"/"+r.JiraKey)
	}
	return keys
}

// Runs implements Store.
func (m *MemoryStore) Runs(_ context.Context, projectID string, r Record) ([]RunInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []RunInfo
	for _, k := range refKeys(projectID, r) {
		out = append(out, m.runs[k]...)
	}
	slices.SortStableFunc(out, func(a, b RunInfo) int { return b.StartedAt.Compare(a.StartedAt) })
	return out, nil
}

// LatestStage implements Store.
func (m *MemoryStore) LatestStage(_ context.Context, projectID string, r Record, stage common.StageID) (*StageOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range refKeys(projectID, r) {
		list := m.stages[k]
		for i := len(list) - 1; i >= 0; i-- {
			if list[i].Stage == stage {
				out := list[i]
				return &out, nil
			}
		}
	}
	return nil, nil
}

// LatestSteps implements Store.
func (m *MemoryStore) LatestSteps(_ context.Context, projectID string, r Record) (*StepsInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var best *StepsInfo
	for _, k := range refKeys(projectID, r) {
		for i := range m.steps[k] {
			if s := m.steps[k][i]; best == nil || s.Revision > best.Revision {
				best = &s
			}
		}
	}
	return best, nil
}

// SeedRun adds a run to the ticket ref, newest first.
func (m *MemoryStore) SeedRun(projectID, ref string, run RunInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := projectID + "/" + ref
	m.runs[k] = append([]RunInfo{run}, m.runs[k]...)
}

// SeedStage adds a stage output; a later one of the same stage wins.
func (m *MemoryStore) SeedStage(projectID, ref string, out StageOutput) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := projectID + "/" + ref
	m.stages[k] = append(m.stages[k], out)
}

// SeedSteps adds a revision of the ticket's test steps.
func (m *MemoryStore) SeedSteps(projectID, ref string, s StepsInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := projectID + "/" + ref
	m.steps[k] = append(m.steps[k], s)
}

func clone(r Record) Record {
	b, _ := json.Marshal(r.Payload)
	_ = json.Unmarshal(b, &r.Payload)
	return r
}
