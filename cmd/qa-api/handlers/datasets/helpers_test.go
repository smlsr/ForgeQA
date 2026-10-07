package datasets

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const (
	pathSIP     = "tests/tools/sip-header-diff/verifier.json"
	ordersTable = "orders"
)

// fixture is one API under test: the router behind the real auth chain and the
// stores and fakes the handlers use.
type fixture struct {
	h        http.Handler
	store    *fakes.ObjectStore
	scm      *fakes.Scm
	catalog  *MemCatalog
	verifier *MemVerifierStore
	usage    *MemUsage
	audit    *auth.MemoryAuditor
}

type fixtureOption func(*fixture, *Config)

func withMaxRows(n int) fixtureOption {
	return func(_ *fixture, c *Config) { c.MaxRows = func(context.Context, string) int { return n } }
}

func repoOf(scm ports.Scm) func(context.Context, string) (ports.Scm, string, error) {
	return func(context.Context, string) (ports.Scm, string, error) { return scm, "main", nil }
}

func newFixture(t *testing.T, opts ...fixtureOption) *fixture {
	t.Helper()
	f := &fixture{
		store: fakes.NewObjectStore(), scm: fakes.NewScm(), catalog: NewMemCatalog(),
		verifier: NewMemVerifierStore(), usage: NewMemUsage(), audit: &auth.MemoryAuditor{},
	}
	cfg := Config{
		ObjectStore: f.store, Catalog: f.catalog, Verifiers: f.verifier, Usage: f.usage, Auditor: f.audit,
		Repo: repoOf(f.scm),
	}
	for _, o := range opts {
		o(f, &cfg)
	}
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, f.audit))
		g.Use(auth.Require(auth.Routes, f.audit))
		g.Use(auth.Idempotency(&auth.MemoryIdempotencyStore{}))
		if err := Mount(g, cfg); err != nil {
			t.Fatal(err)
		}
	})
	f.h = r
	return f
}

func (f *fixture) do(method, target, token, body string) *httptest.ResponseRecorder {
	return f.doAs(method, target, token, authtest.ProjectHOS, body)
}

func (f *fixture) doAs(method, target, token, project, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Forge-Project", project)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body is not the expected JSON (%v): %s", err, rec.Body.String())
	}
	return v
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func readFile(t *testing.T, elem ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(elem...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// ordersBody is the POST body of AC-1: the orders-baseline schema the
// synthetic-data skill ships, seed 42, orders pinned to 200 rows.
func ordersBody(t *testing.T, seed int64, rows int) string {
	t.Helper()
	var schema map[string]any
	if err := json.Unmarshal(readFile(t, repoRoot(t), "skills", "synthetic-data", "examples", "orders-baseline.json"), &schema); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"name": "orders-baseline", "schema": schema, "seed": seed, "rows": map[string]int{ordersTable: rows}}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func readAll(t *testing.T, r io.Reader) []byte {
	t.Helper()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
