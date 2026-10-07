package s08author

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/harness"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type funcHarness func(ctx context.Context, s ports.Session, task common.HarnessTask) (common.HarnessResult, error)

func (f funcHarness) Run(ctx context.Context, s ports.Session, task common.HarnessTask) (common.HarnessResult, error) {
	return f(ctx, s, task)
}

func author(t *testing.T, r *rig, in Input) Result {
	t.Helper()
	res, err := r.worker.Author(context.Background(), in)
	if err != nil {
		t.Fatalf("Author: %v", err)
	}
	t.Cleanup(func() { r.worker.Cleanup(res) })
	return res
}

func TestS08_AC6_harnessErrorsMapToReasons(t *testing.T) {
	cases := map[string]struct {
		err    error
		reason string
	}{
		"bad result":     {harness.ErrBadResult, ReasonBadResult},
		"agent crashed":  {harness.ErrHarnessFailed, ReasonHarnessFailed},
		"unknown error":  {errors.New("boom"), ReasonHarnessFailed},
		"missing result": {harness.ErrNoResult, ReasonNoResult},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, rigOptions{harness: funcHarness(func(context.Context, ports.Session, common.HarnessTask) (common.HarnessResult, error) {
				return common.HarnessResult{}, c.err
			})})
			res := author(t, r, r.input("HOS-77", 1))
			if res.Status != common.StageStatusFail || res.Output.Reason != c.reason {
				t.Errorf("status %s reason %q, want fail/%s", res.Status, res.Output.Reason, c.reason)
			}
		})
	}
}

func TestS08_AC6_aMalformedResultJSONFailsBadResult(t *testing.T) {
	r := newRig(t, rigOptions{harness: funcHarness(func(ctx context.Context, s ports.Session, _ common.HarnessTask) (common.HarnessResult, error) {
		_ = s.WriteFile(ctx, "RESULT.json", []byte(`{"summary":""}`))
		return common.HarnessResult{Summary: "claimed"}, nil
	})})
	res := author(t, r, r.input("HOS-77", 1))
	if res.Output.Reason != ReasonBadResult {
		t.Errorf("reason = %q, want %s", res.Output.Reason, ReasonBadResult)
	}
}

func TestS08_AC6_noChangesFails(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{})})
	res := author(t, r, r.input("HOS-77", 1))
	if res.Status != common.StageStatusFail || res.Output.Reason != ReasonNoChanges {
		t.Errorf("status %s reason %q", res.Status, res.Output.Reason)
	}
}

func TestS08_AC6_aFailingSubsetIsRiskAndStillCommits(t *testing.T) {
	const p = "tests/redis/retention_ac1_test.go"
	failing := "\tif 2+2 != 5 {\n\t\tt.Fatal(\"expected 5\")\n\t}\n"
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{Files: map[string]string{p: testSource("redis", "TestRedis_AC1_fails", failing)}})})
	res := author(t, r, r.input("HOS-77", 1))
	out := res.Output
	if res.Status != common.StageStatusOk || out.Outcome != OutcomeRisk || out.Reason != ReasonSubsetFailed {
		t.Fatalf("status %s outcome %s reason %q detail %q", res.Status, out.Outcome, out.Reason, out.Detail)
	}
	if c := checkNamed(t, out.Integrity, "subset_run"); c.Passed || !strings.Contains(c.Details, "go test ./tests/redis/...") {
		t.Errorf("subset_run = %+v", c)
	}
	if got := git(t, r.bare, "diff", "--name-only", "main", "qa/HOS-77/pass1"); got != p {
		t.Errorf("the failing test was not committed for S09 to judge: %q", got)
	}
}

func TestS08_AC6_integrityFailureRevertsAndNothingIsPushed(t *testing.T) {
	const p = "tests/redis/retention_ac1_test.go"
	noAssert := "\t_ = 1 + 1\n"
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{Files: map[string]string{p: testSource("redis", "TestRedis_AC1_empty", noAssert)}})})
	res := author(t, r, r.input("HOS-77", 1))
	if res.Status != common.StageStatusFail || res.Output.Reason != ReasonIntegrity || !strings.Contains(res.Output.Detail, "assertion_density") {
		t.Fatalf("status %s reason %q detail %q", res.Status, res.Output.Reason, res.Output.Detail)
	}
	if _, err := os.Stat(filepath.Join(res.Workdir, p)); err == nil {
		t.Error("the rejected test file stays in the checkout")
	}
	if got := git(t, r.bare, "branch", "--list", "qa/*"); got != "" {
		t.Errorf("remote branches: %q", got)
	}
	if len(res.Output.Reverted) != 1 || res.Output.Reverted[0] != p {
		t.Errorf("Reverted = %v", res.Output.Reverted)
	}
}

