//go:build integration

package integrity

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func gitEnv(t *testing.T) []string {
	t.Helper()
	return append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.test",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.test",
	)
}

func git(t *testing.T, dir string, extraEnv []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=.git/hooks"}, args...)...)
	cmd.Env = append(gitEnv(t), extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(t, dir, nil, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(out)
}

const orderImpl = "package orders\n\nfunc Place(n int) (int, error) { return n, nil }\n"

func newRepo(t *testing.T) (dir, base string) {
	t.Helper()
	dir = t.TempDir()
	mustGit(t, dir, "init", "-q", "-b", "main")
	mustWrite(t, filepath.Join(dir, "tests", "orders_test.go"), goOrdersBefore)
	mustWrite(t, filepath.Join(dir, "src", "orders.go"), orderImpl)
	mustWrite(t, filepath.Join(dir, "package.json"), "{\"scripts\":{\"test\":\"vitest\"}}\n")
	mustGit(t, dir, "add", "-A")
	mustGit(t, dir, "commit", "-q", "-m", "base")
	return dir, mustGit(t, dir, "rev-parse", "HEAD")
}

func scopeTests() common.IntegrityOptions {
	return common.IntegrityOptions{WriteScope: common.WriteScope{Allow: []string{"tests/**"}}}
}

func TestIntegrity_AC6_allEightChecks(t *testing.T) {
	good := func(t *testing.T) Report {
		dir, base := newRepo(t)
		mustWrite(t, filepath.Join(dir, "tests", "new_test.go"),
			"package orders\n\n"+goTestWithLines("TestOrders_AC3_more", 2, 6))
		mustWrite(t, filepath.Join(dir, "tests", "orders_test.go"), goOrdersBefore+"\n"+goTestWithLines("TestOrders_AC4_extra", 1, 3))
		diff, err := DiffFromGit(context.Background(), dir, base, "", false)
		if err != nil {
			t.Fatal(err)
		}
		opts := Options{IntegrityOptions: scopeTests(), BaseRef: base, Mutation: &fakeMutation{killed: 15, total: 20}, MutationTargets: []string{"src/orders.go"}}
		report, err := Check(context.Background(), dir, diff, opts)
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	r := good(t)
	if len(r.Checks) != 8 {
		t.Fatalf("checks = %d, want 8: %+v", len(r.Checks), r.Checks)
	}
	for i, name := range AllChecks() {
		if r.Checks[i].Name != name {
			t.Errorf("check %d = %s, want %s", i, r.Checks[i].Name, name)
		}
		if !r.Checks[i].Passed {
			t.Errorf("%s failed on a clean change: %v", name, r.Checks[i].Details)
		}
	}
	if !r.Passed {
		t.Fatal("report failed")
	}

	dir, base := newRepo(t)
	mustWrite(t, filepath.Join(dir, "tests", "orders_test.go"),
		"package orders\n\nfunc TestOrders_AC2_negative(t *testing.T) {\n\tt.Skip(\"later\")\n\ttime.Sleep(6 * time.Second)\n}\n")
	mustWrite(t, filepath.Join(dir, "src", "orders.go"), orderImpl+"\n// patched\n")
	mustWrite(t, filepath.Join(dir, "package.json"), "{\"scripts\":{\"test\":\"vitest -u\"}}\n")
	diff, err := DiffFromGit(context.Background(), dir, base, "", false)
	if err != nil {
		t.Fatal(err)
	}
	io := scopeTests()
	io.OnlyTests = []string{"TestOrders_AC2_negative"}
	bad, err := Check(context.Background(), dir, diff, Options{
		IntegrityOptions: io, Mode: ModeTestFix, BaseRef: base,
		Mutation: &fakeMutation{killed: 1, total: 20}, MutationTargets: []string{"src/orders.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if bad.Passed {
		t.Fatal("a weakening change passed")
	}
	for _, c := range bad.Checks {
		if c.Passed {
			t.Errorf("%s passed on a change built to fail every check: %v", c.Name, c.Details)
		}
	}
}

func TestIntegrity_AC6_postHocIndependence(t *testing.T) {
	dir, base := newRepo(t)
	mustWrite(t, filepath.Join(dir, "tests", "orders_test.go"), goOrdersBefore+"\n"+goTestWithLines("TestOrders_AC5_x", 1, 3))
	mustWrite(t, filepath.Join(dir, "src", "evil.go"), "package orders\n")
	mustGit(t, dir, "add", "-A")
	mustGit(t, dir, "commit", "-q", "-m", "agent work")
	head := mustGit(t, dir, "rev-parse", "HEAD")

	sandboxDiff := common.DiffResult{Files: []common.ChangedFile{{Path: "tests/orders_test.go", Status: "modified"}}}
	opts := Options{IntegrityOptions: scopeTests(), BaseRef: base, HeadRef: head, Checks: []string{CheckAllowlist, CheckPostHocDiff}}
	r, err := Check(context.Background(), dir, sandboxDiff, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !result(t, r, CheckAllowlist).Passed {
		t.Fatalf("the sandbox's own accounting should pass: %v", result(t, r, CheckAllowlist).Details)
	}
	post := result(t, r, CheckPostHocDiff)
	if post.Passed {
		t.Fatalf("post_hoc_diff trusted the sandbox's accounting: %v", post.Details)
	}
	mustContain(t, post.Details, `"src/evil.go" realpath`, `path "src/evil.go" changed in git but is missing from the supplied diff`)

	honest := common.DiffResult{Files: []common.ChangedFile{
		{Path: "tests/orders_test.go", Status: "modified"}, {Path: "src/evil.go", Status: "added"},
	}}
	opts.Checks = []string{CheckPostHocDiff}
	r, _ = Check(context.Background(), dir, honest, opts)
	if c := result(t, r, CheckPostHocDiff); c.Passed {
		t.Fatalf("an out-of-scope file in the commit passed even when listed: %v", c.Details)
	}

	opts.BaseRef = ""
	r, _ = Check(context.Background(), dir, honest, opts)
	mustContain(t, result(t, r, CheckPostHocDiff).Details, "a base ref is required")

	rename := newRenameRepo(t)
	rd, err := DiffFromGit(context.Background(), rename.dir, rename.base, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rd.Files) != 1 || rd.Files[0].Status != "renamed" || rd.Files[0].OldPath != "tests/orders_test.go" || rd.Files[0].Path != "src/orders_test.go" {
		t.Fatalf("git diff is not rename-aware: %+v", rd.Files)
	}
	r, _ = Check(context.Background(), rename.dir, common.DiffResult{}, Options{IntegrityOptions: scopeTests(), BaseRef: rename.base, Checks: []string{CheckPostHocDiff}})
	mustContain(t, result(t, r, CheckPostHocDiff).Details, `"src/orders_test.go" realpath`)
}

type renameRepo struct{ dir, base string }

func newRenameRepo(t *testing.T) renameRepo {
	t.Helper()
	dir, base := newRepo(t)
	mustGit(t, dir, "mv", "tests/orders_test.go", "src/orders_test.go")
	return renameRepo{dir, base}
}

func TestIntegrity_AC6_postHocJudgesCommittedSymlinks(t *testing.T) {
	dir, base := newRepo(t)
	mustSymlink(t, "../src", filepath.Join(dir, "tests", "ln"))
	mustGit(t, dir, "add", "-A")
	mustGit(t, dir, "commit", "-q", "-m", "link")
	diff, err := DiffFromGit(context.Background(), dir, base, "HEAD", false)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(context.Background(), dir, diff, Options{IntegrityOptions: scopeTests(), BaseRef: base, HeadRef: "HEAD", Checks: []string{CheckPostHocDiff}})
	if err != nil {
		t.Fatal(err)
	}
	c := result(t, r, CheckPostHocDiff)
	if c.Passed {
		t.Fatalf("a symlink inside tests/ pointing at src/ passed: %v", c.Details)
	}
	mustContain(t, c.Details, `path "tests/ln"`)
}

func buildShim(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "forge-qa")
	cmd := exec.Command("go", "build", "-o", bin, "./testdata/forgeqa-shim")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the forge-qa shim: %v\n%s", err, out)
	}
	return bin
}

func TestIntegrity_AC6_preCommitHook(t *testing.T) {
	hook, err := filepath.Abs(filepath.Join("..", "..", "..", "scripts", "hooks", "pre-commit"))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("sh", "-n", hook).CombinedOutput(); err != nil {
		t.Fatalf("hook syntax: %v\n%s", err, out)
	}
	if fi, err := os.Stat(hook); err != nil || fi.Mode()&0o111 == 0 {
		t.Fatalf("hook is not executable: %v", err)
	}
	shim := buildShim(t)
	pathWith := "PATH=" + filepath.Dir(shim) + string(os.PathListSeparator) + os.Getenv("PATH")
	scope := "FORGE_QA_WRITE_ALLOW=tests/**"

	dir, _ := newRepo(t)
	installed := filepath.Join(dir, ".git", "hooks", "pre-commit")
	data, err := os.ReadFile(hook)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(installed, data, 0o755); err != nil {
		t.Fatal(err)
	}
	head := func() string { return mustGit(t, dir, "rev-parse", "HEAD") }
	commit := func(env ...string) (string, error) {
		mustGit(t, dir, "add", "-A")
		return git(t, dir, env, "commit", "-q", "-m", "change")
	}
	reset := func() {
		mustGit(t, dir, "reset", "-q", "--hard", "HEAD")
		mustGit(t, dir, "clean", "-q", "-fd")
	}
	start := head()

	mustWrite(t, filepath.Join(dir, "tests", "extra_test.go"), "package orders\n\n"+goTestWithLines("TestOrders_AC6_extra", 2, 4))
	if out, err := commit(pathWith, scope); err != nil {
		t.Fatalf("a clean commit was blocked: %v\n%s", err, out)
	}
	if head() == start {
		t.Fatal("the clean commit did not land")
	}

	before := head()
	mustWrite(t, filepath.Join(dir, "tests", "orders_test.go"), "package orders\n\nfunc TestOrders_AC2_negative(t *testing.T) {\n\tt.Fatal(\"x\")\n}\n")
	out, err := commit(pathWith, scope)
	if err == nil {
		t.Fatalf("a commit that deletes a test was allowed\n%s", out)
	}
	mustContain(t, []string{out}, "integrity: test_removed failed", "deleted: TestOrders_AC1_happy")
	if head() != before {
		t.Fatal("the blocked commit moved HEAD")
	}
	reset()

	mustWrite(t, filepath.Join(dir, "src", "orders.go"), orderImpl+"// tweak\n")
	out, err = commit(pathWith, scope)
	if err == nil {
		t.Fatalf("a commit outside the write scope was allowed\n%s", out)
	}
	mustContain(t, []string{out}, "integrity: allowlist failed", `"src/orders.go"`)
	reset()

	mustWrite(t, filepath.Join(dir, "tests", "weak_test.go"), "package orders\n\nfunc TestOrders_AC7_weak(t *testing.T) {\n\tcompute(1)\n}\n")
	out, err = commit(pathWith, scope)
	if err == nil {
		t.Fatalf("a commit with a zero-assertion test was allowed\n%s", out)
	}
	mustContain(t, []string{out}, "integrity: assertion_density failed", "TestOrders_AC7_weak: no assertions")
	reset()

	mustWrite(t, filepath.Join(dir, "tests", "extra2_test.go"), "package orders\n\n"+goTestWithLines("TestOrders_AC8_more", 2, 4))
	out, err = commit("PATH="+os.Getenv("PATH"), "FORGE_QA_BIN=forge-qa-missing", scope)
	if err == nil {
		t.Fatalf("the hook let a commit through without the forge-qa binary\n%s", out)
	}
	mustContain(t, []string{out}, "integrity check unavailable")
	if out, err := commit("FORGE_QA_BIN="+shim, scope); err != nil {
		t.Fatalf("FORGE_QA_BIN override: %v\n%s", err, out)
	}
}
