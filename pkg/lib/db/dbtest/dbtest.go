// Package dbtest opens the compose Postgres for tests. New starts a transaction
// that is rolled back when the test ends, seeds the synthetic tenants and
// projects of fixtures/data/seed-projects.json, then drops to the unprivileged
// forgeqa_app role so the row level security policies apply exactly as they do
// in production. Nothing a test writes survives it.
//
// The database must have db/migrations applied through 005_rls.sql
// (make schema); New fails the test with that hint otherwise. DATABASE_URL names
// the database and must belong to a superuser that may SET ROLE forgeqa_app;
// the default is the compose database.
package dbtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// DefaultURL is the compose database.
const DefaultURL = "postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable"

// AppRole is the role tests run as; the application connects as it too.
const AppRole = "forgeqa_app"

// Ids of the seeded fixtures (fixtures/data/seed-projects.json).
const (
	TenantOne    = "t1"
	TenantTwo    = "t2"
	ProjectHOS   = "p-hos"
	ProjectLoom  = "p-loom"
	ProjectOther = "p-other"
)

const connectTimeout = 10 * time.Second

var (
	poolMu sync.Mutex
	pools  = map[string]*db.DB{}
)

// Env is one test's view of the database.
type Env struct {
	*db.DB
	t     testing.TB
	admin *gorm.DB
}

// URL returns the database URL tests use.
func URL() string {
	if u := os.Getenv(db.EnvDatabaseURL); u != "" {
		return u
	}
	return DefaultURL
}

func pool(t testing.TB, url string) *db.DB {
	poolMu.Lock()
	defer poolMu.Unlock()
	if d, ok := pools[url]; ok {
		return d
	}
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()
	d, err := db.Open(ctx, url, db.WithMaxConns(4))
	if err != nil {
		t.Fatalf("dbtest: cannot reach postgres (start it with make compose-up and apply the schema with make schema): %v", err)
	}
	pools[url] = d
	return d
}

// New opens a transaction, seeds the fixtures as the table owner and switches to
// forgeqa_app. The returned Env wraps that transaction: WithTenant and
// WithSystem run as savepoints inside it and everything rolls back in Cleanup.
func New(t testing.TB) *Env {
	t.Helper()
	tx := pool(t, URL()).Gorm().Begin()
	if tx.Error != nil {
		t.Fatalf("dbtest: begin: %v", tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })

	var policies int64
	if err := tx.Raw("SELECT count(*) FROM pg_policies WHERE tablename = 'qa_projects' AND schemaname = current_schema()").Scan(&policies).Error; err != nil {
		t.Fatalf("dbtest: %v", err)
	}
	if policies == 0 {
		t.Fatalf("dbtest: qa_projects has no row level security policy: apply db/migrations through 005_rls.sql with make schema")
	}

	if err := seed(tx); err != nil {
		t.Fatalf("dbtest: seed: %v", err)
	}
	if err := tx.Exec("SET LOCAL ROLE " + AppRole).Error; err != nil {
		t.Fatalf("dbtest: SET ROLE %s (run make schema so 005_rls.sql creates it; DATABASE_URL must be a superuser): %v", AppRole, err)
	}
	return &Env{DB: db.FromGorm(tx), t: t, admin: tx}
}

// Admin runs fn as the table owner, which row level security does not filter,
// for arranging rows a test needs that no tenant could create. It restores the
// application role before it returns.
func (e *Env) Admin(fn func(tx *gorm.DB)) {
	e.t.Helper()
	if err := e.admin.Exec("RESET ROLE").Error; err != nil {
		e.t.Fatalf("dbtest: reset role: %v", err)
	}
	defer func() {
		if err := e.admin.Exec("SET LOCAL ROLE " + AppRole).Error; err != nil {
			e.t.Fatalf("dbtest: set role: %v", err)
		}
	}()
	fn(e.admin)
}

// Claims returns claims for a tenant and an optional sub-tenant.
func Claims(tenantID, subTenantID string) common.Claims {
	return common.Claims{TenantID: tenantID, SubTenantID: subTenantID, Subject: "u-dbtest"}
}

type seedFile struct {
	Tenants []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"tenants"`
	Projects []struct {
		ID       string `json:"id"`
		TenantID string `json:"tenantId"`
		Key      string `json:"key"`
		Name     string `json:"name"`
		Archived bool   `json:"archived"`
	} `json:"projects"`
}

func seed(tx *gorm.DB) error {
	path, err := seedPath()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var f seedFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	upsert := clause.OnConflict{UpdateAll: true}
	for _, tn := range f.Tenants {
		if err := tx.Clauses(upsert).Create(&models.Tenant{ID: tn.ID, Name: tn.Name}).Error; err != nil {
			return err
		}
	}
	for _, p := range f.Projects {
		row := models.Project{ID: p.ID, TenantID: p.TenantID, Key: p.Key, Name: p.Name, Archived: p.Archived}
		if err := tx.Clauses(upsert).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedPath finds fixtures/data/seed-projects.json from the repository root, with
// the copy in the spec pack as the fallback.
func seedPath() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("cannot locate the repository root")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
	for _, rel := range []string{"fixtures/data/seed-projects.json", "FORGEQA/spec/fixtures/seed-projects.json"} {
		p := filepath.Join(root, rel)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("seed-projects.json not found under fixtures/data or FORGEQA/spec/fixtures")
}
