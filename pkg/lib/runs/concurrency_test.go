//go:build integration

package runs_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// TestRuns_ConcurrentStartsOfOneTicketTakeExactlyOneLock commits real
// transactions on separate connections, which dbtest's single rolled-back
// transaction cannot, to prove the lock insert serializes pass numbering.
func TestRuns_ConcurrentStartsOfOneTicketTakeExactlyOneLock(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(), db.WithMaxConns(8))
	if err != nil {
		t.Fatalf("cannot reach postgres: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	suffix := ids.New()
	tenant, proj, ref := "t-conc-"+suffix, "p-conc-"+suffix, "CONC-1"
	g := pool.Gorm()
	for _, sql := range []string{
		"INSERT INTO qa_tenants (id, name) VALUES ('" + tenant + "', 'concurrency')",
		"INSERT INTO qa_projects (id, tenant_id, key, name) VALUES ('" + proj + "', '" + tenant + "', 'CONC" + suffix[len(suffix)-6:] + "', 'concurrency')",
		"INSERT INTO qa_tickets_local (id, project_id, temp_or_key, payload) VALUES ('tk-" + suffix + "', '" + proj + "', '" + ref + "', '{}'::jsonb)",
	} {
		if err := g.Exec(sql).Error; err != nil {
			t.Fatalf("arrange: %v", err)
		}
	}
	t.Cleanup(func() { cleanProject(t, g, tenant, proj) })

	svc, err := runs.New(runs.Config{DB: pool, Bus: bus.NewFakeBus("qa-api")})
	if err != nil {
		t.Fatal(err)
	}
	claims := common.Claims{TenantID: tenant, Subject: "u-conc", Roles: []common.Role{common.RoleQa}}

	const callers = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	var started []common.Run
	var locked int
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run, err := svc.Start(ctx, claims, proj, common.RunRequest{TicketRef: ref})
			var le *runs.LockedError
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				started = append(started, run)
			case errors.As(err, &le):
				locked++
			default:
				t.Errorf("start: %v", err)
			}
		}()
	}
	wg.Wait()

	if len(started) != 1 || locked != callers-1 {
		t.Fatalf("%d starts succeeded and %d were locked out, want 1 and %d", len(started), locked, callers-1)
	}
	if started[0].Pass != 1 {
		t.Errorf("winning pass = %d, want 1", started[0].Pass)
	}
	var rows int64
	g.Raw("SELECT count(*) FROM qa_runs WHERE project_id = ?", proj).Scan(&rows)
	if rows != 1 {
		t.Errorf("%d runs stored, want 1", rows)
	}
}

func cleanProject(t *testing.T, g *gorm.DB, tenant, proj string) {
	t.Helper()
	for _, sql := range []string{
		"DELETE FROM qa_work_queue WHERE project_id = '" + proj + "'",
		"DELETE FROM qa_locks WHERE project_id = '" + proj + "'",
		"DELETE FROM qa_runs WHERE project_id = '" + proj + "'",
		"DELETE FROM qa_audit WHERE tenant_id = '" + tenant + "'",
		"DELETE FROM qa_tickets_local WHERE project_id = '" + proj + "'",
		"DELETE FROM qa_projects WHERE id = '" + proj + "'",
		"DELETE FROM qa_tenants WHERE id = '" + tenant + "'",
	} {
		if err := g.Exec(sql).Error; err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}
}
