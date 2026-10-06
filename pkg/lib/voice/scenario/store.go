package scenario

import (
	"context"
	"encoding/json"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Record is one qa_voice_scenarios row as the writer produces it. Timeline is
// the JSONB body and is valid against schemas/voice-scenario.json.
type Record struct {
	ID        string
	ProjectID string
	Name      string
	Route     string
	Status    Status
	Timeline  json.RawMessage
}

// Store persists scenarios. The SQL implementation arrives with the API and
// worker wiring; the writer only needs Save.
type Store interface {
	// Save inserts the record, or replaces the record with the same ID.
	Save(ctx context.Context, rec Record) error
}

// MemStore is an in-memory Store for tests and the standalone CLI.
type MemStore struct {
	mu   sync.Mutex
	recs map[string]Record
	ord  []string
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore { return &MemStore{recs: map[string]Record{}} }

// Save implements Store.
func (m *MemStore) Save(ctx context.Context, rec Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if rec.ID == "" || rec.ProjectID == "" {
		return ports.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.recs[rec.ID]; !ok {
		m.ord = append(m.ord, rec.ID)
	}
	m.recs[rec.ID] = rec
	return nil
}

// All returns the saved records in insertion order.
func (m *MemStore) All() []Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Record, 0, len(m.ord))
	for _, id := range m.ord {
		out = append(out, m.recs[id])
	}
	return out
}
