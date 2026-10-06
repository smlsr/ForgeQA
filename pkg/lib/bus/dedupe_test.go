package bus

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

type rowsAffected int64

func (r rowsAffected) LastInsertId() (int64, error) { return 0, errors.New("unsupported") }
func (r rowsAffected) RowsAffected() (int64, error) { return int64(r), nil }

type badResult struct{}

func (badResult) LastInsertId() (int64, error) { return 0, nil }
func (badResult) RowsAffected() (int64, error) { return 0, errors.New("no count") }

type dedupeRow struct {
	consumer string
	seenAt   time.Time
}

// fakeTable plays qa_bus_dedupe: event_id is the primary key and the claim
// statement does nothing on a conflict.
type fakeTable struct {
	rows    map[string]dedupeRow
	err     error
	badRows bool
}

func newFakeTable() *fakeTable { return &fakeTable{rows: map[string]dedupeRow{}} }

func (f *fakeTable) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.badRows {
		return badResult{}, nil
	}
	switch query {
	case sqlClaim:
		id := args[0].(string)
		if _, dup := f.rows[id]; dup {
			return rowsAffected(0), nil
		}
		f.rows[id] = dedupeRow{consumer: args[1].(string), seenAt: args[2].(time.Time)}
		return rowsAffected(1), nil
	case sqlRelease:
		_, had := f.rows[args[0].(string)]
		delete(f.rows, args[0].(string))
		if had {
			return rowsAffected(1), nil
		}
		return rowsAffected(0), nil
	case sqlSweep:
		var n int64
		for id, r := range f.rows {
			if r.seenAt.Before(args[0].(time.Time)) {
				delete(f.rows, id)
				n++
			}
		}
		return rowsAffected(n), nil
	}
	return nil, errors.New("unexpected query: " + query)
}

func TestBus_AC4_SQLDedupeStoresOneRowPerConsumerAndEvent(t *testing.T) {
	table := newFakeTable()
	clk := clock.NewFake(fakeEpoch)
	store := NewSQLDedupe(table, clk)
	ctx := context.Background()

	if first, err := store.Claim(ctx, "qa-worker", "01E"); err != nil || !first {
		t.Fatalf("first claim = %v, %v", first, err)
	}
	if first, err := store.Claim(ctx, "qa-worker", "01E"); err != nil || first {
		t.Fatalf("second claim = %v, %v; want not first", first, err)
	}
	if len(table.rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(table.rows))
	}
	row, ok := table.rows["qa-worker:01E"]
	if !ok || row.consumer != "qa-worker" || !row.seenAt.Equal(fakeEpoch) {
		t.Fatalf("row = %+v (%v); event_id must be consumer:id", row, ok)
	}
	if first, _ := store.Claim(ctx, "qa-api", "01E"); !first {
		t.Fatal("another consumer of the same event must get its own row")
	}
	if len(table.rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(table.rows))
	}
}

func TestBus_SQLDedupeReleaseAndSweep(t *testing.T) {
	table := newFakeTable()
	clk := clock.NewFake(fakeEpoch)
	store := NewSQLDedupe(table, clk)
	ctx := context.Background()
	_, _ = store.Claim(ctx, "qa-worker", "old")
	clk.Advance(48 * time.Hour)
	_, _ = store.Claim(ctx, "qa-worker", "new")

	if err := store.Release(ctx, "qa-worker", "new"); err != nil {
		t.Fatal(err)
	}
	if first, _ := store.Claim(ctx, "qa-worker", "new"); !first {
		t.Fatal("released pair must be claimable again")
	}
	n, err := store.Sweep(ctx, fakeEpoch.Add(24*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("Sweep = %d, %v; want 1", n, err)
	}
	if _, ok := table.rows["qa-worker:old"]; ok {
		t.Fatal("old row survived the sweep")
	}
}

func TestBus_SQLDedupeErrors(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("connection refused")

	store := NewSQLDedupe(&fakeTable{rows: map[string]dedupeRow{}, err: boom}, nil)
	if _, err := store.Claim(ctx, "c", "e"); !errors.Is(err, boom) || !strings.Contains(err.Error(), "claim") {
		t.Errorf("Claim err = %v", err)
	}
	if err := store.Release(ctx, "c", "e"); !errors.Is(err, boom) {
		t.Errorf("Release err = %v", err)
	}
	if _, err := store.Sweep(ctx, time.Now()); !errors.Is(err, boom) {
		t.Errorf("Sweep err = %v", err)
	}

	store = NewSQLDedupe(&fakeTable{rows: map[string]dedupeRow{}, badRows: true}, nil)
	if _, err := store.Claim(ctx, "c", "e"); err == nil {
		t.Error("Claim ignored a RowsAffected error")
	}
	if _, err := store.Sweep(ctx, time.Now()); err == nil {
		t.Error("Sweep ignored a RowsAffected error")
	}
}

func TestBus_SubscriberRunsOverSQLDedupe(t *testing.T) {
	table := newFakeTable()
	h := newSubHarness()
	sub := NewSubscriber("qa-worker", NewSQLDedupe(table, h.clk), WithSubscriberMetrics(h.metrics), WithSubscriberClock(h.clk))
	var calls int
	_ = sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error { calls++; return nil })
	evt := testEvent("01SQL")
	sub.Deliver(context.Background(), evt)
	sub.Deliver(context.Background(), evt)
	if calls != 1 || len(table.rows) != 1 {
		t.Fatalf("handler ran %d times over %d rows, want 1 and 1", calls, len(table.rows))
	}
	if got := h.metrics.Value(MetricDedupeHits, "type", TypeRunStarted); got != 1 {
		t.Errorf("dedupe hits = %d", got)
	}
}

func TestBus_MemoryDedupeReleaseAndSweep(t *testing.T) {
	m := NewMemoryDedupe(nil)
	ctx := context.Background()
	_, _ = m.Claim(ctx, "c", "a")
	if err := m.Release(ctx, "c", "a"); err != nil || m.Rows() != 0 {
		t.Fatalf("Release left %d rows (%v)", m.Rows(), err)
	}
	_, _ = m.Claim(ctx, "c", "b")
	if n, _ := m.Sweep(ctx, time.Now().Add(time.Hour)); n != 1 || m.Rows() != 0 {
		t.Fatalf("Sweep removed %d, %d left", n, m.Rows())
	}
}
