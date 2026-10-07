package auth_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// testRules cover the shapes of /v1 route the chain has to handle.
var testRules = auth.Rules{
	{Method: "GET", Pattern: "/v1/ping", Roles: auth.RolesRead},
	{Method: "GET", Pattern: "/v1/projects/{projectId}/runs", Roles: auth.RolesRead, Project: true},
	{Method: "POST", Pattern: "/v1/runs", Roles: []common.Role{common.RoleQa, common.RoleApprover}, Project: true},
	{Method: "POST", Pattern: "/v1/projects", Roles: auth.RolesTenantAdmin},
}

// rig is a router with the full chain and handlers that count their calls.
type rig struct {
	h       http.Handler
	audit   *auth.MemoryAuditor
	logs    *bytes.Buffer
	creates atomic.Int32
}

type rigOption func(*rigConfig)

type rigConfig struct {
	rules auth.Rules
	rps   float64
	store auth.IdempotencyStore
	dir   auth.Directory
	// unpacker replaces the fixture token table.
	unpacker auth.Unpacker
}

func newRig(t *testing.T, opts ...rigOption) *rig {
	t.Helper()
	cfg := rigConfig{rules: testRules, store: &auth.MemoryIdempotencyStore{}, dir: authtest.Directory(t)}
	for _, o := range opts {
		o(&cfg)
	}
	if cfg.unpacker == nil {
		cfg.unpacker = authtest.Unpacker(t)
	}
	g := &rig{audit: &auth.MemoryAuditor{}, logs: &bytes.Buffer{}}
	logger := log.New("qa-api", "http", log.WithOutput(g.logs), log.WithLevel(zerolog.DebugLevel))

	r := chi.NewRouter()
	r.Use(log.RequestLogger(logger))
	r.Use(httpx.Recoverer)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_ = httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(cfg.unpacker))
		v.Use(auth.RateLimit(cfg.rps))
		v.Use(auth.Project(cfg.dir, cfg.rules, g.audit))
		v.Use(auth.Require(cfg.rules, g.audit))
		v.Use(auth.Idempotency(cfg.store))
		v.Get("/v1/ping", g.whoami)
		v.Get("/v1/projects/{projectId}/runs", g.whoami)
		v.Post("/v1/runs", g.create)
		v.Post("/v1/projects", g.create)
		v.Get("/v1/unlisted", g.whoami)
	})
	g.h = r
	return g
}

// whoami returns the claims and the project the middleware stored.
func (g *rig) whoami(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFrom(r.Context())
	_ = httpx.WriteJSON(w, http.StatusOK, map[string]any{"claims": claims, "project": auth.ProjectFrom(r.Context())})
}

// create answers 201 with a serial number so a replay is distinguishable from a second run.
func (g *rig) create(w http.ResponseWriter, r *http.Request) {
	n := g.creates.Add(1)
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Location", "/v1/things/"+string(rune('a'+n)))
	_ = httpx.WriteJSON(w, http.StatusCreated, map[string]any{"n": n, "echo": string(body)})
}

type reqOpt func(*http.Request)

func bearer(token string) reqOpt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func header(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }

func (g *rig) do(method, target, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	return rec
}

func errBody(t *testing.T, rec *httptest.ResponseRecorder) (code, message string) {
	t.Helper()
	var b map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("body %q is not a JSON error: %v", rec.Body.String(), err)
	}
	if len(b) != 2 {
		t.Fatalf("error body has keys %v, want exactly code and message", b)
	}
	return b["code"], b["message"]
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) string {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d (%s), want %d", rec.Code, rec.Body.String(), status)
	}
	got, msg := errBody(t, rec)
	if got != code {
		t.Fatalf("code = %q, want %q", got, code)
	}
	if msg == "" {
		t.Fatal("error message is empty")
	}
	return msg
}
