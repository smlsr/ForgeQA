package repo

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
)

const testProject = "p-hos"

type staticResolver struct {
	repos []Binding
	err   error
}

func (s staticResolver) Repos(context.Context, string) ([]Binding, error) { return s.repos, s.err }

// localFS stands in for the local_fs connector: it answers Scm reads from a
// folder on disk and leaves every other call to an in-memory fake Scm.
type localFS struct {
	*fakes.Scm
	root string

	mu    sync.Mutex
	calls map[string]int
	refs  []string
}

func newLocalFS(root string) *localFS {
	return &localFS{Scm: fakes.NewScm(), root: root, calls: map[string]int{}}
}

func (l *localFS) note(method, ref string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls[method]++
	if ref != "" {
		l.refs = append(l.refs, ref)
	}
}

func (l *localFS) count(method string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls[method]
}

func (l *localFS) abs(p string) (string, error) {
	if _, ok := cleanPath(p); !ok {
		return "", ports.ErrInvalid
	}
	return filepath.Join(l.root, filepath.FromSlash(p)), nil
}

func (l *localFS) ListFiles(_ context.Context, ref, p string) ([]common.RepoFile, error) {
	l.note("ListFiles", ref)
	dir, err := l.abs(p)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, ports.ErrNotFound
	}
	var out []common.RepoFile
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		f := common.RepoFile{Path: filepath.ToSlash(filepath.Join(p, e.Name())), IsDir: e.IsDir()}
		if info, err := e.Info(); err == nil && !e.IsDir() {
			f.Size = info.Size()
		}
		out = append(out, f)
	}
	return out, nil
}

func (l *localFS) GetFile(_ context.Context, ref, p string) ([]byte, error) {
	l.note("GetFile", ref)
	abs, err := l.abs(p)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(abs) //nolint:gosec // test double reading its own temp folder
	if err != nil {
		return nil, ports.ErrNotFound
	}
	return b, nil
}

func (l *localFS) Blame(ctx context.Context, ref, p string) ([]common.BlameLine, error) {
	l.note("Blame", ref)
	b, err := l.GetFile(ctx, ref, p)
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

func (l *localFS) Search(_ context.Context, q string) ([]common.RepoFile, error) {
	l.note("Search", "")
	var out []common.RepoFile
	_ = filepath.WalkDir(l.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if b, rerr := os.ReadFile(p); rerr == nil && strings.Contains(string(b), q) { //nolint:gosec // test double
			rel, _ := filepath.Rel(l.root, p)
			out = append(out, common.RepoFile{Path: filepath.ToSlash(rel)})
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// richScm is a fake Scm that can also report check statuses and forge-qa comments.
type richScm struct {
	*fakes.Scm
	status   map[string]string
	comments map[string][]Comment
}

func (r *richScm) CheckStatus(_ context.Context, sha string) (string, error) {
	return r.status[sha], nil
}

func (r *richScm) ForgeQAComments(_ context.Context, prID string) ([]Comment, error) {
	return r.comments[prID], nil
}

type commit struct {
	Dir      string
	Message  string
	Trailers map[string]string
	Files    map[string]string
}

// recordingGit wraps the fake Git to keep what each commit carried, and lets a
// test plant files in the clone before the handler writes its own.
type recordingGit struct {
	*fakes.Git
	mu       sync.Mutex
	staged   map[string]string
	commits  []commit
	pushed   []string
	afterClo func(dir string)
}

func newRecordingGit() *recordingGit {
	return &recordingGit{Git: fakes.NewGit(), staged: map[string]string{}}
}

func (g *recordingGit) Clone(ctx context.Context, url, dir, ref string) error {
	if err := g.Git.Clone(ctx, url, dir, ref); err != nil {
		return err
	}
	if g.afterClo != nil {
		g.afterClo(dir)
	}
	return nil
}

func (g *recordingGit) Add(ctx context.Context, dir string, paths ...string) error {
	if err := g.Git.Add(ctx, dir, paths...); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range paths {
		b, _ := os.ReadFile(filepath.Join(dir, p)) //nolint:gosec // test double reading the handler's temp clone
		g.staged[p] = string(b)
	}
	return nil
}

func (g *recordingGit) Commit(ctx context.Context, dir, message string, trailers map[string]string) (string, error) {
	sha, err := g.Git.Commit(ctx, dir, message, trailers)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.commits = append(g.commits, commit{Dir: dir, Message: message, Trailers: trailers, Files: g.staged})
	g.staged = map[string]string{}
	return sha, nil
}

func (g *recordingGit) Push(ctx context.Context, dir, remote, branch string) error {
	if err := g.Git.Push(ctx, dir, remote, branch); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pushed = append(g.pushed, branch)
	return nil
}

// fixtureCopy copies fixtures/qa/go-service into a temp folder and adds the
// cmd/ tree the ticket describes, which the fixture does not have.
func fixtureCopy(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "go-service")
	if err := fsx.CopyTree(filepath.Join("..", "..", "..", "..", "fixtures", "qa", "go-service"), dst); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"cmd/qa-api/main.go", "cmd/qa-worker/main.go"} {
		full := filepath.Join(dst, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func withProject(project string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if project != "" {
				r = r.WithContext(auth.WithProject(r.Context(), project))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func newHandler(t *testing.T, cfg Config) *Handler {
	t.Helper()
	if cfg.Clock == nil {
		cfg.Clock = clock.NewFake(fakes.Epoch)
	}
	return New(cfg)
}

func serve(t *testing.T, h *Handler, project string) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Use(withProject(project))
	h.Mount(r)
	return r
}

func call(h http.Handler, method, target string, body any) *httptest.ResponseRecorder {
	var rd *strings.Reader
	switch b := body.(type) {
	case nil:
		rd = strings.NewReader("")
	case string:
		rd = strings.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rd = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, target, rd)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, wantStatus, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type errBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Path    string `json:"path"`
}

func writePolicy() *fakes.Policy { return fakes.NewPolicy().AllowPaths("tests/**") }