func TestS08_AC6_forgeModePushesToTheRunBranchWithoutOpeningAPR(t *testing.T) {
	const p = "tests/redis/retention_ac1_test.go"
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{Files: map[string]string{p: testSource("redis", "TestRedis_AC1_forge", okBody)}})})
	git(t, r.bare, "branch", "forge/run-77", "main")
	if err := r.scm.CreateBranch(context.Background(), "forge/run-77", "main"); err != nil {
		t.Fatal(err)
	}
	pr, err := r.scm.OpenPR(context.Background(), "forge/run-77", "main", "run pr", "")
	if err != nil {
		t.Fatal(err)
	}
	in := r.input("HOS-77", 1)
	in.Forge = &Forge{RunBranch: "forge/run-77", PRID: pr.ID}
	res := author(t, r, in)
	if res.Status != common.StageStatusOk || res.Output.Branch != "forge/run-77" || res.Output.PRURL != "" {
		t.Fatalf("status %s output %+v", res.Status, res.Output)
	}
	if n := git(t, r.bare, "rev-list", "--count", "main..forge/run-77"); n != "1" {
		t.Errorf("run branch has %s new commits, want 1", n)
	}
	if got := git(t, r.bare, "log", "-1", "--format=%(trailers:key=Forge-QA-Pass,valueonly)", "forge/run-77"); got != "1" {
		t.Errorf("Forge-QA-Pass = %q", got)
	}
	if n := len(r.scm.CallsTo("OpenPR")); n != 1 {
		t.Errorf("OpenPR calls = %d: forge mode must reuse the run's pull request", n)
	}
	if _, ok := r.scm.PRComment(pr.ID, "forge-qa:s08:HOS-77"); !ok {
		t.Error("the plan summary was not commented on the run PR")
	}
	if git(t, r.bare, "branch", "--list", "qa/*") != "" {
		t.Error("forge mode must not create a qa/ branch")
	}
}

func TestS08_AC6_aSecondTicketOfTheRunAddsToTheSamePassBranch(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{Files: map[string]string{"tests/redis/one_ac1_test.go": testSource("redis", "TestRedis_AC1_one", okBody)}})})
	first := author(t, r, r.input("HOS-77", 1))
	if first.Status != common.StageStatusOk {
		t.Fatalf("first: %+v", first.Output)
	}
	r.worker.deps.Harness = harness.NewFake(harness.Script{Files: map[string]string{"tests/redis/two_ac2_test.go": testSource("redis", "TestRedis_AC2_two", okBody)}})
	in := r.input("HOS-77", 1)
	in.Continue = true
	second := author(t, r, in)
	if second.Status != common.StageStatusOk {
		t.Fatalf("second: %+v", second.Output)
	}
	if n := git(t, r.bare, "rev-list", "--count", "main..qa/HOS-77/pass1"); n != "2" {
		t.Errorf("branch has %s commits, want 2", n)
	}
	if got := git(t, r.bare, "diff", "--name-only", "main", "qa/HOS-77/pass1"); !strings.Contains(got, "one_ac1") || !strings.Contains(got, "two_ac2") {
		t.Errorf("branch changes %q", got)
	}
	if prs, _ := r.scm.ListPRs(context.Background()); len(prs) != 1 {
		t.Errorf("pull requests = %d, want one for both tickets", len(prs))
	}
	if n := len(r.scm.CallsTo("OpenPR")); n != 1 {
		t.Errorf("OpenPR calls = %d: a continuing ticket must not open the pull request again", n)
	}
	prs, _ := r.scm.ListPRs(context.Background())
	if second.Output.PRURL != prs[0].URL {
		t.Errorf("PRURL = %q, want the existing %q", second.Output.PRURL, prs[0].URL)
	}
	if _, ok := r.scm.PRComment(prs[0].ID, "forge-qa:s08:HOS-77"); !ok {
		t.Error("the existing pull request comment was not updated")
	}
}

