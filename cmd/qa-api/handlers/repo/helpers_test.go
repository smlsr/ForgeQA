package repo

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const testProject = "p-hos"

// dirScm is a ports.Scm over a folder, which is what the local_fs connector is.
// Branches, pull requests and statuses come from the in-memory fake.
type dirScm struct {
	*fakes.Scm
	root string
}

func (d *dirScm) abs(p string) string { return filepath.Join(d.root, filepath.FromSlash(p)) }

func (d *dirScm) ListFiles(_ context.Context, _, p string) ([]common.RepoFile, error) {
	entries, err := os.ReadDir(d.abs(p))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ports.ErrNotFound, p)
	}
	var out []common.RepoFile
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		rf := common.RepoFile{Path: filepath.ToSlash(filepath.Join(p, e.Name())), IsDir: e.IsDir()}
		if info, err := e.Info(); err == nil && !e.IsDir() {
			rf.Size = info.Size()
		}
		out = append(out, rf)
	}
	return out, nil
}

func (d *dirScm) GetFile(_ context.Context, _, p string) ([]byte, error) {
	b, err := os.ReadFile(d.abs(p))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ports.ErrNotFound, p)
	}
	return b, nil
}

func (d *dirScm) Blame(ctx context.Context, ref, p string) ([]common.BlameLine, error) {
	b, err := d.GetFile(ctx, ref, p)
	if err != nil {
		return nil, err
	}
	n := strings.Count(string(b), "\n")
	out := make([]common.BlameLine, n)
	for i := range out {
		out[i] = common.BlameLine{Line: i + 1, Author: "local", Commit: "0000000"}
	}
	return out, nil
}

func (d *dirScm) Search(_ context.Context, q string) ([]common.RepoFile, error) {
	var out []common.RepoFile
	_ = filepath.WalkDir(d.root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		if b, rerr := os.ReadFile(p); rerr == nil && strings.Contains(string(b), q) {
			rel, _ := filepath.Rel(d.root, p)
			out = append(out, common.RepoFile{Path: filepath.ToSlash(rel), Size: int64(len(b))})
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// fixture writes the files into a new folder and returns it.
func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, c := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// goServiceFixture mirrors fixtures/qa/go-service, with the cmd/ folders the
// AC-1 scenario lists.
func goServiceFixture(t *testing.T) string {
	return fixture(t, map[string]string{
		"go.mod":             "module example.test/svc\n\ngo 1.23\n",
		"README.md":          "# svc\n",
		"cmd/api/main.go":    "package main\n\nfunc main() {}\n",
		"cmd/worker/main.go": "package main\n\nfunc main() {}\n",
		"pkg/orders/orders.go": "package orders\n\n" +
			"func Total() int { return 1 }\n",
	})
}

// recordingWriter commits into the fake Scm and remembers every commit.
type recordingWriter struct {
	scm     *fakes.Scm
	mu      sync.Mutex
	commits []commit
	err     error
}

type commit struct {
	Branch   string
	Files    []File
	Message  string
	Trailers map[string]string
}

func (w *recordingWriter) Commit(_ context.Context, branch string, files []File, message string, trailers map[string]string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return "", w.err
	}
	for _, f := range files {
		w.scm.SetFile(branch, f.Path, []byte(f.Content))
	}
	w.commits = append(w.commits, commit{Branch: branch, Files: files, Message: message, Trailers: trailers})
	return fmt.Sprintf("sha%04d", len(w.commits)), nil
}

func (w *recordingWriter) all() []commit {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]commit(nil), w.commits...)
}

// staticMeta serves check statuses from the fake Scm and canned comments.
type staticMeta struct {
	scm      *fakes.Scm
	comments map[string][]PRComment
}

func (m staticMeta) CheckStatus(_ context.Context, sha string) (string, error) {
	state := ""
	for _, s := range m.scm.Statuses() {
		if s.SHA == sha && s.Name == "forge-qa" {
			state = s.State
		}
	}
	return state, nil
}

func (m staticMeta) Comments(_ context.Context, id string) ([]PRComment, error) {
	return m.comments[id], nil
}

// mapResolver resolves repositories by name; the first one is the default.
type mapResolver struct {
	order []string
	repos map[string]Repo
}

func newResolver(repos ...Repo) mapResolver {
	r := mapResolver{repos: map[string]Repo{}}
	for _, repo := range repos {
		r.order = append(r.order, repo.Name)
		r.repos[repo.Name] = repo
	}
	return r
}

func (m mapResolver) Resolve(_ context.Context, project, name string) (Repo, error) {
	if project != testProject {
		return Repo{}, fmt.Errorf("%w: project %s", ports.ErrNotFound, project)
	}
	if name == "" && len(m.order) > 0 {
		name = m.order[0]
	}
	r, ok := m.repos[name]
	if !ok {
		return Repo{}, fmt.Errorf("%w: repo %s", ports.ErrNotFound, name)
	}
	return r, nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// env is one mounted handler plus the fakes behind it.
type env struct {
	t      *testing.T
	h      http.Handler
	scm    *fakes.Scm
	dir    *dirScm
	writer *recordingWriter
	clock  *clock
	repo   Repo
}

type option func(*env)

func withRepo(f func(*Repo)) option { return func(e *env) { f(&e.repo) } }

// newEnv serves root as repository "svc" with the default test policy: tests
// folders and *_test.go files are writable, everything else is not.
func newEnv(t *testing.T, root string, opts ...option) *env {
	t.Helper()
	scm := fakes.NewScm()
	e := &env{t: t, scm: scm, clock: &clock{t: time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)}}
	e.dir = &dirScm{Scm: scm, root: root}
	e.writer = &recordingWriter{scm: scm}
	e.repo = Repo{
		Name:          "svc",
		DefaultBranch: "main",
		Scm:           e.dir,
		Policy:        fakes.NewPolicy().AllowPaths("tests/**", "**/*_test.go"),
		Writer:        e.writer,
		Meta:          staticMeta{scm: scm},
	}
	for _, o := range opts {
		o(e)
	}
	e.mount(newResolver(e.repo))
	return e
}

func (e *env) mount(res Resolver) {
	r := chi.NewRouter()
	n := 0
	Mount(r, Config{
		Repos:   res,
		Claims:  func(context.Context) (common.Claims, bool) { return common.Claims{TenantID: "t1", Subject: "u1"}, true },
		Project: func(context.Context) string { return testProject },
		NewID:   func() string { n++; return fmt.Sprintf("01TESTULID%016d", n) },
		Now:     e.clock.now,
	})
	e.h = r
}

func (e *env) do(method, target, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) get(target string) *httptest.ResponseRecorder { return e.do(http.MethodGet, target, "") }

func (e *env) post(target string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.do(http.MethodPost, target, string(b))
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, wantStatus, rec.Body)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

type apiError struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Path    string   `json:"path"`
	Reasons []string `json:"reasons"`
}

func mountOnly(cfg Config) http.Handler {
	r := chi.NewRouter()
	Mount(r, cfg)
	return r
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
