package git_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/git"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
)

const fixtureDir = "../../../fixtures/qa/go-service"

var bg = context.Background()

func needGit(t testing.TB) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func gitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=Dev", "GIT_AUTHOR_EMAIL=dev@example.invalid",
		"GIT_COMMITTER_NAME=Dev", "GIT_COMMITTER_EMAIL=dev@example.invalid",
	)
}

// sh runs git with a neutral identity and returns trimmed stdout.
func sh(t testing.TB, dir string, args ...string) string {
	t.Helper()
	return shIn(t, dir, "", args...)
}

func shIn(t testing.TB, dir, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, errb.String())
	}
	return strings.TrimSpace(out.String())
}

func write(t testing.TB, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// seedRepo commits the files of src (a directory) to branch main of a fresh
// repository and returns its path.
func seedRepo(t testing.TB, src string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "seed")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "init", "--quiet", "--initial-branch=main")
	if src != "" {
		if err := fsx.CopyTree(src, dir); err != nil {
			t.Fatal(err)
		}
	} else {
		write(t, filepath.Join(dir, "README.md"), "seed\n")
	}
	sh(t, dir, "add", "-A")
	sh(t, dir, "commit", "--quiet", "-m", "seed")
	return dir
}

// bareRemote clones seed into a bare repository that accepts pushes and returns its path.
func bareRemote(t testing.TB, seed string) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	sh(t, "", "clone", "--quiet", "--bare", seed, bare)
	return bare
}

func fileURL(path string) string { return "file://" + filepath.ToSlash(path) }

// spyGit is a git wrapper script that appends a line to a log for every call.
func spyGit(t testing.TB) (bin, logFile string) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	logFile = filepath.Join(dir, "calls.log")
	bin = filepath.Join(dir, "git-spy")
	script := "#!/bin/sh\necho \"$*\" >> '" + logFile + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, logFile
}

// smartHTTP serves the bare repositories under root over git's smart http
// protocol behind HTTP basic auth that wants token. seen records what the server
// observed about the credential file at the time of each authenticated request.
type smartHTTP struct {
	*httptest.Server
	mu       sync.Mutex
	credDirs []string
	modes    []os.FileMode
}

func httpBackend(t testing.TB, root, token, tempDir string) *smartHTTP {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Skip("git is not installed")
	}
	backend := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	if _, err := os.Stat(backend); err != nil {
		t.Skip("git-http-backend is not installed")
	}
	s := &smartHTTP{}
	cgiHandler := &cgi.Handler{
		Path: backend,
		Env:  []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull},
	}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pass, ok := r.BasicAuth()
		s.mu.Lock()
		defer s.mu.Unlock()
		if !ok || pass != token {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		creds, _ := filepath.Glob(filepath.Join(tempDir, "qa-git-cred-*", "credentials"))
		for _, f := range creds {
			s.credDirs = append(s.credDirs, filepath.Dir(f))
			if st, err := os.Stat(f); err == nil {
				s.modes = append(s.modes, st.Mode().Perm())
			}
		}
		cgiHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func newClient(t testing.TB, mut ...func(*git.Config)) *git.Client {
	t.Helper()
	cfg := git.Config{TempDir: t.TempDir()}
	for _, m := range mut {
		m(&cfg)
	}
	return git.New(cfg)
}

func (s *smartHTTP) sawCredentials() ([]string, []os.FileMode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.credDirs...), append([]os.FileMode(nil), s.modes...)
}
