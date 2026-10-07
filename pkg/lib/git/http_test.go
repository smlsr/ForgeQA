package git_test

import (
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/git"
)

const httpBackend = "/usr/lib/git-core/git-http-backend"

// gitServer serves root over smart HTTP and demands basic auth with token.
func gitServer(t *testing.T, root, token string) (srv *httptest.Server, authorised *atomic.Int32) {
	t.Helper()
	if _, err := os.Stat(httpBackend); err != nil {
		t.Skipf("%s is not installed", httpBackend)
	}
	authorised = &atomic.Int32{}
	backend := &cgi.Handler{
		Path: httpBackend,
		Env:  []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=forge"},
		InheritEnv: []string{
			"PATH", "HOME", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM",
		},
	}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pass, ok := r.BasicAuth()
		if !ok || pass != token {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		authorised.Add(1)
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, authorised
}

func TestGit_AC4_TokenOverHTTPNeverLandsInTheClone(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	sh(t, bare, "config", "http.receivepack", "true")
	const token = "bbpat_Tok3nValue0123456789abcdef"
	srv, authorised := gitServer(t, filepath.Dir(bare), token)
	url := srv.URL + "/" + filepath.Base(bare)
	credRoot := t.TempDir()
	dir := filepath.Join(t.TempDir(), "clone")

	g := newClient(t, git.WithToken(token), git.WithTempDir(credRoot), git.WithDepth(1))
	if err := g.Clone(ctx(), url, dir, "main"); err != nil {
		t.Fatalf("Clone over http with the token: %v", err)
	}
	if authorised.Load() == 0 {
		t.Fatal("the server never saw the token")
	}
	if left, _ := os.ReadDir(credRoot); len(left) != 0 {
		t.Errorf("credential files left behind: %v", left)
	}
	if cfg := sh(t, dir, "config", "--list"); strings.Contains(cfg, token) {
		t.Errorf("git config --list leaks the token:\n%s", cfg)
	}
	assertNoToken(t, filepath.Join(dir, ".git"), token)

	if err := g.CreateBranch(ctx(), dir, "qa/T-3/pass1"); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "t_test.go", "package x\n")
	if err := g.Add(ctx(), dir, "t_test.go"); err != nil {
		t.Fatal(err)
	}
	sha, err := g.Commit(ctx(), dir, "QA", map[string]string{git.TrailerTicket: "T-3", git.TrailerPass: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Push(ctx(), dir, "origin", "qa/T-3/pass1"); err != nil {
		t.Fatalf("Push over http: %v", err)
	}
	if got := sh(t, bare, "rev-parse", "qa/T-3/pass1"); got != sha {
		t.Errorf("remote branch at %s, want %s", got, sha)
	}
	if left, _ := os.ReadDir(credRoot); len(left) != 0 {
		t.Errorf("credential files left behind after Push: %v", left)
	}

	bad := newClient(t, git.WithToken("wrong-token-value"), git.WithTempDir(credRoot))
	err = bad.Clone(ctx(), url, filepath.Join(t.TempDir(), "bad"), "main")
	if err == nil {
		t.Fatal("Clone with a wrong token succeeded")
	}
	if strings.Contains(err.Error(), "wrong-token-value") {
		t.Errorf("error carries the token: %v", err)
	}
	if left, _ := os.ReadDir(credRoot); len(left) != 0 {
		t.Errorf("credential files left behind after a failed Clone: %v", left)
	}
}
