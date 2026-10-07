package audit

import (
	"context"
	"slices"
	"sort"
	"sync"
)

// MemoryLog keeps audit entries in memory, for local runs without a database and
// for tests. It is safe for concurrent use.
type MemoryLog struct {
	mu      sync.Mutex
	entries []Entry
}

// Insert implements Sink.
func (m *MemoryLog) Insert(_ context.Context, e Entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = append(m.entries, e)
	return nil
}

// All returns a copy of every entry of every tenant, oldest first.
func (m *MemoryLog) All() []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.entries)
}

// List returns the entries of tenantID selected by f, in id order, at most
// f.PageLimit()+1 of them. The extra entry tells the caller another page exists.
func (m *MemoryLog) List(_ context.Context, tenantID string, f Filter) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Entry
	for _, e := range m.entries {
		if e.TenantID == tenantID && f.Matches(e) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if n := f.PageLimit() + 1; len(out) > n {
		out = out[:n]
	}
	return out, nil
}

// Matches reports whether e passes every condition of f except the tenant.
func (f Filter) Matches(e Entry) bool {
	switch {
	case f.Actor != "" && e.Actor != f.Actor:
		return false
	case f.Action != "" && e.Action != f.Action:
		return false
	case !f.From.IsZero() && e.CreatedAt.Before(f.From):
		return false
	case !f.To.IsZero() && !e.CreatedAt.Before(f.To):
		return false
	case f.Cursor != "" && e.ID <= f.Cursor:
		return false
	}
	if len(f.ProjectIDs) > 0 {
		return slices.Contains(f.ProjectIDs, e.ProjectID)
	}
	return f.TenantWide
}
