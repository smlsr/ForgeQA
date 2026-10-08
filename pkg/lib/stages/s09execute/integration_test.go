//go:build integration

package s09execute_test

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s09execute"
)

// These tests run the real go toolchain on fixtures/qa/go-service in the host
// sandbox: the same stage, a real clone and a real `go test`. They need git
// and the module cache of the fixture's dependencies.

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, _ := os.Getwd()
	for d := dir; d != "/"; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
	}
	t.Fatal("go.mod not found")
	return ""
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.test", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// fixtureRepo copies the go-service fixture into a fresh git repository and returns it with its commit.
func fixtureRepo(t *testing.T) (dir, sha string) {
	t.Helper()
	src := filepath.Join(repoRoot(t), "fixtures", "qa", "go-service")
	dir = t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dir, rel), 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "fixture")
	return dir, gitIn(t, dir, "rev-parse", "HEAD")
}

func goEnv(t *testing.T, key string) string {
	t.Helper()
	out, err := exec.Command("go", "env", key).Output()
	if err != nil {
		t.Skipf("go env %s: %v", key, err)
	}
	return strings.TrimSpace(string(out))
}

// hostEnv returns the environment a go command needs in the scrubbed host sandbox.
func hostEnv(t *testing.T) map[string]string {
	t.Helper()
	tmp := t.TempDir()
	return map[string]string{
		"GOCACHE": goEnv(t, "GOCACHE"), "GOMODCACHE": goEnv(t, "GOMODCACHE"), "GOFLAGS": "-mod=mod", "GOPROXY": "off",
		"HOME": tmp, "TMPDIR": tmp,
	}
}

func realScenario(t *testing.T, cases []common.TestCase, flaky bool) scenario {
	t.Helper()
	repo, sha := fixtureRepo(t)
	env := hostEnv(t)
	host, err := sandbox.NewHost(sandbox.Options{Getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	if flaky {
		env["FIXTURE_FLAKY"] = "1"
	}
	srv := newHealth(t, 200)
	obs := observabilitySkill()
	obs.Execution.Command = `sh -c "mkdir -p .qa/out && echo '[{\"kind\":\"log\",\"matched\":true}]' > .qa/out/observations.json"`
	patch := "diff --git a/service.go b/service.go\n--- a/service.go\n+++ b/service.go\n@@ -42,0 +43,5 @@\n+x\n+x\n+x\n+x\n+x\n"
	return scenario{
		real:  host,
		cases: cases, skills: []common.SkillManifest{gotestSkill(), obs}, envs: []common.Environment{srv.environment(false)},
		opts: s09execute.Options{
			SandboxEnv: env, Diff: diffOf(patch),
			Workspace: func(context.Context, *pipeline.RunContext) (s09execute.Workspace, error) {
				return s09execute.Workspace{RepoURL: repo, Ref: sha}, nil
			},
		},
	}
}

func TestS09Integration_AC1_goServiceFixtureInTheHostSandbox(t *testing.T) {
	cases := []common.TestCase{
		{ID: "c-1", ACIDs: []string{"AC-1"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Environment: "local-compose"},
		{ID: "c-2", ACIDs: []string{"AC-2"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Environment: "local-compose"},
		{ID: "c-3", ACIDs: []string{"AC-6"}, Kind: common.TestKindObservability, SkillKey: "observability-logs-metrics", Environment: "local-compose"},
	}
	e := run(t, realScenario(t, cases, false))
	g, o := e.suite(t, "gotest-unit"), e.suite(t, "observability-logs-metrics")
	if g.Status != common.TestStatusPass || o.Status != common.TestStatusPass {
		t.Fatalf("suites: gotest %s %q, observability %s %q", g.Status, g.Reason, o.Status, o.Reason)
	}
	for _, k := range []string{"junit", "coverage", "measurements"} {
		if _, ok := artifact(g, k); !ok {
			t.Errorf("gotest-unit has no %s artifact: %v", k, kinds(g))
		}
	}
	if _, ok := artifact(o, "observations"); !ok {
		t.Errorf("observability artifacts = %v", kinds(o))
	}
	mapped := map[string]bool{}
	for _, tr := range g.Tests {
		if tr.CaseID != "" {
			mapped[tr.CaseID] = true
		}
	}
	if !mapped["c-1"] || !mapped["c-2"] {
		t.Errorf("tests were not mapped to c-1 and c-2: %+v", g.Tests)
	}
	m, _ := artifact(g, "measurements")
	if body := e.open(t, m); !strings.Contains(body, "coverageChangedPct") {
		t.Errorf("measurements = %s: coverage on changed lines was not computed", body)
	}
	for _, l := range e.ledger() {
		if l.Kind == "skill_run" && l.WallMs <= 0 {
			t.Errorf("ledger row without wall time: %+v", l)
		}
	}
}

func TestS09Integration_AC3_fixtureFlakyTestPassesOnRetry(t *testing.T) {
	cases := []common.TestCase{
		{ID: "c-1", ACIDs: []string{"AC-1"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Environment: "local-compose"},
		{ID: "c-f", ACIDs: []string{"AC-9"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Environment: "local-compose", Target: "ConsumerBatchOrder"},
	}
	e := run(t, realScenario(t, cases, true))
	su := e.suite(t, "gotest-unit")
	var flaky *s09execute.Test
	for i := range su.Tests {
		if strings.Contains(su.Tests[i].Name, "TestFlaky_ConsumerBatchOrder") {
			flaky = &su.Tests[i]
		}
	}
	if flaky == nil {
		t.Fatalf("no flaky test in %+v", su.Tests)
	}
	if len(flaky.Attempts) != 2 || flaky.Status != common.TestStatusPass || !flaky.Retried || flaky.CaseID != "c-f" {
		t.Errorf("flaky test = %+v, want attempts fail,pass with retried=true", flaky)
	}
	if su.Status != common.TestStatusPass {
		t.Errorf("suite = %s %q", su.Status, su.Reason)
	}
}
