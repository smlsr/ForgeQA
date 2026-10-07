//go:build integration

package datasets

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

func tenantCtx(tenant string) context.Context {
	return auth.WithClaims(context.Background(), common.Claims{TenantID: tenant, Subject: "u-" + tenant})
}

func TestVerifiers_AC5_gormStoreRoundTripAndIsolation(t *testing.T) {
	env := dbtest.New(t)
	s := NewGormVerifierStore(env.DB)
	t1, t2 := tenantCtx("t1"), tenantCtx("t2")
	manifest := common.VerifierManifest{Name: "sip-header-diff", Command: "bun run index.ts", Inputs: []string{"expected"}}

	v, err := s.Upsert(t1, Verifier{ProjectID: "p-hos", Name: "sip-header-diff", Path: pathSIP, Manifest: manifest, Fingerprint: "fp-1"})
	if err != nil || v.ID == "" || v.Approved || v.Manifest.Command != "bun run index.ts" {
		t.Fatalf("Upsert: %+v, %v", v, err)
	}
	if got, err := s.Approve(t1, "p-hos", v.ID); err != nil || !got.Approved {
		t.Fatalf("Approve: %+v, %v", got, err)
	}
	same, err := s.Upsert(t1, Verifier{ProjectID: "p-hos", Name: "sip-header-diff", Path: pathSIP, Manifest: manifest, Fingerprint: "fp-1"})
	if err != nil || same.ID != v.ID || !same.Approved {
		t.Errorf("unchanged re-register: %+v, %v", same, err)
	}
	changed, err := s.Upsert(t1, Verifier{ProjectID: "p-hos", Name: "sip-header-diff", Path: pathSIP, Manifest: manifest, Fingerprint: "fp-2"})
	if err != nil || changed.ID != v.ID || changed.Approved || changed.Fingerprint != "fp-2" {
		t.Errorf("changed re-register: %+v, %v", changed, err)
	}
	if rows, err := s.List(t1, "p-hos"); err != nil || len(rows) != 1 {
		t.Errorf("List = %+v, %v", rows, err)
	}

	if _, err := s.Get(t2, "p-hos", v.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("tenant t2 Get: %v, want not found", err)
	}
	if err := s.Delete(t2, "p-hos", v.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("tenant t2 Delete: %v, want not found", err)
	}
	if _, err := s.Get(t1, "p-loom", v.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("other project Get: %v, want not found", err)
	}
	if err := s.Delete(t1, "p-hos", v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(t1, "p-hos", v.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("after Delete: %v", err)
	}
	if _, err := s.List(context.Background(), "p-hos"); err == nil {
		t.Error("a store call without claims succeeded")
	}
}

func TestVerifiers_AC5_gormUsageSeesRunCases(t *testing.T) {
	env := dbtest.New(t)
	u := NewGormUsage(env.DB)
	ctx := tenantCtx("t1")
	verifierID := ids.New()

	if used, err := u.Referenced(ctx, "p-hos", verifierID); err != nil || used {
		t.Fatalf("empty: used=%v err=%v", used, err)
	}
	runID, caseID := ids.New(), ids.New()
	skill, asset := CustomVerifierSkillKey, verifierID
	env.Admin(func(tx *gorm.DB) {
		run := models.Run{ID: runID, ProjectID: "p-hos", TicketRef: "FQA-1", Pass: 1, Mode: "server", Status: "done", Trigger: "api"}
		if err := tx.Create(&run).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Create(&models.RunCase{ID: caseID, RunID: runID, ACID: "AC-1", SkillKey: &skill, AssetID: &asset}).Error; err != nil {
			t.Fatal(err)
		}
	})
	if used, err := u.Referenced(ctx, "p-hos", verifierID); err != nil || !used {
		t.Errorf("referenced: used=%v err=%v", used, err)
	}
	if used, _ := u.Referenced(ctx, "p-loom", verifierID); used {
		t.Error("a run case of p-hos counted for p-loom")
	}
	if used, _ := u.Referenced(ctx, "p-hos", ids.New()); used {
		t.Error("another verifier id counted as referenced")
	}
}

func TestDatasets_AC5_gormCatalogListsEveryVersion(t *testing.T) {
	env := dbtest.New(t)
	store := fakes.NewObjectStore()
	cfg := Config{
		ObjectStore: store, Catalog: NewGormCatalog(env.DB), Verifiers: NewGormVerifierStore(env.DB),
		Usage: NewGormUsage(env.DB), Auditor: &auth.MemoryAuditor{},
	}
	f := &fixture{store: store, scm: fakes.NewScm(), audit: &auth.MemoryAuditor{}}
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, f.audit))
		g.Use(auth.Require(auth.Routes, f.audit))
		if err := Mount(g, cfg); err != nil {
			t.Fatal(err)
		}
	})
	f.h = r

	v1 := decode[datasetView](t, f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 200)))
	again := decode[datasetView](t, f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 200)))
	if v1.Version != 1 || again.ID != v1.ID || again.Fingerprint != v1.Fingerprint {
		t.Fatalf("idempotency on Postgres: %+v vs %+v", v1, again)
	}
	v2 := decode[datasetView](t, f.do(http.MethodPost, "/v1/datasets/"+v1.ID+"/regenerate", authtest.TokenT1QA, `{"seed":43}`))
	if v2.Version != 2 || v2.Fingerprint == v1.Fingerprint {
		t.Fatalf("regenerate on Postgres: %+v", v2)
	}
	rec := f.do(http.MethodGet, "/v1/datasets", authtest.TokenT1Viewer, "")
	list := decode[struct {
		Items []datasetView `json:"items"`
	}](t, rec)
	if rec.Code != http.StatusOK || len(list.Items) != 2 || list.Items[0].Version != 1 || list.Items[1].Version != 2 || list.Items[0].RowCounts[ordersTable] != 200 {
		t.Errorf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.doAs(http.MethodGet, "/v1/datasets/"+v1.ID, authtest.TokenT1Loom, authtest.ProjectLoom, ""); rec.Code != http.StatusNotFound {
		t.Errorf("other project GET: %d", rec.Code)
	}
}
