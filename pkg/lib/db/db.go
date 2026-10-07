package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Environment variable names read by Open.
const (
	EnvDatabaseURL = "DATABASE_URL"
	EnvMaxConns    = "QA_DB_MAX_CONNS"
)

// DefaultMaxConns is the pool size when QA_DB_MAX_CONNS is unset.
const DefaultMaxConns = 10

const connMaxLifetime = 30 * time.Minute

// ErrInvalidMaxConns is returned when QA_DB_MAX_CONNS is not a positive integer.
var ErrInvalidMaxConns = errors.New("db: QA_DB_MAX_CONNS must be a positive integer")

// DB is a pooled connection to the FORGE-QA database.
type DB struct {
	g   *gorm.DB
	sql *sql.DB
}

type options struct {
	getenv   func(string) string
	maxConns int
}

// Option customises Open.
type Option func(*options)

// WithGetenv reads QA_DB_MAX_CONNS from f instead of the process environment.
func WithGetenv(f func(string) string) Option { return func(o *options) { o.getenv = f } }

// WithMaxConns sets the pool size and ignores QA_DB_MAX_CONNS.
func WithMaxConns(n int) Option { return func(o *options) { o.maxConns = n } }

// Open connects to url with the pgx driver and returns a pooled handle. The pool
// holds at most QA_DB_MAX_CONNS connections (default 10). GORM runs without its
// implicit per-write transaction, because WithTenant owns the transaction, and
// caches prepared statements. SQL is logged at debug level through the logger on
// ctx with placeholders instead of values (see gormLogger). Open pings the database and fails if
// it does not answer.
func Open(ctx context.Context, url string, opts ...Option) (*DB, error) {
	o := options{getenv: os.Getenv}
	for _, opt := range opts {
		opt(&o)
	}
	maxConns := o.maxConns
	if maxConns == 0 {
		var err error
		if maxConns, err = parseMaxConns(o.getenv(EnvMaxConns)); err != nil {
			return nil, err
		}
	}
	if maxConns < 1 {
		return nil, ErrInvalidMaxConns
	}

	g, err := gorm.Open(postgres.Open(url), &gorm.Config{
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
		Logger:                 newGormLogger(),
		NowFunc:                func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("db: open: %w", redactURL(err, url))
	}
	sqlDB, err := g.DB()
	if err != nil {
		return nil, fmt.Errorf("db: pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(maxConns)
	sqlDB.SetMaxIdleConns(maxConns)
	sqlDB.SetConnMaxLifetime(connMaxLifetime)

	d := &DB{g: g, sql: sqlDB}
	if err := d.Ping(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: ping: %w", redactURL(err, url))
	}
	return d, nil
}

// FromGorm wraps an existing GORM handle, for example a transaction a test
// opened. Close on the result does nothing.
func FromGorm(g *gorm.DB) *DB { return &DB{g: g} }

func parseMaxConns(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultMaxConns, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, ErrInvalidMaxConns
	}
	return n, nil
}

// redactURL removes the connection string from an error: it carries the password.
func redactURL(err error, url string) error {
	if err == nil || url == "" {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), url, "<database url>"))
}

// Gorm returns the underlying handle. Queries run on it directly carry no tenant
// and therefore see no rows as the application role; use WithTenant or WithSystem.
func (d *DB) Gorm() *gorm.DB { return d.g }

// Ping reports whether the database answers. Its signature matches the readiness
// registry of cmd/qa-api, which registers it as the "db" check.
func (d *DB) Ping(ctx context.Context) error {
	if d.sql != nil {
		return d.sql.PingContext(ctx)
	}
	return d.g.WithContext(ctx).Exec("SELECT 1").Error
}

// Close releases the pool. It does nothing for a handle made by FromGorm.
func (d *DB) Close() error {
	if d.sql == nil {
		return nil
	}
	return d.sql.Close()
}