func TestS08_AC6_aRetryAfterACommentFailureReusesTheOpenPR(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{Files: map[string]string{"tests/redis/a_ac1_test.go": testSource("redis", "TestRedis_AC1_a", okBody)}})})
	r.scm.FailWith("UpsertPRComment", errors.New("scm down"))
	first := author(t, r, r.input("HOS-77", 1))
	if first.Status != common.StageStatusFail || first.Output.Reason != ReasonPRFailed {
		t.Fatalf("first: status %s reason %q", first.Status, first.Output.Reason)
	}
	r.scm.FailWith("UpsertPRComment", nil)
	r.worker.deps.Harness = harness.NewFake(harness.Script{Files: map[string]string{"tests/redis/b_ac2_test.go": testSource("redis", "TestRedis_AC2_b", okBody)}})
	in := r.input("HOS-77", 1)
	in.Continue = true
	second := author(t, r, in)
	if second.Status != common.StageStatusOk {
		t.Fatalf("second: status %s reason %q detail %q", second.Status, second.Output.Reason, second.Output.Detail)
	}
	if n := len(r.scm.CallsTo("OpenPR")); n != 1 {
		t.Errorf("OpenPR calls = %d: a retry must reuse the open pull request", n)
	}
	if prs, _ := r.scm.ListPRs(context.Background()); len(prs) != 1 {
		t.Errorf("pull requests = %d, want 1", len(prs))
	}
}

func TestS08_AC6_pushFailureFailsWithTheCommitRecorded(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{Files: map[string]string{"tests/redis/a_ac1_test.go": testSource("redis", "TestRedis_AC1_a", okBody)}})})
	r.git.failPush = errors.New("remote rejected")
	res := author(t, r, r.input("HOS-77", 1))
	if res.Status != common.StageStatusFail || res.Output.Reason != ReasonPushFailed || res.Output.Commit == "" {
		t.Errorf("status %s reason %q commit %q", res.Status, res.Output.Reason, res.Output.Commit)
	}
	if prs, _ := r.scm.ListPRs(context.Background()); len(prs) != 0 {
		t.Errorf("a PR was opened for an unpushed branch: %+v", prs)
	}
}

func TestS08_AC6_inputIsValidated(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{})})
	mutations := map[string]func(*Input){
		"no run id":  func(in *Input) { in.Run.ID = "" },
		"no project": func(in *Input) { in.Run.ProjectID = "" },
		"no ticket":  func(in *Input) { in.Run.TicketRef = "" },
		"pass zero":  func(in *Input) { in.Run.Pass = 0 },
		"no repo":    func(in *Input) { in.Repo.URL = "" },
		"no base":    func(in *Input) { in.Repo.BaseBranch = "" },
	}
	for name, mutate := range mutations {
		in := r.input("HOS-77", 1)
		mutate(&in)
		if _, err := r.worker.Author(context.Background(), in); err == nil {
			t.Errorf("%s: Author accepted the input", name)
		}
	}
	in := r.input("HOS-77", 1)
	in.Scope, in.Task.Skills[0].Manifest.OutputPaths = common.WriteScope{}, nil
	if res := author(t, r, in); res.Output.Reason != ReasonNoWriteScope {
		t.Errorf("empty scope: reason %q", res.Output.Reason)
	}
	in = r.input("HOS-77", 1)
	in.Task.TicketMarkdown = ""
	if res := author(t, r, in); res.Output.Reason != ReasonInvalidTask {
		t.Errorf("empty ticket: reason %q", res.Output.Reason)
	}
}

func TestS08_AC6_newWorkerNeedsItsPorts(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{})})
	full := r.worker.deps
	for name, mutate := range map[string]func(*Deps){
		"sandbox": func(d *Deps) { d.Sandbox = nil }, "harness": func(d *Deps) { d.Harness = nil },
		"git": func(d *Deps) { d.Git = nil }, "scm": func(d *Deps) { d.Scm = nil },
	} {
		d := full
		mutate(&d)
		if _, err := NewWorker(d, Config{}); err == nil {
			t.Errorf("NewWorker without %s succeeded", name)
		}
	}
}

func TestS08_AC6_aCancelledContextIsAnError(t *testing.T) {
	r := newRig(t, rigOptions{harness: harness.NewFake(harness.Script{Files: map[string]string{"tests/redis/a_ac1_test.go": "x"}})})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.worker.Author(ctx, r.input("HOS-77", 1)); err == nil {
		t.Error("a cancelled context produced a result")
	}
}

