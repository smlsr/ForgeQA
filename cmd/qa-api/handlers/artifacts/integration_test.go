//go:build integration

package artifacts_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	artifactsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/artifacts"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/evidence"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/objstore"
)

// AC-1 end to end: compose MinIO, compose Postgres, the real auth chain.
func TestArtifacts_AC1_endToEndOnMinIOAndPostgres(t *testing.T) {
	pick := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}
	store, err := objstore.NewS3(bg, objstore.S3Config{
		Endpoint:  pick("QA_OBJSTORE_ENDPOINT", "http://localhost:9000"),
		Bucket:    pick("QA_OBJSTORE_BUCKET", "forge-qa-evidence"),
		AccessKey: pick("QA_OBJSTORE_ACCESS_KEY", "forgeqa"),
		SecretKey: pick("QA_OBJSTORE_SECRET_KEY", "forgeqa-local-only"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := objstore.Check(bg, store); err != nil {
		t.Skipf("the evidence bucket is not ready (make compose-up creates it): %v", err)
	}

	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		err := tx.Exec(`INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger) VALUES ('run-e2e', 'p-hos', 'HOS-1', 1, 'ticket', 'running', 'manual')`).Error
		if err != nil {
			t.Fatal(err)
		}
	})
	idx := evidence.NewDBIndex(env.DB, auth.ClaimsFrom)
	svc := evidence.New(store, idx)
	run := common.Run{ID: "run-e2e", ProjectID: "p-hos", TicketRef: "HOS-1", Pass: 1}

	body := bytes.Repeat([]byte("<testcase name=\"AC-1\"/>\n"), 2<<20/24)
	ref, err := svc.Save(bg, run, "junit", "junit.xml", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Delete(bg, ref.Key) })
	if ref.Key != "qa/t1/p-hos/HOS-1/pass1/junit.xml" {
		t.Fatalf("key = %q", ref.Key)
	}
	if _, err := store.Head(bg, ref.Key); err != nil {
		t.Fatalf("object %s is not in the bucket: %v", ref.Key, err)
	}

	cfg := artifactsapi.Config{Index: idx, Store: store, Directory: authtest.Directory(t)}
	aud := &auth.MemoryAuditor{}
	r := chi.NewRouter()
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(authtest.Unpacker(t)))
		v.Use(auth.Project(authtest.Directory(t), auth.Routes, aud))
		v.Use(auth.Require(auth.Routes, aud))
		artifactsapi.Mount(v, cfg)
	})
	get := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/artifacts/"+ref.ID, http.NoBody)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := get(authtest.TokenT1QA)
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	resp, err := http.Get(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, body) {
		t.Errorf("signed download = %d, %d bytes, want %d identical bytes", resp.StatusCode, len(got), len(body))
	}
	if rec := get(authtest.TokenT1Loom); rec.Code != http.StatusNotFound {
		t.Errorf("loom token: status %d, want 404", rec.Code)
	}
}
