package main

import (
	"context"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const createTable = `CREATE TABLE IF NOT EXISTS orders (
  id TEXT PRIMARY KEY, item TEXT NOT NULL, cents BIGINT NOT NULL, total_cents BIGINT NOT NULL)`

type pgStore struct{ pool *pgxpool.Pool }

func newPGStore(ctx context.Context, url string) (*pgStore, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, createTable); err != nil {
		return nil, err
	}
	return &pgStore{pool: pool}, nil
}

func (p *pgStore) Save(ctx context.Context, o Order) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO orders (id, item, cents, total_cents) VALUES ($1,$2,$3,$4)
		ON CONFLICT (id) DO UPDATE SET item=$2, cents=$3, total_cents=$4`, o.ID, o.Item, o.Cents, o.TotalCents)
	return err
}

func (p *pgStore) Get(ctx context.Context, id string) (Order, bool, error) {
	var o Order
	err := p.pool.QueryRow(ctx, `SELECT id, item, cents, total_cents FROM orders WHERE id=$1`, id).Scan(&o.ID, &o.Item, &o.Cents, &o.TotalCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, false, nil
	}
	return o, err == nil, err
}

type memStore struct {
	mu   sync.Mutex
	rows map[string]Order
}

func newMemStore() *memStore { return &memStore{rows: map[string]Order{}} }

func (m *memStore) Save(_ context.Context, o Order) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[o.ID] = o
	return nil
}

func (m *memStore) Get(_ context.Context, id string) (Order, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.rows[id]
	return o, ok, nil
}
