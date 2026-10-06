package sandbox

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// fixtureRepo copies testdata/go-service into a fresh git repository on branch
// main and returns its directory. The file tests/link is a symlink to
// ../src/main.go, the way a repo can hide a write path behind a link.
func fixtureRepo(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "go-service")
	src := "testdata/go-service"
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../src/main.go", filepath.Join(dst, "tests", "link")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dst, "init", "--quiet", "--initial-branch=main")
	gitIn(t, dst, "add", "-A")
	gitIn(t, dst, "commit", "--quiet", "-m", "fixture")
	return dst
}

type logCapture struct{ buf bytes.Buffer }

func (l *logCapture) ctx(t *testing.T) context.Context {
	t.Helper()
	return log.WithCtx(context.Background(), log.New("test", "sandbox", log.WithOutput(&l.buf), log.WithLevel(zerolog.DebugLevel)))
}

func (l *logCapture) String() string { return l.buf.String() }

func startHost(t *testing.T, ctx context.Context, opts Options, spec common.SandboxSpec) *Session {
	t.Helper()
	sb, err := NewHost(opts)
	if err != nil {
		t.Fatal(err)
	}
	s, err := sb.Start(ctx, spec)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return s.(*Session)
}

func testsOnly() common.WriteScope { return common.WriteScope{Allow: []string{"tests/**"}} }

func mustRead(t *testing.T, s ports.Session, p string) string {
	t.Helper()
	b, err := s.ReadFile(context.Background(), p)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", p, err)
	}
	return string(b)
}

func TestMain(m *testing.M) {
	_ = os.Setenv("LOG_LEVEL", "fatal")
	os.Exit(m.Run())
}

func (l *logCapture) ctxFrom(t *testing.T, parent context.Context) context.Context {
	t.Helper()
	return log.WithCtx(parent, log.New("test", "sandbox", log.WithOutput(&l.buf), log.WithLevel(zerolog.DebugLevel)))
}

// closing closes every session it started when the test ends, because the
// conformance suite leaves its sessions open.
type closing struct {
	ports.Sandbox
	t *testing.T
}

func (c closing) Start(ctx context.Context, spec common.SandboxSpec) (ports.Session, error) {
	s, err := c.Sandbox.Start(ctx, spec)
	if err == nil {
		c.t.Cleanup(func() { _ = s.Close(context.Background()) })
	}
	return s, err
}
