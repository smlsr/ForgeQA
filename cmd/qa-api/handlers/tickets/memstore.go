package tickets

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// AuditEntry is one audit row a MemoryStore recorded.
type AuditEntry struct {
	Actor     string
	ProjectID string
	Action    string
	Payload   map[string]any
}

type memTicket struct {
	rec Record
	seq int
}

// MemoryStore is a Store in memory, for local runs without a database and for tests.
type MemoryStore struct {
	mu       sync.Mutex
	now      func() time.Time
	seq      int
	tickets  map[string]map[string]*memTicket
	activity map[string]Activity
	audit    []AuditEntry
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty store. now is the clock; nil means time.Now.
func NewMemoryStore(now func() time.Time) *MemoryStore {
	if now == nil {
		now = time.Now
	}
	return &MemoryStore{now: now, tickets: map[string]map[string]*memTicket{}, activity: map[string]Activity{}}
}

func stamp(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

func (m *MemoryStore) project(id string) map[string]*memTicket {
	p, ok := m.tickets[id]
	if !ok {
		p = map[string]*memTicket{}
		m.tickets[id] = p
	}
	return p
}

func (m *MemoryStore) find(projectID, ref string) *memTicket {
	p := m.tickets[projectID]
	if t, ok := p[ref]; ok {
		return t
	}
	for _, t := range p {
		if t.rec.JiraKey != "" && t.rec.JiraKey == ref {
			return t
		}
	}
	return nil
}

// Create implements Store.
func (m *MemoryStore) Create(_ context.Context, _ common.Claims, projectID string, rec Record) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.project(projectID)
	if rec.Ref == "" {
		next := 1
		for ref := range p {
			if n, ok := localNumber(ref); ok && n >= next {
				next = n + 1
			}
		}
		rec.Ref = fmt.Sprintf("LOCAL-%d", next)
	}
	if m.find(projectID, rec.Ref) != nil || (rec.JiraKey != "" && m.find(projectID, rec.JiraKey) != nil) {
		return Record{}, ErrExists
	}
	rec.UpdatedAt = stamp(m.now())
	m.seq++
	p[rec.Ref] = &memTicket{rec: rec, seq: m.seq}
	return rec, nil
}

func localNumber(ref string) (int, bool) {
	rest, ok := strings.CutPrefix(ref, "LOCAL-")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n > 0
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, _ common.Claims, projectID, ref string) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.find(projectID, ref)
	if t == nil {
		return Record{}, ErrNotFound
	}
	return t.rec, nil
}

// List implements Store.
func (m *MemoryStore) List(_ context.Context, _ common.Claims, projectID string, f ListFilter) ([]Record, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []*memTicket
	for _, t := range m.tickets[projectID] {
		if f.GateStatus != "" && t.rec.GateStatus != f.GateStatus {
			continue
		}
		if f.Source != "" && t.rec.Source != f.Source {
			continue
		}
		all = append(all, t)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].seq < all[j].seq })
	after := 0
	if f.Cursor != "" {
		n, err := strconv.Atoi(f.Cursor)
		if err != nil {
			return nil, "", fmt.Errorf("tickets: bad cursor")
		}
		after = n
	}
	var out []Record
	next, last := "", 0
	for _, t := range all {
		if t.seq <= after {
			continue
		}
		if len(out) == f.Limit {
			next = strconv.Itoa(last)
			break
		}
		out = append(out, t.rec)
		last = t.seq
	}
	return out, next, nil
}

// Update implements Store.
func (m *MemoryStore) Update(_ context.Context, _ common.Claims, projectID string, rec Record, expected time.Time) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.find(projectID, rec.Ref)
	if t == nil {
		return Record{}, ErrNotFound
	}
	if !expected.IsZero() && !stamp(expected).Equal(t.rec.UpdatedAt) {
		return Record{}, ErrStale
	}
	rec.Ref, rec.Source = t.rec.Ref, t.rec.Source
	rec.UpdatedAt = stamp(m.now())
	if !rec.UpdatedAt.After(t.rec.UpdatedAt) {
		rec.UpdatedAt = t.rec.UpdatedAt.Add(time.Microsecond)
	}
	t.rec = rec
	return rec, nil
}

// SetActivity scripts what Activity returns for a ticket.
func (m *MemoryStore) SetActivity(projectID, ref string, a Activity) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.activity[projectID+"/"+ref] = a
}

// Activity implements Store.
func (m *MemoryStore) Activity(_ context.Context, _ common.Claims, projectID, ref string) (Activity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.find(projectID, ref)
	if t == nil {
		return Activity{}, ErrNotFound
	}
	return m.activity[projectID+"/"+t.rec.Ref], nil
}

// Audit implements Store.
func (m *MemoryStore) Audit(_ context.Context, claims common.Claims, projectID, action string, payload map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audit = append(m.audit, AuditEntry{Actor: claims.Subject, ProjectID: projectID, Action: action, Payload: payload})
	return nil
}

// AuditLog returns the audit rows recorded so far, oldest first.
func (m *MemoryStore) AuditLog() []AuditEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]AuditEntry(nil), m.audit...)
}
