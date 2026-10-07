package memory_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"

	memoryapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	libmemory "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
)

const (
	projHOS  = authtest.ProjectHOS
	projLoom = authtest.ProjectLoom
)

// env is the qa-api auth chain in front of the memory and scout routes, over
// the in-memory memory engine and scout store.
type env struct {
	t       *testing.T
	router  http.Handler
	engine  *libmemory.Engine
	entries *libmemory.MemStore
	runs    *memoryapi.MemScoutStore
	bus     *bus.FakeBus
	audit   *auth.MemoryAuditor
	applier *fakeApplier
	cfg     memoryapi.Config
}

// fakeApplier records the non-memory objects an apply created, once per
// (kind, body) like a unique index would.
type fakeApplier struct {
	mu    sync.Mutex
	rows  map[string]string
	calls int
	fail  error
}

func (a *fakeApplier) Apply(_ context.Context, projectID, actor string, p memoryapi.Proposal) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls++
	if a.fail != nil {
		return a.fail
	}
	if a.rows == nil {
		a.rows = map[string]string{}
	}
	a.rows[projectID+"/"+p.Kind+"/"+p.Body] = actor
	return nil
}

func (a *fakeApplier) count(kind string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for k := range a.rows {
		if strings.Contains(k, "/"+kind+"/") {
			n++
		}
	}
	return n
}

func newEnv(t *testing.T, mutate ...func(*memoryapi.Config)) *env {
	t.Helper()
	fb := bus.NewFakeBus("qa-api")
	entries := libmemory.NewMemStore()
	var seq atomic.Int64
	engine, err := libmemory.New(libmemory.Config{
		Store: entries, Bus: fb,
		NewID: func() string { return fmt.Sprintf("me-%03d", seq.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, engine: engine, entries: entries, runs: memoryapi.NewMemScoutStore(), bus: fb, audit: &auth.MemoryAuditor{}, applier: &fakeApplier{}}
	var runSeq atomic.Int64
	e.cfg = memoryapi.Config{
		Memory: engine, Entries: entries, Scout: e.runs, Bus: fb, Applier: e.applier, Auditor: e.audit,
		NewID: func() string { return fmt.Sprintf("sr-%03d", runSeq.Add(1)) },
	}
	for _, m := range mutate {
		m(&e.cfg)
	}
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, e.audit))
		g.Use(auth.Require(auth.Routes, e.audit))
		memoryapi.Mount(g, e.cfg)
	})
	e.router = r
	return e
}

type resp struct {
	*httptest.ResponseRecorder
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body.Bytes(), v); err != nil {
		t.Fatalf("response is not JSON (%d): %s", r.Code, r.Body.String())
	}
}

func (r resp) code(t *testing.T) string {
	t.Helper()
	var body struct {
		Code string `json:"code"`
	}
	r.json(t, &body)
	return body.Code
}

func (e *env) do(token, project, method, path, body string, hdr ...string) resp {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	if project != "" {
		req.Header.Set(auth.HeaderProject, project)
	}
	if body != "" && !strings.HasPrefix(body, "#") && strings.HasPrefix(strings.TrimSpace(body), "{") {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return resp{rec}
}

// seed stores a proposed entry the way a scout run or a learning hook would.
func (e *env) seed(project string, section common.MemorySection, body string) common.MemoryEntry {
	e.t.Helper()
	got, err := e.engine.Propose(context.Background(), common.MemoryEntry{
		ProjectID: project, Section: section, Body: body,
		Source: &common.MemorySource{Kind: common.MemorySourceKindScout},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

func repoFile(t *testing.T, rel string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the repository root")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
