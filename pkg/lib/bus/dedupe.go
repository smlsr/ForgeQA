package bus

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// DedupeTTL is how long a qa_bus_dedupe row is kept. A broker redelivers
// within minutes, so seven days is far beyond any redelivery window.
const DedupeTTL = 7 * 24 * time.Hour

// DedupeStore remembers which (consumer, event id) pairs were already taken,
// so an at-least-once redelivery does not run a handler twice.
type DedupeStore interface {
	// Claim records the pair and reports whether this call was the first.
	Claim(ctx context.Context, consumer, eventID string) (first bool, err error)
	// Release forgets the pair so a redelivery runs the handler again.
	Release(ctx context.Context, consumer, eventID string) error
	// Sweep deletes pairs recorded before olderThan and returns how many.
	Sweep(ctx context.Context, olderThan time.Time) (int64, error)
}

// dedupeKey is the qa_bus_dedupe.event_id value. The table's primary key is
// the event id alone, so the consumer is part of the key: two consumers of
// one event each get their own row.
func dedupeKey(consumer, eventID string) string { return consumer + ":" + eventID }

// MemoryDedupe is an in-memory DedupeStore for tests and FakeBus.
type MemoryDedupe struct {
	clock clock.Clock

	mu   sync.Mutex
	seen map[string]time.Time
}

// NewMemoryDedupe returns an empty store stamping rows with clk (nil: wall clock).
func NewMemoryDedupe(clk clock.Clock) *MemoryDedupe {
	if clk == nil {
		clk = clock.Real{}
	}
	return &MemoryDedupe{clock: clk, seen: map[string]time.Time{}}
}

// Claim implements DedupeStore.
func (m *MemoryDedupe) Claim(_ context.Context, consumer, eventID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := dedupeKey(consumer, eventID)
	if _, dup := m.seen[key]; dup {
		return false, nil
	}
	m.seen[key] = m.clock.Now()
	return true, nil
}

// Release implements DedupeStore.
func (m *MemoryDedupe) Release(_ context.Context, consumer, eventID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.seen, dedupeKey(consumer, eventID))
	return nil
}

// Sweep implements DedupeStore.
func (m *MemoryDedupe) Sweep(_ context.Context, olderThan time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for k, at := range m.seen {
		if at.Before(olderThan) {
			delete(m.seen, k)
			n++
		}
	}
	return n, nil
}

// Rows returns how many pairs are stored.
func (m *MemoryDedupe) Rows() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.seen)
}

// Execer is the part of *sql.DB, *sql.Tx and *sql.Conn that SQLDedupe uses.
// Pass the *sql.DB under the service's GORM handle (gorm.DB.DB()).
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

const (
	sqlClaim   = `INSERT INTO qa_bus_dedupe (event_id, consumer, seen_at) VALUES ($1, $2, $3) ON CONFLICT (event_id) DO NOTHING`
	sqlRelease = `DELETE FROM qa_bus_dedupe WHERE event_id = $1`
	sqlSweep   = `DELETE FROM qa_bus_dedupe WHERE seen_at < $1`
)

// SQLDedupe stores the pairs in the qa_bus_dedupe table (migration 004).
type SQLDedupe struct {
	db    Execer
	clock clock.Clock
}

// NewSQLDedupe returns a store over db, stamping rows with clk (nil: wall clock).
func NewSQLDedupe(db Execer, clk clock.Clock) *SQLDedupe {
	if clk == nil {
		clk = clock.Real{}
	}
	return &SQLDedupe{db: db, clock: clk}
}

// Claim inserts the row and reports whether it was new.
func (s *SQLDedupe) Claim(ctx context.Context, consumer, eventID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, sqlClaim, dedupeKey(consumer, eventID), consumer, s.clock.Now().UTC())
	if err != nil {
		return false, fmt.Errorf("bus: claim dedupe row: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("bus: claim dedupe row: %w", err)
	}
	return n == 1, nil
}

// Release deletes the row so the event can be processed again.
func (s *SQLDedupe) Release(ctx context.Context, consumer, eventID string) error {
	if _, err := s.db.ExecContext(ctx, sqlRelease, dedupeKey(consumer, eventID)); err != nil {
		return fmt.Errorf("bus: release dedupe row: %w", err)
	}
	return nil
}

// Sweep deletes rows older than olderThan.
func (s *SQLDedupe) Sweep(ctx context.Context, olderThan time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, sqlSweep, olderThan.UTC())
	if err != nil {
		return 0, fmt.Errorf("bus: sweep dedupe rows: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("bus: sweep dedupe rows: %w", err)
	}
	return n, nil
}
