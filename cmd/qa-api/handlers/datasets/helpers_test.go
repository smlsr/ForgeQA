package datasets

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const tokensJSON = `{"tokens":[
 {"token":"tok-qa","tenantId":"t1","subject":"u-qa","roles":["qa"],"projectIds":["p-hos"]},
 {"token":"tok-approver","tenantId":"t1","subject":"u-approver","roles":["approver"],"projectIds":["p-hos"]},
 {"token":"tok-viewer","tenantId":"t1","subject":"u-viewer","roles":["viewer"],"projectIds":["p-hos"]},
 {"token":"tok-admin","tenantId":"t1","subject":"u-admin","roles":["project_admin"],"projectIds":["p-hos"]},
 {"token":"tok-loom","tenantId":"t1","subject":"u-loom","roles":["qa","approver","project_admin"],"projectIds":["p-loom"]},
 {"token":"tok-other","tenantId":"t2","subject":"u-other","roles":["qa"],"projectIds":["p-other"]}
]}`

const (
	projectHOS  = "p-hos"
	projectLoom = "p-loom"
)

// env is the handlers behind the real middleware chain of qa-api (Bearer,
// Project, Require, Idempotency) with every dependency in memory.
type env struct {
	h     http.Handler
	store *fakes.ObjectStore
	scm   *fakes.Scm
	cfg   *fakes.ConfigReader
	cat   *MemoryCatalog
	ver   *MemoryVerifierStore
	cases *MemoryCaseRefs
	aud   *auth.MemoryAuditor
}

func newEnv(t *testing.T, mutate ...func(*Deps)) *env {
	t.Helper()
	unpacker, err := auth.NewStubUnpackerFromJSON([]byte(tokensJSON))
	if err != nil {
		t.Fatal(err)
	}
	e := &env{
		store: fakes.NewObjectStore(), scm: fakes.NewScm(), cfg: fakes.NewConfigReader(),
		cat: NewMemoryCatalog(), ver: NewMemoryVerifierStore(), cases: NewMemoryCaseRefs(), aud: &auth.MemoryAuditor{},
	}
	d := Deps{Catalog: e.cat, Store: e.store, Config: e.cfg, Verifiers: e.ver, Scm: e.scm, Cases: e.cases, Audit: e.aud}
	for _, m := range mutate {
		m(&d)
	}
	dir := authtest.Directory(t)
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(unpacker))
		g.Use(auth.Project(dir, auth.Routes, e.aud))
		g.Use(auth.Require(auth.Routes, e.aud))
		g.Use(auth.Idempotency(&auth.MemoryIdempotencyStore{}))
		Mount(g, d)
	})
	e.h = r
	return e
}

// do calls the handler with the token and, when project is set, the
// X-Forge-Project header.
func (e *env) do(t *testing.T, method, target, token, project, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if project != "" {
		req.Header.Set(auth.HeaderProject, project)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body is not the expected JSON: %v\n%s", err, rec.Body.String())
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
}

func wantCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) map[string]string {
	t.Helper()
	wantStatus(t, rec, status)
	body := decode[map[string]string](t, rec)
	if body["code"] != code || body["message"] == "" {
		t.Fatalf("error body %v, want code %q with a message", body, code)
	}
	return body
}

func repoRoot(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the repository root")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}

// fixture reads a file of the examples tree, from the live examples folder or
// the frozen copy in the spec pack.
func fixture(t testing.TB, rel string) []byte {
	t.Helper()
	for _, base := range []string{"examples", filepath.Join("FORGEQA", "examples")} {
		raw, err := os.ReadFile(filepath.Join(repoRoot(t), base, rel))
		if err == nil {
			return raw
		}
	}
	t.Fatalf("fixture %s not found under examples or FORGEQA/examples", rel)
	return nil
}

// ordersSchema is the table form of examples/.forge/qa/datasets/orders-baseline.json:
// customers, orders that reference them and refunds that reference orders.
func ordersSchema() map[string]any {
	return map[string]any{
		"name": "orders-baseline",
		"tables": []any{
			map[string]any{"name": "customers", "rows": 50, "columns": []any{
				map[string]any{"name": "id", "generator": "uuid", "unique": true},
				map[string]any{"name": "name", "generator": "name"},
				map[string]any{"name": "email", "generator": "email"},
			}},
			map[string]any{"name": "orders", "rows": 200, "columns": []any{
				map[string]any{"name": "id", "generator": "uuid", "unique": true},
				map[string]any{"name": "customer_id", "generator": "ref:customers.id"},
				map[string]any{"name": "amount_usd", "generator": "money", "min": 5, "max": 2500},
				map[string]any{"name": "status", "generator": "enum", "values": []any{"paid", "refunded", "disputed"}},
			}},
			map[string]any{"name": "refunds", "rows": 30, "columns": []any{
				map[string]any{"name": "id", "generator": "uuid", "unique": true},
				map[string]any{"name": "order_id", "generator": "ref:orders.id"},
			}},
		},
	}
}

func jsonBody(t testing.TB, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func createBody(t testing.TB, seed int64, rows map[string]int) string {
	t.Helper()
	body := map[string]any{"name": "orders-baseline", "schema": ordersSchema(), "seed": seed}
	if rows != nil {
		body["rows"] = rows
	}
	return jsonBody(t, body)
}
