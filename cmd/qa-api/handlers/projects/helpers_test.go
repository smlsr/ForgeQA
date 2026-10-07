package projects_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/projects"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Tokens beyond tokens.json: the fixture has no platform_admin and no project_admin.
const (
	tokPlatform     = "tok-platform"
	tokT1ProjectAdm = "tok-t1-padmin"
)

// tokenUnpacker serves the fixture tokens and the two extra ones above.
type tokenUnpacker struct{ base auth.Unpacker }

func (u tokenUnpacker) UnpackToken(token string) (common.Claims, error) {
	switch token {
	case tokPlatform:
		return common.Claims{TenantID: "t1", Subject: "u-platform", Roles: []common.Role{common.RolePlatformAdmin}}, nil
	case tokT1ProjectAdm:
		return common.Claims{TenantID: "t1", Subject: "u-padmin", Roles: []common.Role{common.RoleProjectAdmin}, ProjectIDs: []string{"p-hos"}}, nil
	}
	return u.base.UnpackToken(token)
}

// rig is the real middleware chain over the projects routes and a memory store.
type rig struct {
	h     http.Handler
	store *lib.MemoryStore
	svc   *lib.Service
	deny  *auth.MemoryAuditor
}

func newRig(t *testing.T) *rig {
	t.Helper()
	store := lib.NewMemoryStore()
	if err := store.LoadSeed(authtest.SeedFile(t)); err != nil {
		t.Fatal(err)
	}
	svc := lib.NewService(store)
	g := &rig{store: store, svc: svc, deny: &auth.MemoryAuditor{}}
	g.h = chain(authtest.Unpacker(t), store, g.deny, &auth.MemoryIdempotencyStore{}, svc)
	return g
}

// chain mirrors the /v1 group of cmd/qa-api/router.go.
func chain(base auth.Unpacker, dir auth.Directory, aud auth.Auditor, idem auth.IdempotencyStore, svc *lib.Service) http.Handler {
	r := chi.NewRouter()
	r.Use(log.RequestLogger(log.New("qa-api", "test", log.WithOutput(io.Discard), log.WithLevel(zerolog.DebugLevel))))
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(tokenUnpacker{base}))
		g.Use(auth.Project(dir, auth.Routes, aud))
		g.Use(auth.Require(auth.Routes, aud))
		g.Use(auth.Idempotency(idem))
		projects.Mount(g, projects.Config{Service: svc})
	})
	return r
}

type reply struct {
	*httptest.ResponseRecorder
}

func (g *rig) do(method, target, token, body string, hdr ...string) reply {
	return serve(g.h, method, target, token, body, hdr...)
}

func serve(h http.Handler, method, target, token, body string, hdr ...string) reply {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return reply{rec}
}

func (r reply) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q is not a JSON object: %v", r.Body.String(), err)
	}
	return m
}

func (r reply) want(t *testing.T, status int, code string) map[string]any {
	t.Helper()
	if r.Code != status {
		t.Fatalf("status = %d, want %d; body %s", r.Code, status, r.Body.String())
	}
	m := r.json(t)
	if code != "" && m["code"] != code {
		t.Fatalf("code = %v, want %s; body %s", m["code"], code, r.Body.String())
	}
	return m
}

func (r reply) items(t *testing.T) []map[string]any {
	t.Helper()
	if r.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", r.Code, r.Body.String())
	}
	raw, _ := r.json(t)["items"].([]any)
	out := make([]map[string]any, len(raw))
	for i, v := range raw {
		out[i], _ = v.(map[string]any)
	}
	return out
}

func ids(items []map[string]any, field string) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i], _ = it[field].(string)
	}
	return out
}

// authedCtx returns a context carrying the claims of token, as Bearer would store them.
func authedCtx(t *testing.T, g *rig, token string) context.Context {
	t.Helper()
	claims, err := tokenUnpacker{authtest.Unpacker(t)}.UnpackToken(token)
	if err != nil {
		t.Fatal(err)
	}
	return auth.WithClaims(context.Background(), claims)
}

func assertCode(t *testing.T, err error, status int, code string) {
	t.Helper()
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != status || he.Code != code {
		t.Fatalf("error = %v, want %d %s", err, status, code)
	}
}