func TestS08_AC6_checkoutRefusesUnsafePathsAndRestoresEverything(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		abs := filepath.Join(dir, rel)
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("keep_test.go", "keep")
	write("old_test.go", "old")
	write("src/main.go", "main")
	if err := os.Symlink("../src/main.go", filepath.Join(dir, "tests-link")); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(dir, "tests"), 0o755)
	if err := os.Symlink("../src/main.go", filepath.Join(dir, "tests", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("src", filepath.Join(dir, "dirlink")); err != nil {
		t.Fatal(err)
	}
	co := newCheckout(dir, "abc")
	for _, bad := range []string{"../escape", "/etc/passwd", "a/../../b", ".git/hooks/pre-commit", "x/.git/config", "tests/link", "dirlink/main.go", ""} {
		if err := co.write(bad, []byte("x")); !errors.Is(err, errUnsafePath) {
			t.Errorf("write(%q) = %v, want errUnsafePath", bad, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "src", "main.go")); string(b) != "main" {
		t.Errorf("a write went through a symlink: %q", b)
	}

	files := []common.ChangedFile{
		{Path: "new/dir/new_test.go", Status: "added"},
		{Path: "keep_test.go", Status: "modified"},
		{Path: "old_test.go", Status: "deleted"},
		{Path: "renamed_test.go", OldPath: "src/main.go", Status: "renamed"},
	}
	content := map[string][]byte{"new/dir/new_test.go": []byte("n"), "keep_test.go": []byte("changed"), "renamed_test.go": []byte("moved")}
	if err := co.apply(files, content); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "keep_test.go")); string(b) != "changed" {
		t.Errorf("apply did not write: %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "old_test.go")); err == nil {
		t.Error("deleted file still there")
	}
	paths, err := co.revertAll()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"keep_test.go", "new/dir/new_test.go", "old_test.go", "renamed_test.go", "src/main.go"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("reverted %v, want %v", paths, want)
	}
	for rel, content := range map[string]string{"keep_test.go": "keep", "old_test.go": "old", "src/main.go": "main"} {
		if b, _ := os.ReadFile(filepath.Join(dir, rel)); string(b) != content {
			t.Errorf("%s = %q after revert, want %q", rel, b, content)
		}
	}
	for _, rel := range []string{"new/dir/new_test.go", "renamed_test.go"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err == nil {
			t.Errorf("%s survived the revert", rel)
		}
	}
	if err := co.apply([]common.ChangedFile{{Path: "a_test.go", Status: "added"}}, nil); err == nil {
		t.Error("apply with no collected content succeeded")
	}
}

