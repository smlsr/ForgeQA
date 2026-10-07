package reports_test

import (
	"context"
	"errors"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
)

type fakeSource struct {
	ledger  []reports.LedgerRow
	monthly reports.MonthlyInputs
	merged  []reports.MergedTicket
	err     error

	gotFrom, gotTo time.Time
}

func (f *fakeSource) LedgerRows(_ context.Context, _ string, from, to time.Time) ([]reports.LedgerRow, error) {
	f.gotFrom, f.gotTo = from, to
	return f.ledger, f.err
}

func (f *fakeSource) MonthlyInputs(_ context.Context, _ string, from, to time.Time) (reports.MonthlyInputs, error) {
	f.gotFrom, f.gotTo = from, to
	return f.monthly, f.err
}

func (f *fakeSource) MergedTickets(_ context.Context, _ string, from, to time.Time) ([]reports.MergedTicket, error) {
	f.gotFrom, f.gotTo = from, to
	return f.merged, f.err
}

type memStore struct {
	mu       sync.Mutex
	renders  map[string]string
	saved    map[string][]reports.ChangelogEntry
	puts     int
	noAnchor bool
}

func newMemStore() *memStore {
	return &memStore{renders: map[string]string{}, saved: map[string][]reports.ChangelogEntry{}}
}

func (m *memStore) SaveChangelog(_ context.Context, projectID, week string, entries []reports.ChangelogEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saved[projectID+"/"+week] = append([]reports.ChangelogEntry(nil), entries...)
	return nil
}

func (m *memStore) GetRender(_ context.Context, projectID, kind, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	body, ok := m.renders[projectID+"/"+kind+"/"+key]
	return body, ok, nil
}

func (m *memStore) PutRender(_ context.Context, projectID, kind, key, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.noAnchor {
		return reports.ErrNoAnchor
	}
	m.puts++
	m.renders[projectID+"/"+kind+"/"+key] = body
	return nil
}

type fakePDF struct {
	calls int
	html  [][]byte
	err   error
}

func (f *fakePDF) HTMLToPDF(_ context.Context, html []byte) ([]byte, error) {
	f.calls++
	f.html = append(f.html, html)
	if f.err != nil {
		return nil, f.err
	}
	return []byte("%PDF-1.4 fake report"), nil
}

// genRows yields n rows of two cells on demand and counts how many it handed out.
type genRows struct {
	n, produced int
	cols        int
}

func (g *genRows) Rows(context.Context, string, reports.Table, reports.Filters) (reports.RowIterator, error) {
	return g, nil
}

func (g *genRows) Next(context.Context) ([]string, bool, error) {
	if g.produced >= g.n {
		return nil, false, nil
	}
	g.produced++
	row := make([]string, g.cols)
	for i := range row {
		row[i] = "cell"
	}
	row[0] = "id-" + itoa(g.produced)
	return row, true, nil
}

func (g *genRows) Close() error { return nil }

type failingRows struct{ err error }

func (f failingRows) Rows(context.Context, string, reports.Table, reports.Filters) (reports.RowIterator, error) {
	return nil, f.err
}

var errBoom = errors.New("boom")

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
