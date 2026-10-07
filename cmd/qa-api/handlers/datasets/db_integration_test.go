//go:build integration

package datasets

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestDatasets_GormCatalogPagesTheProjectInNameVersionOrder(t *testing.T) {
	env := dbtest.New(t)
	cat := NewGormCatalog(env.DB)
	store := fakes.NewObjectStore()
	ctx := context.Background()
	hos, err := datasets.New(datasets.Config{ProjectID: dbtest.ProjectHOS, Store: store, Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"b-set", "a-set"} {
		s := mustSchema(t, name)
		if _, err := hos.Generate(ctx, s, 1, datasets.FormatJSON); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := hos.Regenerate(ctx, "a-set", 2); err != nil {
		t.Fatal(err)
	}

	var seen []string
	cursor := ""
	for {
		recs, next, err := cat.ListPage(ctx, dbtest.ProjectHOS, 2, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range recs {
			seen = append(seen, r.Name+"/"+string(rune('0'+r.Version)))
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if got := len(seen); got != 3 || seen[0] != "a-set/1" || seen[1] != "a-set/2" || seen[2] != "b-set/1" {
		t.Fatalf("pages gave %v", seen)
	}
	if recs, _, err := cat.ListPage(ctx, dbtest.ProjectLoom, 10, ""); err != nil || len(recs) != 0 {
		t.Fatalf("another project: %d rows, %v", len(recs), err)
	}
	if _, err := cat.Get(ctx, dbtest.ProjectLoom, "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func mustSchema(t *testing.T, name string) datasets.Schema {
	t.Helper()
	s, err := datasets.SchemaFromMap(map[string]any{"name": name, "tables": []any{
		map[string]any{"name": "t", "rows": 3, "columns": []any{map[string]any{"name": "n", "generator": "int"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifiers_GormStoreRegistersApprovesAndDeletes(t *testing.T) {
	env := dbtest.New(t)
	st := NewGormVerifierStore(env.DB)
	cases := NewGormCaseRefs(env.DB)
	ctx := context.Background()
	rec := VerifierRecord{
		ProjectID: dbtest.ProjectHOS, Name: "sip-header-diff", Path: sipPath, Fingerprint: "f1",
		Manifest: common.VerifierManifest{Name: "sip-header-diff", Command: "bun run index.ts", Fingerprint: "f1"},
	}
	v, err := st.Upsert(ctx, rec)
	if err != nil || v.ID == "" || v.Approved {
		t.Fatalf("upsert: %+v %v", v, err)
	}
	if got, err := st.Approve(ctx, dbtest.ProjectHOS, v.ID); err != nil || !got.Approved || !got.Manifest.Approved {
		t.Fatalf("approve: %+v %v", got, err)
	}
	same, err := st.Upsert(ctx, rec)
	if err != nil || same.ID != v.ID || !same.Approved {
		t.Fatalf("unchanged upsert: %+v %v", same, err)
	}
	rec.Fingerprint, rec.Manifest.Fingerprint = "f2", "f2"
	changed, err := st.Upsert(ctx, rec)
	if err != nil || changed.ID != v.ID || changed.Approved || changed.Fingerprint != "f2" {
		t.Fatalf("changed upsert: %+v %v", changed, err)
	}
	list, err := st.List(ctx, dbtest.ProjectHOS)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	if other, _ := st.List(ctx, dbtest.ProjectLoom); len(other) != 0 {
		t.Fatalf("another project lists %d", len(other))
	}
	if _, err := st.Get(ctx, dbtest.ProjectLoom, v.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("cross-project get: %v", err)
	}

	if used, err := cases.VerifierInUse(ctx, dbtest.ProjectHOS, v); err != nil || used {
		t.Fatalf("no case yet: %v %v", used, err)
	}
	env.Admin(func(tx *gorm.DB) {
		for _, q := range []string{
			"INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger) VALUES ('run-a022', 'p-hos', 'FQA-1', 1, 'server', 'running', 'api')",
			"INSERT INTO qa_run_cases (id, run_id, ac_id, skill_key, asset_id) VALUES ('case-a022', 'run-a022', 'AC-1', 'custom-verifier', 'sip-header-diff')",
		} {
			if err := tx.Exec(q).Error; err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	})
	if used, err := cases.VerifierInUse(ctx, dbtest.ProjectHOS, v); err != nil || !used {
		t.Fatalf("a run case references the verifier: %v %v", used, err)
	}

	if err := st.Delete(ctx, dbtest.ProjectLoom, v.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("cross-project delete: %v", err)
	}
	if err := st.Delete(ctx, dbtest.ProjectHOS, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Get(ctx, dbtest.ProjectHOS, v.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}
