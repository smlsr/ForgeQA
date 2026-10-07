//go:build integration

package datasets_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func orders(t *testing.T) datasets.Schema {
	t.Helper()
	raw, err := os.ReadFile("../../../skills/synthetic-data/examples/orders-baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := datasets.ParseSchema(raw)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// scratchConn returns a connection whose search_path is a schema that exists
// only for this test, so loading tables never touches the compose schema.
func scratchConn(t *testing.T) *sql.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d, err := db.Open(ctx, dbtest.URL(), db.WithMaxConns(2))
	if err != nil {
		t.Fatalf("cannot reach postgres (make compose-up): %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	sqlDB, err := d.Gorm().DB()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var b [6]byte
	_, _ = rand.Read(b[:])
	schema := "ds_w028_" + hex.EncodeToString(b[:])
	if _, err := conn.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		_ = conn.Close()
	})
	if _, err := conn.ExecContext(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	return conn
}

func count(t *testing.T, conn *sql.Conn, query string) int {
	t.Helper()
	var n int
	if err := conn.QueryRowContext(context.Background(), query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestDatasets_AC4_loadsIntoPostgres(t *testing.T) {
	store, cat := fakes.NewObjectStore(), datasets.NewMemoryCatalog()
	e, err := datasets.New(datasets.Config{ProjectID: "p-hos", Store: store, Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	ds, err := e.Generate(context.Background(), orders(t), 42, datasets.FormatSQL)
	if err != nil {
		t.Fatal(err)
	}
	conn := scratchConn(t)
	ctx := context.Background()
	for _, f := range ds.Files {
		if _, err := conn.ExecContext(ctx, string(f.Content)); err != nil {
			t.Fatalf("loading %s into postgres: %v", f.Name, err)
		}
	}
	for table, want := range map[string]int{"customers": 50, "orders": 200, "refunds": 30} {
		if got := count(t, conn, "SELECT count(*) FROM "+table); got != want {
			t.Errorf("%s has %d rows, want %d", table, got, want)
		}
	}
	if n := count(t, conn, "SELECT count(*) FROM orders o LEFT JOIN customers c ON c.id = o.customer_id WHERE c.id IS NULL"); n != 0 {
		t.Errorf("%d orders have no customer", n)
	}
	if n := count(t, conn, "SELECT count(*) FROM refunds r LEFT JOIN orders o ON o.id = r.order_id WHERE o.id IS NULL"); n != 0 {
		t.Errorf("%d refunds have no order", n)
	}
	if n := count(t, conn, "SELECT count(*) FROM customers WHERE phone IS NULL"); n == 0 {
		t.Errorf("the nullable phone column never held NULL")
	}
	if n := count(t, conn, "SELECT count(*) FROM orders WHERE amount_usd < 5 OR amount_usd > 2500"); n != 0 {
		t.Errorf("%d orders have an amount outside the schema range", n)
	}
}

func TestDatasets_AC4_childDeclaredFirstStillLoads(t *testing.T) {
	s := datasets.Schema{Name: "shop", Tables: []datasets.Table{
		{Name: "refunds", Rows: 5, Columns: []datasets.Column{
			{Name: "id", Generator: "uuid", Unique: true},
			{Name: "order_id", Generator: "ref:orders.id"},
		}},
		{Name: "orders", Rows: 120, Columns: []datasets.Column{
			{Name: "id", Generator: "uuid", Unique: true},
			{Name: "status", Generator: "enum", Values: []any{"it's paid", "O'Brien"}},
			{Name: "note", Generator: "lorem", Nullable: true},
		}},
	}}
	store, cat := fakes.NewObjectStore(), datasets.NewMemoryCatalog()
	e, _ := datasets.New(datasets.Config{ProjectID: "p-hos", Store: store, Catalog: cat})
	ds, err := e.Generate(context.Background(), s, 1, datasets.FormatSQL)
	if err != nil {
		t.Fatal(err)
	}
	conn := scratchConn(t)
	for _, f := range ds.Files {
		if _, err := conn.ExecContext(context.Background(), string(f.Content)); err != nil {
			t.Fatalf("loading %s: %v", f.Name, err)
		}
	}
	if got := count(t, conn, "SELECT count(*) FROM orders WHERE status = 'O''Brien'"); got == 0 {
		t.Errorf("quoted enum value did not round-trip")
	}
}

func TestDatasets_catalogRowsAreScopedByProject(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	cat := datasets.NewGormCatalog(env.DB)
	store := fakes.NewObjectStore()
	e, err := datasets.New(datasets.Config{ProjectID: dbtest.ProjectHOS, Store: store, Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	v1, err := e.Generate(ctx, orders(t), 42, datasets.FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := e.Regenerate(ctx, "orders-baseline", 43)
	if err != nil || v2.Record.Version != 2 {
		t.Fatalf("Regenerate = %+v, %v", v2.Record, err)
	}
	again, err := e.Generate(ctx, orders(t), 42, datasets.FormatJSON)
	if err != nil || again.Record.ID != v1.Record.ID {
		t.Fatalf("Generate twice = %+v, %v; want the stored v1", again.Record, err)
	}
	rec, err := cat.Get(ctx, dbtest.ProjectHOS, v1.Record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Fingerprint != v1.Manifest.Fingerprint || rec.Seed != 42 || rec.RowCounts["orders"] != 200 || rec.Generator != datasets.GeneratorVersion || rec.CreatedAt.IsZero() {
		t.Errorf("row = %+v", rec)
	}
	if rec.Schema.Hash() != orders(t).Hash() {
		t.Errorf("the stored schema does not hash to the original")
	}
	if _, err := cat.Create(ctx, rec); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("duplicate (project, name, version) = %v, want ErrConflict", err)
	}
	other, _ := datasets.New(datasets.Config{ProjectID: dbtest.ProjectLoom, Store: store, Catalog: cat})
	if _, err := other.Load(ctx, v1.Record.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("another project's Load = %v, want ErrNotFound", err)
	}
}