func TestS08_AC6_subsetCommandsPerRunnerAndOwner(t *testing.T) {
	gotest := common.SkillManifest{Key: "gotest-unit", OutputPaths: map[string][]string{"go": {"tests/unit/**"}}, Execution: common.SkillExecution{Runner: common.RunnerGotest}}
	redis := common.SkillManifest{Key: "redis-inject", OutputPaths: map[string][]string{"go": {"tests/redis/**"}}, Execution: common.SkillExecution{Runner: common.RunnerGotest}}
	pw := common.SkillManifest{Key: "playwright-ui", OutputPaths: map[string][]string{"ts": {"e2e/**"}}, Execution: common.SkillExecution{Runner: common.RunnerPlaywright}}
	k6 := common.SkillManifest{Key: "k6-perf", OutputPaths: map[string][]string{"js": {"perf/**"}}, Execution: common.SkillExecution{Runner: common.RunnerK6}}
	py := common.SkillManifest{Key: "pytest", OutputPaths: map[string][]string{"py": {"tests/py/**"}}, Execution: common.SkillExecution{Runner: common.RunnerPytest}}

	got := SubsetCommands([]common.SkillManifest{redis, gotest, pw, k6, py}, []string{
		"tests/redis/a_test.go", "tests/redis/sub/b_test.go", "tests/unit/c_test.go", "e2e/login.spec.ts", "perf/load.test.js", "tests/py/test_x.py", "root_test.go",
	})
	want := [][]string{
		{"go", "test", "./...", "./tests/redis/...", "./tests/redis/sub/..."}, // root_test.go falls to the first skill
		{"go", "test", "./tests/unit/..."},
		{"npx", "playwright", "test", "e2e/login.spec.ts"},
		{"pytest", "tests/py/test_x.py"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SubsetCommands =\n%v\nwant\n%v", got, want)
	}
	if SubsetCommands(nil, []string{"a_test.go"}) != nil || SubsetCommands([]common.SkillManifest{redis}, nil) != nil {
		t.Error("no skills or no tests must give no command")
	}
	for runner, prefix := range map[common.Runner][]string{common.RunnerVitest: {"npx", "vitest", "run"}, common.RunnerJest: {"npx", "jest"}} {
		m := common.SkillManifest{Key: "k", Execution: common.SkillExecution{Runner: runner}}
		if got := SubsetCommands([]common.SkillManifest{m}, []string{"a.test.ts"}); len(got) != 1 || !reflect.DeepEqual(got[0][:len(prefix)], prefix) {
			t.Errorf("%s: %v", runner, got)
		}
	}
	for p, want := range map[string]bool{"a_test.go": true, "x.test.ts": true, "y.spec.js": true, "test_a.py": true, "a_test.py": true, "OrderTest.java": true, "main.go": false, "src/consumer.go": false} {
		if isTestFile(p) != want {
			t.Errorf("isTestFile(%q) = %v", p, !want)
		}
	}
}

func TestS08_AC6_filterPatchDropsOnlyTheHarnessFiles(t *testing.T) {
	patch := "diff --git a/.qa-task/TASK.md b/.qa-task/TASK.md\nnew file mode 100644\n--- /dev/null\n+++ b/.qa-task/TASK.md\n@@ -0,0 +1 @@\n+diff --git a/x b/x\n" +
		"diff --git a/tests/a_test.go b/tests/a_test.go\nnew file mode 100644\n--- /dev/null\n+++ b/tests/a_test.go\n@@ -0,0 +1 @@\n+package a\n" +
		"diff --git a/RESULT.json b/RESULT.json\nnew file mode 100644\n--- /dev/null\n+++ b/RESULT.json\n@@ -0,0 +1 @@\n+{}\n"
	got := filterPatch(patch)
	if !strings.Contains(got, "tests/a_test.go") || strings.Contains(got, "TASK.md") || strings.Contains(got, "RESULT.json") {
		t.Errorf("filtered patch:\n%s", got)
	}
	if filterPatch("") != "" {
		t.Error("empty patch must stay empty")
	}
	files := authoredFiles([]common.ChangedFile{{Path: "RESULT.json"}, {Path: ".qa-task/x"}, {Path: "tests/a_test.go"}, {Path: ".cursor/mcp.json"}})
	if len(files) != 1 || files[0].Path != "tests/a_test.go" {
		t.Errorf("authoredFiles = %v", files)
	}
}

func TestS08_AC6_scopeHelpers(t *testing.T) {
	skills := []common.SkillManifest{{Key: "a", OutputPaths: map[string][]string{"go": {"tests/redis/**"}, "py": {"tests/py/**"}}}}
	scope, paths := effectiveScope(common.WriteScope{Allow: []string{"tests/api/**"}, Deny: []string{"tests/api/secret/**"}}, skills)
	if !reflect.DeepEqual(paths, []string{"tests/py/**", "tests/redis/**"}) || len(scope.Allow) != 3 {
		t.Errorf("scope %+v paths %v", scope, paths)
	}
	if !inScope(scope, "tests/redis/x_test.go") || inScope(scope, "tests/api/secret/x_test.go") || inScope(scope, "src/main.go") {
		t.Error("inScope is wrong")
	}
	got := outOfScope(scope, []common.ChangedFile{{Path: "tests/api/a_test.go"}, {Path: "src/x.go"}, {Path: "tests/api/b_test.go", OldPath: "lib/b_test.go"}})
	if !reflect.DeepEqual(got, []string{"src/x.go", "lib/b_test.go"}) {
		t.Errorf("outOfScope = %v", got)
	}
	if ss := sandboxScope(scope); !contains(ss.Allow, "RESULT.json") || !contains(ss.Allow, ".qa-task/**") || contains(scope.Allow, "RESULT.json") {
		t.Errorf("sandboxScope = %+v", ss)
	}
	for pat, name := range map[string]string{"**/*_test.go": "a_test.go", "tests/**": "tests/a/b.go", "a?c": "abc", "*.go": "x.go"} {
		if !globMatch(pat, name) {
			t.Errorf("%s should match %s", pat, name)
		}
	}
	if globMatch("*.go", "a/x.go") || globMatch("tests/**", "other/a.go") {
		t.Error("glob over-matches")
	}
}

func TestS08_AC6_inputBranchAndRef(t *testing.T) {
	in := Input{Run: common.Run{TicketRef: "HOS-77", Pass: 3}, Repo: Repo{BaseBranch: "main"}}
	if in.Branch() != "qa/HOS-77/pass3" || in.ref() != "main" {
		t.Errorf("branch %s ref %s", in.Branch(), in.ref())
	}
	in.Repo.Ref = "abc123"
	if in.ref() != "abc123" {
		t.Errorf("ref = %s", in.ref())
	}
	in.Continue = true
	if in.ref() != "qa/HOS-77/pass3" {
		t.Errorf("continue ref = %s", in.ref())
	}
	in.Continue, in.Forge = false, &Forge{RunBranch: "feat/x"}
	if in.Branch() != "feat/x" || in.ref() != "feat/x" {
		t.Errorf("forge branch %s ref %s", in.Branch(), in.ref())
	}
}
