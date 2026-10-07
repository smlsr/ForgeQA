package vault

import (
	"context"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Row is one stored secret as the database holds it: sealed, never plain.
type Row struct {
	ProjectID  string
	Name       string
	Ciphertext []byte
	Nonce      []byte
	KeyVersion int
	CreatedAt  time.Time
}

// Entry is what the API shows of a secret: its name and when it was written.
type Entry struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store persists sealed rows. DBStore is the Postgres implementation and
// MemoryStore the test double.
type Store interface {
	// Put inserts the row or replaces the row of the same project and name, and
	// returns the creation time the store stamped.
	Put(ctx context.Context, row Row) (time.Time, error)
	// Get returns the row, or ErrNotFound.
	Get(ctx context.Context, project, name string) (Row, error)
	// Delete removes the row. It returns ErrNotFound when there is none and an
	// *InUseError, deleting nothing, when a connector or notification refers to it.
	Delete(ctx context.Context, project, name string) error
	// List returns the names and creation times of the project, sorted by name.
	List(ctx context.Context, project string) ([]Entry, error)
	// Rewrap calls fn for every row of every project in one atomic step and
	// stores what fn returns. When fn fails nothing changes. It returns the
	// number of rows rewritten.
	Rewrap(ctx context.Context, fn func(Row) (Row, error)) (int, error)
}

// MemoryStore keeps rows in memory. It also holds the referrers a test
// declares, which stand in for the connector and notification tables.
type MemoryStore struct {
	mu        sync.Mutex
	clock     clock.Clock
	rows      map[[2]string]Row
	referrers map[[2]string][]Referrer
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty store. A nil clock is the wall clock.
func NewMemoryStore(c clock.Clock) *MemoryStore {
	if c == nil {
		c = clock.Real{}
	}
	return &MemoryStore{clock: c, rows: map[[2]string]Row{}, referrers: map[[2]string][]Referrer{}}
}

// AddReferrer declares that r uses the secret, so Delete refuses it.
func (m *MemoryStore) AddReferrer(project, name string, r Referrer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := [2]string{project, name}
	m.referrers[k] = append(m.referrers[k], r)
}

// ClearReferrers forgets every referrer of the secret, as deleting the
// connector would.
func (m *MemoryStore) ClearReferrers(project, name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.referrers, [2]string{project, name})
}

// Row returns a copy of the stored row, for tests that inspect the ciphertext.
func (m *MemoryStore) Row(project, name string) (Row, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[[2]string{project, name}]
	return clone(r), ok
}

func clone(r Row) Row {
	r.Ciphertext = append([]byte(nil), r.Ciphertext...)
	r.Nonce = append([]byte(nil), r.Nonce...)
	return r
}

// Put implements Store.
func (m *MemoryStore) Put(_ context.Context, row Row) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row = clone(row)
	row.CreatedAt = m.clock.Now()
	m.rows[[2]string{row.ProjectID, row.Name}] = row
	return row.CreatedAt, nil
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, project, name string) (Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[[2]string{project, name}]
	if !ok {
		return Row{}, notFound("secret " + name)
	}
	return clone(r), nil
}

// Delete implements Store.
func (m *MemoryStore) Delete(_ context.Context, project, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := [2]string{project, name}
	if _, ok := m.rows[k]; !ok {
		return notFound("secret " + name)
	}
	if refs := m.referrers[k]; len(refs) > 0 {
		return &InUseError{Name: name, Referrers: append([]Referrer(nil), refs...)}
	}
	delete(m.rows, k)
	return nil
}

// List implements Store.
func (m *MemoryStore) List(_ context.Context, project string) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Entry{}
	for k, r := range m.rows {
		if k[0] == project {
			out = append(out, Entry{Name: r.Name, CreatedAt: r.CreatedAt})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Rewrap implements Store.
func (m *MemoryStore) Rewrap(_ context.Context, fn func(Row) (Row, error)) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := make(map[[2]string]Row, len(m.rows))
	for k, r := range m.rows {
		nr, err := fn(clone(r))
		if err != nil {
			return 0, err
		}
		nr.CreatedAt = r.CreatedAt
		next[k] = nr
	}
	for k, r := range next {
		m.rows[k] = r
	}
	return len(next), nil
}
