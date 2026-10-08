//go:build integration

package evidence_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/evidence"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/objstore"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var bg = context.Background()

func seedRun(t *testing.T, env *dbtest.Env, id, project, ticket string, pass int) common.Run {
	t.Helper()
	env.Admin(func(tx *gorm.DB) {
		err := tx.Exec(`INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger) VALUES (?, ?, ?, ?, 'ticket', 'running', 'manual')`,
			id, project, ticket, pass).Error
		if err != nil {
			t.Fatal(err)
		}
	})
	return common.Run{ID: id, ProjectID: project, TicketRef: ticket, Pass: pass}
}

func fsStore(t *testing.T) *objstore.FS {
	t.Helper()
	s, err := objstore.NewFS(objstore.FSConfig{Root: t.TempDir(), SignKey: []byte("0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEvidence_AC1_DBIndex_saveInsertsTheRowAndTenantsAreIsolated(t *testing.T) {
	env := dbtest.New(t)
	run := seedRun(t, env, "run-ev-1", dbtest.ProjectHOS, "HOS-1", 1)
	idx := evidence.NewDBIndex(env.DB, auth.ClaimsFrom)
	store := fsStore(t)
	svc := evidence.New(store, idx)
	t1 := auth.WithClaims(bg, dbtest.Claims(dbtest.TenantOne, ""))
	t2 := auth.WithClaims(bg, dbtest.Claims(dbtest.TenantTwo, ""))

	body := strings.Repeat("junit-", 1<<18)
	ref, err := svc.Save(t1, run, "junit", "junit.xml", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if ref.Key != "qa/t1/p-hos/HOS-1/pass1/junit.xml" || ref.Bytes != int64(len(body)) || len(ref.SHA256) != 64 {
		t.Fatalf("ref = %+v", ref)
	}

	var row struct {
		RunID, Kind, ObjectKey string
		SHA256                 string `gorm:"column:sha256"`
		Bytes                  int64
		CreatedAt              time.Time
	}
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Raw("SELECT run_id, kind, object_key, sha256, bytes, created_at FROM qa_artifacts WHERE id = ?", ref.ID).Scan(&row).Error; err != nil {
			t.Fatal(err)
		}
	})
	if row.RunID != run.ID || row.Kind != "junit" || row.ObjectKey != ref.Key || row.SHA256 != ref.SHA256 || row.Bytes != ref.Bytes || time.Since(row.CreatedAt) > time.Minute {
		t.Errorf("qa_artifacts row = %+v", row)
	}

	got, err := idx.Get(t1, ref.ID)
	if err != nil || got.ProjectID != dbtest.ProjectHOS || got.Key != ref.Key {
		t.Errorf("Get as t1 = %+v, %v", got, err)
	}
	if _, err := idx.Get(t2, ref.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("another tenant read the artifact: %v", err)
	}
	if p, err := idx.RunProject(t1, run.ID); err != nil || p != dbtest.ProjectHOS {
		t.Errorf("RunProject = %q, %v", p, err)
	}
	if _, err := idx.RunProject(t2, run.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("another tenant saw the run: %v", err)
	}

	again, err := svc.Save(t1, run, "junit", "junit.xml", strings.NewReader("shorter"))
	if err != nil || again.ID != ref.ID {
		t.Fatalf("second Save = %+v, %v (want the same row)", again, err)
	}
	list, err := idx.ByRun(t1, run.ID, "")
	if err != nil || len(list) != 1 || list[0].Bytes != 7 {
		t.Errorf("ByRun = %+v, %v", list, err)
	}
	if list, _ := idx.ByRun(t1, run.ID, "video"); len(list) != 0 {
		t.Errorf("ByRun(video) = %+v", list)
	}
	if tenant, err := idx.Tenant(t1, dbtest.ProjectHOS); err != nil || tenant != "t1" {
		t.Errorf("Tenant = %q, %v", tenant, err)
	}
}

func TestEvidence_AC4_DBIndex_sweeperKeepsReferencedEvidenceAndDeletesTheRest(t *testing.T) {
	env := dbtest.New(t)
	run := seedRun(t, env, "run-ev-2", dbtest.ProjectHOS, "HOS-2", 1)
	idx := evidence.NewDBIndex(env.DB, auth.ClaimsFrom)
	store := fsStore(t)
	svc := evidence.New(store, idx)
	ctx := auth.WithClaims(bg, dbtest.Claims(dbtest.TenantOne, ""))
	old := time.Now().Add(-120 * 24 * time.Hour)
	svc.Now = func() time.Time { return old }

	save := func(name string) common.ArtifactRef {
		ref, err := svc.Save(ctx, run, "log", name, strings.NewReader("evidence "+name))
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}
	asset, retired, accepted, rejected, gone := save("asset.wav"), save("retired.wav"), save("accepted.png"), save("rejected.png"), save("plain.log")
	svc.Now = time.Now
	young := save("young.log")

	env.Admin(func(tx *gorm.DB) {
		exec := func(sql string, args ...any) {
			if err := tx.Exec(sql, args...).Error; err != nil {
				t.Fatal(err)
			}
		}
		exec(`INSERT INTO qa_test_assets (id, project_id, skill_key, path, name, fingerprint, origin, approval, object_key, kind)
		      VALUES ('a-ok', 'p-hos', 's', 'p', 'n1', 'f', 'learned', 'approved', ?, 'wav')`, asset.Key)
		exec(`INSERT INTO qa_test_assets (id, project_id, skill_key, path, name, fingerprint, origin, approval, object_key, retired, kind)
		      VALUES ('a-ret', 'p-hos', 's', 'p', 'n2', 'f', 'learned', 'approved', ?, true, 'wav')`, retired.Key)
		for _, q := range []struct{ id, state string }{{"q-acc", "accepted"}, {"q-rej", "rejected"}} {
			runID := run.ID
			if q.id == "q-rej" {
				runID = "run-ev-2b"
				exec(`INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger) VALUES (?, 'p-hos', 'HOS-2', 2, 'ticket', 'running', 'manual')`, runID)
			}
			exec(`INSERT INTO qa_manual_queue (id, project_id, run_id, state) VALUES (?, 'p-hos', ?, ?)`, q.id, runID, q.state)
			exec(`INSERT INTO qa_manual_reviews (id, queue_id, run_id, project_id, actor) VALUES (?, ?, ?, 'p-hos', 'u')`, "rv-"+q.id, q.id, runID)
		}
		exec(`INSERT INTO qa_manual_evidence (id, review_id, kind, filename, content_type, bytes, sha256, object_key, uploaded_by)
		      VALUES ('me-acc', 'rv-q-acc', 'screenshot', 'accepted.png', 'image/png', 1, 'x', ?, 'u')`, accepted.Key)
		exec(`INSERT INTO qa_manual_evidence (id, review_id, kind, filename, content_type, bytes, sha256, object_key, uploaded_by)
		      VALUES ('me-rej', 'rv-q-rej', 'screenshot', 'rejected.png', 'image/png', 1, 'x', ?, 'u')`, rejected.Key)
	})

	sw := &evidence.Sweeper{
		Store: store, Index: idx, DefaultTTLDays: 90,
		Projects: func(context.Context) ([]string, error) { return []string{dbtest.ProjectHOS}, nil },
	}
	res, err := sw.Run(bg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 3 || res.Failed != 0 {
		t.Errorf("result = %+v, want the retired, rejected and plain artifacts deleted", res)
	}
	present := func(ref common.ArtifactRef) bool {
		_, err := store.Head(bg, ref.Key)
		_, ierr := idx.Get(ctx, ref.ID)
		if (err == nil) != (ierr == nil) {
			t.Errorf("%s: object %v and row %v disagree", ref.Key, err, ierr)
		}
		return err == nil
	}
	for name, want := range map[string]bool{"asset": true, "accepted": true, "young": true, "retired": false, "rejected": false, "gone": false} {
		ref := map[string]common.ArtifactRef{"asset": asset, "accepted": accepted, "young": young, "retired": retired, "rejected": rejected, "gone": gone}[name]
		if got := present(ref); got != want {
			t.Errorf("%s kept = %v, want %v", name, got, want)
		}
	}
}

func TestEvidence_AC4_DBIndex_projectSettingsOverrideTheTTL(t *testing.T) {
	env := dbtest.New(t)
	run := seedRun(t, env, "run-ev-3", dbtest.ProjectHOS, "HOS-3", 1)
	idx := evidence.NewDBIndex(env.DB, auth.ClaimsFrom)
	ctx := auth.WithClaims(bg, dbtest.Claims(dbtest.TenantOne, ""))

	if days, ok, err := idx.ProjectTTLDays(ctx, dbtest.ProjectHOS); err != nil || ok {
		t.Fatalf("no override: %d %v %v", days, ok, err)
	}
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Exec(`UPDATE qa_projects SET settings = '{"evidence":{"ttlDays":7}}' WHERE id = 'p-hos'`).Error; err != nil {
			t.Fatal(err)
		}
	})
	if days, ok, err := idx.ProjectTTLDays(ctx, dbtest.ProjectHOS); err != nil || !ok || days != 7 {
		t.Errorf("override = %d %v %v, want 7", days, ok, err)
	}

	store := fsStore(t)
	svc := evidence.New(store, idx)
	svc.Now = func() time.Time { return time.Now().Add(-10 * 24 * time.Hour) }
	ref, err := svc.Save(ctx, run, "log", "ten-days.log", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	// A worker has no claims on its context: the sweep runs through WithSystem.
	sw := &evidence.Sweeper{Store: store, Index: idx, DefaultTTLDays: 90, Projects: func(context.Context) ([]string, error) { return []string{dbtest.ProjectHOS}, nil }}
	if res, err := sw.Run(bg); err != nil || res.Deleted != 1 {
		t.Fatalf("sweep = %+v, %v", res, err)
	}
	if _, err := store.Head(bg, ref.Key); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a 10 day old artifact survived a 7 day override: %v", err)
	}
}
