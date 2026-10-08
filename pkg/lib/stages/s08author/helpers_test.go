package s08author

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/harness"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
)

const fixtureDir = "../../../../fixtures/qa/go-service"

func gitEnv() []string {
	return append(os.Environ(),
		"GIT_AUTHOR_NAME=qa", "GIT_AUTHOR_EMAIL=qa@example.invalid",
		"GIT_COMMITTER_NAME=qa", "GIT_COMMITTER_EMAIL=qa@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
}

func git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	out, err := gitRun(context.Background(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func gitRun(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

// gitCLI is ports.Git over the git binary: the stand-in for the C-006 git
// library, enough for the worker's clone, branch, commit and push.
type gitCLI struct {
	mu       sync.Mutex
	pushes   []string
	failPush error
}

var _ ports.Git = (*gitCLI)(nil)

func (g *gitCLI) Clone(ctx context.Context, url, dir, ref string) error {
	if _, err := gitRun(ctx, "", "clone", "--quiet", url, dir); err != nil {
		return err
	}
	_, err := gitRun(ctx, dir, "checkout", "--quiet", ref)
	return err
}

func (g *gitCLI) Fetch(ctx context.Context, dir string) error {
	_, err := gitRun(ctx, dir, "fetch", "--quiet", "--all")
	return err
}

func (g *gitCLI) Checkout(ctx context.Context, dir, ref string) error {
	_, err := gitRun(ctx, dir, "checkout", "--quiet", ref)
	return err
}

func (g *gitCLI) CreateBranch(ctx context.Context, dir, name string) error {
	_, err := gitRun(ctx, dir, "checkout", "--quiet", "-b", name)
	return err
}

func (g *gitCLI) Add(ctx context.Context, dir string, paths ...string) error {
	_, err := gitRun(ctx, dir, append([]string{"add", "-A", "--"}, paths...)...)
	return err
}

func (g *gitCLI) Commit(ctx context.Context, dir, message string, trailers map[string]string) (string, error) {
	args := []string{"commit", "--quiet", "-m", message}
	keys := make([]string, 0, len(trailers))
	for k := range trailers {
		keys = append(keys, k)
	}
	sortStrings(keys)
	for _, k := range keys {
		args = append(args, "--trailer", k+": "+trailers[k])
	}
	if out, _ := gitRun(ctx, dir, "status", "--porcelain"); out == "" {
		return "", ports.ErrNothingToCommit
	}
	if _, err := gitRun(ctx, dir, args...); err != nil {
		return "", err
	}
	return gitRun(ctx, dir, "rev-parse", "HEAD")
}

func (g *gitCLI) Push(ctx context.Context, dir, remote, branch string) error {
	if g.failPush != nil {
		return g.failPush
	}
	g.mu.Lock()
	g.pushes = append(g.pushes, branch)
	g.mu.Unlock()
	_, err := gitRun(ctx, dir, "push", "--quiet", remote, branch)
	return err
}

func (g *gitCLI) Diff(ctx context.Context, dir, base, head string) (common.DiffResult, error) {
	out, err := gitRun(ctx, dir, "diff", "--name-status", base, head)
	if err != nil {
		return common.DiffResult{}, err
	}
	var res common.DiffResult
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			res.Files = append(res.Files, common.ChangedFile{Path: f[1], Status: f[0]})
		}
	}
	return res, nil
}

func (g *gitCLI) HeadSha(ctx context.Context, dir string) (string, error) {
	return gitRun(ctx, dir, "rev-parse", "HEAD")
}

func (g *gitCLI) IsSelfCommit(ctx context.Context, dir, sha string) (bool, error) {
	out, err := gitRun(ctx, dir, "log", "-1", "--format=%(trailers:key=Forge-QA-Pass,valueonly)", sha)
	return out != "", err
}

func (g *gitCLI) pushed() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.pushes...)
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// newRemote builds a bare repository whose main branch holds the go-service
// fixture plus extra, and returns its file:// URL and path.
func newRemote(t testing.TB, extra map[string]string) (url, bare string) {
	t.Helper()
	work := filepath.Join(t.TempDir(), "work")
	err := filepath.WalkDir(fixtureDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(fixtureDir, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(work, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(work, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	for p, c := range extra {
		abs := filepath.Join(work, p)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, work, "init", "--quiet", "-b", "main")
	git(t, work, "add", "-A")
	git(t, work, "commit", "--quiet", "-m", "fixture")
	bare = filepath.Join(t.TempDir(), "remote.git")
	git(t, "", "clone", "--quiet", "--bare", work, bare)
	return "file://" + bare, bare
}

// recSandbox records every Exec of the sessions it starts.
type recSandbox struct {
	ports.Sandbox
	mu    sync.Mutex
	execs []recExec
}

type recExec struct {
	Argv []string
	Exit int
}

func (s *recSandbox) Start(ctx context.Context, spec common.SandboxSpec) (ports.Session, error) {
	sess, err := s.Sandbox.Start(ctx, spec)
	if err != nil {
		return nil, err
	}
	return &recSession{Session: sess, sb: s}, nil
}

func (s *recSandbox) commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, e := range s.execs {
		out = append(out, fmt.Sprintf("%s => %d", strings.Join(e.Argv, " "), e.Exit))
	}
	return out
}

type recSession struct {
	ports.Session
	sb *recSandbox
}

func (s *recSession) Exec(ctx context.Context, argv []string, opts common.ExecOptions) (common.ExecOutput, error) {
	out, err := s.Session.Exec(ctx, argv, opts)
	if err == nil {
		s.sb.mu.Lock()
		s.sb.execs = append(s.sb.execs, recExec{Argv: argv, Exit: out.ExitCode})
		s.sb.mu.Unlock()
	}
	return out, err
}

type allowAll struct{}

func (allowAll) Evaluate(context.Context, common.PolicyInput) (common.PolicyDecision, error) {
	return common.PolicyDecision{Allow: true}, nil
}

func goEnv(t testing.TB) map[string]string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Split(strings.TrimSpace(string(out)), "\n")
	return map[string]string{
		"PATH":        filepath.Join(runtime.GOROOT(), "bin") + string(os.PathListSeparator) + os.Getenv("PATH"),
		"GOTOOLCHAIN": "local", "GOCACHE": f[0], "GOMODCACHE": f[1], "GOPROXY": "off", "GOFLAGS": "-mod=mod",
	}
}

// rig is one worker over a real git remote, the host sandbox and the fakes.
type rig struct {
	t        *testing.T
	url      string
	bare     string
	git      *gitCLI
	scm      *fakes.Scm
	lib      *fakes.Library
	ledger   *fakes.LedgerSink
	bundle   *fakes.BundleWriter
	evidence *fakes.Evidence
	sb       *recSandbox
	worker   *Worker
}

type rigOptions struct {
	extra   map[string]string
	policy  ports.Policy
	harness ports.Harness
}

func newRig(t *testing.T, o rigOptions) *rig {
	t.Helper()
	url, bare := newRemote(t, o.extra)
	host, err := sandbox.NewHost(sandbox.Options{Policy: o.policy})
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{
		t: t, url: url, bare: bare, git: &gitCLI{}, scm: fakes.NewScm(), lib: fakes.NewLibrary(),
		ledger: fakes.NewLedgerSink(), bundle: fakes.NewBundleWriter(), evidence: fakes.NewEvidence(),
		sb: &recSandbox{Sandbox: host},
	}
	w, err := NewWorker(Deps{
		Sandbox: r.sb, Harness: o.harness, Git: r.git, Scm: r.scm, Library: r.lib, Ledger: r.ledger,
		Evidence: r.evidence, Bundle: r.bundle,
	}, Config{WorkDir: t.TempDir(), ExecEnv: goEnv(t), Image: "qa-worker:test"})
	if err != nil {
		t.Fatal(err)
	}
	r.worker = w
	return r
}

func redisSkill() harness.SkillBundle {
	return harness.SkillBundle{
		Manifest: common.SkillManifest{
			Key: "redis-inject", OutputPaths: map[string][]string{"go": {"tests/redis/**"}},
			Execution:      common.SkillExecution{Runner: common.RunnerGotest},
			MemorySections: []common.MemorySection{common.MemorySectionDataAndFixtures},
		},
		SkillMD: "# redis-inject\nWrite Go tests under tests/redis.",
		Files:   map[string]string{"templates/stream_test.go.tmpl": "package redis"},
	}
}

func (r *rig) input(ref string, pass int, skills ...harness.SkillBundle) Input {
	if len(skills) == 0 {
		skills = []harness.SkillBundle{redisSkill()}
	}
	return Input{
		Run:    common.Run{ID: "01RUN", ProjectID: "p-hos", TicketRef: ref, Pass: pass, Mode: common.RunModeFresh},
		Ticket: common.TestAuthoringTicket{ID: "AT-1", TicketRef: ref, ACs: []string{"each case has a test"}},
		Task: harness.TaskInput{
			TicketMarkdown: "# " + ref + "\n\nAC-1 keeps 24h of stream entries.",
			Cases:          []common.TestCase{{ID: "c1", ACIDs: []string{"AC-1"}, Kind: common.TestKindIntegration}},
			Skills:         skills, Conventions: "table tests",
		},
		Repo:     Repo{URL: r.url, BaseBranch: "main"},
		Scope:    common.WriteScope{Allow: []string{"tests/**"}},
		PRBody:   "Plan: 1 case for AC-1.",
		StepsRev: 1,
	}
}

func testSource(pkg, name, body string) string {
	return fmt.Sprintf("package %s\n\nimport \"testing\"\n\n// @ac AC-1\n// @area redis\nfunc %s(t *testing.T) {\n%s}\n", pkg, name, body)
}

const okBody = "\tif 2+2 != 4 {\n\t\tt.Fatal(\"arithmetic\")\n\t}\n"
