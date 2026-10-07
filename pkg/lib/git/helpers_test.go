package git_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/git"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
)

func ctx() context.Context { return context.Background() }

// hermetic keeps the developer's and the system's git configuration out of a test.
func hermetic(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is required to run these tests: %v", err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Fixture")
	t.Setenv("GIT_AUTHOR_EMAIL", "fixture@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Fixture")
	t.Setenv("GIT_COMMITTER_EMAIL", "fixture@example.invalid")
}

func sh(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fixtureRepo copies fixtures/qa/go-service into a new repository with one
// commit on main and returns it together with a bare clone, the remote.
func fixtureRepo(t *testing.T) (work, bare string) {
	t.Helper()
	root := t.TempDir()
	work = filepath.Join(root, "work")
	if err := fsx.CopyTree(filepath.Join("..", "..", "..", "fixtures", "qa", "go-service"), work); err != nil {
		t.Fatal(err)
	}
	sh(t, work, "init", "--quiet", "-b", "main")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "fixture")
	bare = filepath.Join(root, "remote.git")
	sh(t, root, "clone", "--quiet", "--bare", work, bare)
	return work, bare
}

func fileURL(p string) string { return "file://" + p }

// spyGit writes a git wrapper that records every invocation, runs the
// credential helper it is given the way git would, and then runs the real git.
func spyGit(t *testing.T) (bin, logPath string) {
	t.Helper()
	dir := t.TempDir()
	logPath = filepath.Join(dir, "spy.log")
	bin = filepath.Join(dir, "spygit")
	script := `#!/bin/sh
{
  printf 'ARGS:'
  for a in "$@"; do printf ' [%s]' "$a"; done
  printf '\n'
  for a in "$@"; do
    case "$a" in
      credential.helper=!*) code="${a#credential.helper=!}"; printf 'HELPER:\n'; sh -c "$code get" ;;
    esac
  done
} >> "$SPY_LOG" 2>&1
exec git "$@"
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil { //nolint:gosec // an executable test double
		t.Fatal(err)
	}
	return bin, logPath
}

func readLog(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func newClient(t *testing.T, opts ...git.Option) *git.Client {
	t.Helper()
	return git.New(opts...)
}
