package voice_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/voice"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
)

const (
	tokQA     = "tok-t1-qa"
	tokAdmin  = "tok-t1-admin"
	tokViewer = "tok-t1-viewer"
	tokOther  = "tok-t2-qa"
	project   = "p-hos"
)

// recApprovals records what the handler asks of the approvals port.
type recApprovals struct {
	*fakes.Approvals
	mu   sync.Mutex
	reqs []common.ApprovalRequest
}

func (r *recApprovals) Request(ctx context.Context, req common.ApprovalRequest) (common.Approval, error) {
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	r.mu.Unlock()
	return r.Approvals.Request(ctx, req)
}

type promoter struct{ calls []voice.PromoteRequest }

func (p *promoter) Promote(_ context.Context, req voice.PromoteRequest) (string, error) {
	p.calls = append(p.calls, req)
	return "https://git.example.test/pr/7", nil
}

type env struct {
	t         *testing.T
	h         http.Handler
	api       *voice.API
	cfg       voice.Config
	skills    *fakes.Skills
	store     *voice.MemStore
	objects   *fakes.ObjectStore
	runs      *fakes.Runs
	approvals *recApprovals
	promoter  *promoter
	now       time.Time
}

func repoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

// seedPath is voice.yaml of the examples folder, or of the spec pack until the
// examples are seeded at the repository root.
func seedPath(t testing.TB) string {
	t.Helper()
	root := repoRoot(t)
	for _, p := range []string{"examples/.forge/qa/voice.yaml", "FORGEQA/examples/.forge/qa/voice.yaml"} {
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			return filepath.Join(root, p)
		}
	}
	t.Fatal("voice.yaml not found")
	return ""
}

func newEnv(t *testing.T, mutate ...func(*voice.Config)) *env {
	t.Helper()
	e := &env{
		t: t, skills: fakes.NewSkills(), store: voice.NewMemStore(), objects: fakes.NewObjectStore(), runs: fakes.NewRuns(),
		approvals: &recApprovals{Approvals: fakes.NewApprovals()}, promoter: &promoter{},
		now: time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC),
	}
	e.cfg = voice.Config{
		Store: e.store, Skills: e.skills,
		Compiler: compile.NewCompiler(), Synthesizer: fakes.NewSynthesizer(), Mixer: fakes.NewMixer(), Objects: e.objects,
		Runs: e.runs, Replay: fakes.NewReplay(), Results: voice.ObjectResults{Objects: e.objects},
		Approvals: e.approvals, Promoter: e.promoter,
		Catalog: func() (voice.Catalog, error) { return voice.LoadCatalogFile(seedPath(t)) },
		Now:     func() time.Time { return e.now },
	}
	for _, m := range mutate {
		m(&e.cfg)
	}
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		g.Use(auth.Require(auth.Routes, nil))
		e.api = voice.Mount(g, e.cfg)
	})
	e.h = r
	return e
}

func (e *env) enable() {
	e.skills.Enable(project, common.SkillManifest{Key: voice.SkillKey})
	e.api.InvalidateSkill(project)
}

func (e *env) do(method, path, token, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(auth.HeaderProject, project)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func fixture(t testing.TB, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func decode(t testing.TB, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("response is not JSON (%d): %s", rec.Code, rec.Body.String())
	}
}

func wantStatus(t testing.TB, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
}

func wantCode(t testing.TB, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	wantStatus(t, rec, status)
	var body struct {
		Code string `json:"code"`
	}
	decode(t, rec, &body)
	if body.Code != code {
		t.Fatalf("code %q, want %q: %s", body.Code, code, rec.Body.String())
	}
}

type page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func newRequest(t testing.TB, method, path, token string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(auth.HeaderProject, project)
	return req
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
