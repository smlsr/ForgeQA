package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/git"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestGit_AC1_CloneBranchCommitPushToBareRemote(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	g := newClient(t, git.WithDepth(1))
	dir := filepath.Join(t.TempDir(), "clone")

	if err := g.Clone(ctx(), fileURL(bare), dir, "main"); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if got := sh(t, dir, "rev-parse", "--is-shallow-repository"); got != "true" {
		t.Errorf("is-shallow = %q, want true for depth 1", got)
	}
	if err := g.CreateBranch(ctx(), dir, "qa/HOS-77/pass1"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	write(t, dir, "tests/qa_pass1_test.go", "package tests\n")
	if err := g.Add(ctx(), dir, "tests/qa_pass1_test.go"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	sha, err := g.Commit(ctx(), dir, "QA: add generated tests", map[string]string{git.TrailerPass: "1", git.TrailerTicket: "HOS-77"})
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := g.Push(ctx(), dir, "origin", "qa/HOS-77/pass1"); err != nil {
		t.Fatalf("Push: %v", err)
	}

	if got := sh(t, bare, "rev-parse", "qa/HOS-77/pass1"); got != sha {
		t.Errorf("remote branch at %s, want %s", got, sha)
	}
	if n := sh(t, bare, "rev-list", "--count", "main..qa/HOS-77/pass1"); n != "1" {
		t.Errorf("remote branch is %s commits ahead of main, want 1", n)
	}
	msg := sh(t, bare, "log", "-1", "--format=%B", "qa/HOS-77/pass1")
	want := "Forge-Ticket: HOS-77\nForge-QA-Pass: 1"
	if !strings.HasSuffix(strings.TrimSpace(msg), want) {
		t.Errorf("commit message does not end with the trailers:\n%s", msg)
	}
	if author := sh(t, bare, "log", "-1", "--format=%an <%ae>", "qa/HOS-77/pass1"); author != "Forge QA <forge-qa@forge-qa.local>" {
		t.Errorf("author = %q", author)
	}
}

func TestGit_AC2_PushToMainIsProtectedAndRunsNoGit(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	bin, logPath := spyGit(t)
	t.Setenv("SPY_LOG", logPath)
	g := newClient(t, git.WithBinary(bin))
	dir := filepath.Join(t.TempDir(), "clone")
	if err := g.Clone(ctx(), fileURL(bare), dir, "main"); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	before := readLog(t, logPath)
	mainBefore := sh(t, bare, "rev-parse", "main")

	for _, branch := range []string{"main", "master", "Main", "refs/heads/main"} {
		err := g.Push(ctx(), dir, "origin", branch)
		if !errors.Is(err, git.ErrProtectedBranch) {
			t.Errorf("Push(%q) = %v, want ErrProtectedBranch", branch, err)
		}
	}
	if after := readLog(t, logPath); after != before {
		t.Errorf("git ran for a refused push:\n%s", strings.TrimPrefix(after, before))
	}
	if got := sh(t, bare, "rev-parse", "main"); got != mainBefore {
		t.Errorf("main moved on the remote")
	}

	strict := newClient(t, git.WithAllowAny(true))
	if err := strict.Push(ctx(), dir, "origin", "main"); !errors.Is(err, git.ErrProtectedBranch) {
		t.Errorf("Push(main) with allowAny = %v, want ErrProtectedBranch: main is never pushable", err)
	}
}

func TestGit_PushLimitedToQAAndFeatureUnlessAllowAny(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	g := newClient(t)
	dir := filepath.Join(t.TempDir(), "clone")
	if err := g.Clone(ctx(), fileURL(bare), dir, "main"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hotfix/x", "qa/T-1/pass1", "feature/T-1-x"} {
		sh(t, dir, "branch", name)
	}
	if err := g.Push(ctx(), dir, "origin", "hotfix/x"); !errors.Is(err, git.ErrProtectedBranch) {
		t.Errorf("Push(hotfix/x) = %v, want ErrProtectedBranch", err)
	}
	for _, name := range []string{"qa/T-1/pass1", "feature/T-1-x"} {
		if err := g.Push(ctx(), dir, "origin", name); err != nil {
			t.Errorf("Push(%s): %v", name, err)
		}
	}
	any := newClient(t, git.WithAllowAny(true))
	if err := any.Push(ctx(), dir, "origin", "hotfix/x"); err != nil {
		t.Errorf("Push(hotfix/x) with allowAny: %v", err)
	}
	for _, bad := range []string{"-f", "qa/a b", "qa/../main", "qa/x:main", ""} {
		if err := g.Push(ctx(), dir, "origin", bad); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Push(%q) = %v, want ErrInvalid", bad, err)
		}
	}
	if err := g.Push(ctx(), dir, "--upload-pack=x", "qa/T-1/pass1"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Push to an option-like remote = %v, want ErrInvalid", err)
	}
	if got := sh(t, bare, "branch", "--list", "hotfix/x", "qa/T-1/pass1", "feature/T-1-x"); strings.Count(got, "\n") != 2 {
		t.Errorf("remote branches after pushes:\n%s", got)
	}
}

func TestGit_AC3_DiffReportsRenameAndPatchApplies(t *testing.T) {
	hermetic(t)
	repo := filepath.Join(t.TempDir(), "repo")
	sh(t, t.TempDir(), "init", "--quiet", "-b", "main", repo)
	body := strings.Repeat("func TestA(t *testing.T) { t.Log(\"line\") }\n", 12)
	write(t, repo, "tests/a_test.go", "package tests\n"+body)
	write(t, repo, "service.go", "package svc\n\nfunc Run() int { return 1 }\n")
	sh(t, repo, "add", "-A")
	sh(t, repo, "commit", "--quiet", "-m", "base")
	g := newClient(t)
	base, err := g.HeadSha(ctx(), repo)
	if err != nil {
		t.Fatal(err)
	}
	sh(t, repo, "mv", "tests/a_test.go", "tests/b_test.go")
	write(t, repo, "service.go", "package svc\n\nfunc Run() int { return 2 }\n")
	write(t, repo, "blob.bin", "\x00\x01\x02binary\xff")
	sh(t, repo, "add", "-A")
	head, err := g.Commit(ctx(), repo, "rename and modify", nil)
	if err != nil {
		t.Fatal(err)
	}

	d, err := g.Diff(ctx(), repo, base, head)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	got := map[string]common.ChangedFile{}
	for _, f := range d.Files {
		got[f.Path] = f
	}
	if r := got["tests/b_test.go"]; r.OldPath != "tests/a_test.go" || r.Status != "renamed" {
		t.Errorf("rename entry = %+v, want old tests/a_test.go status renamed", r)
	}
	if m := got["service.go"]; m.Status != "modified" || m.OldPath != "" {
		t.Errorf("modification entry = %+v", m)
	}
	if a := got["blob.bin"]; a.Status != "added" {
		t.Errorf("addition entry = %+v", a)
	}
	if _, ok := got["tests/a_test.go"]; ok || len(d.Files) != 3 {
		t.Errorf("files = %+v, want exactly the rename, the modification and the addition", d.Files)
	}

	check := filepath.Join(t.TempDir(), "check")
	sh(t, repo, "clone", "--quiet", repo, check)
	sh(t, check, "checkout", "--quiet", base)
	patch := filepath.Join(t.TempDir(), "change.patch")
	if err := os.WriteFile(patch, []byte(d.Patch), 0o600); err != nil {
		t.Fatal(err)
	}
	sh(t, check, "apply", "--check", patch)
	sh(t, check, "apply", patch)
	if got := sh(t, check, "status", "--porcelain"); !strings.Contains(got, "b_test.go") {
		t.Errorf("applied patch left status:\n%s", got)
	}
}

func TestGit_AC4_TokenCredentialFileRemovedAndNotInConfig(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	bin, logPath := spyGit(t)
	t.Setenv("SPY_LOG", logPath)
	const token = "ghs_Tok3nValue0123456789abcdef"
	credRoot := t.TempDir()
	g := newClient(t, git.WithBinary(bin), git.WithToken(token), git.WithTempDir(credRoot))
	dir := filepath.Join(t.TempDir(), "clone")

	if err := g.Clone(ctx(), fileURL(bare), dir, "main"); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	spy := readLog(t, logPath)
	if !strings.Contains(spy, "password="+token) {
		t.Errorf("the credential helper did not hand the token to git:\n%s", spy)
	}
	for _, line := range strings.Split(spy, "\n") {
		if strings.HasPrefix(line, "ARGS:") && strings.Contains(line, token) {
			t.Errorf("token in the argument list: %s", line)
		}
	}
	if left, _ := os.ReadDir(credRoot); len(left) != 0 {
		t.Errorf("credential files left behind: %v", left)
	}
	if cfg := sh(t, dir, "config", "--list", "--show-origin"); strings.Contains(cfg, token) || strings.Contains(cfg, "credential") {
		t.Errorf("git config --list leaks credentials:\n%s", cfg)
	}
	assertNoToken(t, filepath.Join(dir, ".git"), token)

	if err := g.Fetch(ctx(), dir); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	sh(t, dir, "branch", "qa/T-9/pass1")
	if err := g.Push(ctx(), dir, "origin", "qa/T-9/pass1"); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if left, _ := os.ReadDir(credRoot); len(left) != 0 {
		t.Errorf("credential files left behind after Fetch and Push: %v", left)
	}
	if cfg := sh(t, dir, "config", "--list"); strings.Contains(cfg, token) {
		t.Errorf("git config --list leaks the token after Fetch and Push")
	}

	err := g.Clone(ctx(), fileURL(filepath.Join(t.TempDir(), "missing.git")), filepath.Join(t.TempDir(), "x"), "main")
	if err == nil {
		t.Fatal("Clone of a missing repository succeeded")
	}
	if strings.Contains(err.Error(), token) {
		t.Errorf("error carries the token: %v", err)
	}
	if left, _ := os.ReadDir(credRoot); len(left) != 0 {
		t.Errorf("credential files left behind after a failed Clone: %v", left)
	}
}

func assertNoToken(t *testing.T, root, token string) {
	t.Helper()
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if b, rerr := os.ReadFile(p); rerr == nil && strings.Contains(string(b), token) { //nolint:gosec // test walks its own temp dir
			t.Errorf("token found in %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGit_AC5_PortConformanceSuite(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	portstest.GitSuite(t, func() ports.Git { return git.New() }, fileURL(bare))
}

func TestGit_CloneByCommitShaAndShallow(t *testing.T) {
	hermetic(t)
	work, bare := fixtureRepo(t)
	first := sh(t, work, "rev-parse", "HEAD")
	write(t, work, "later.txt", "later")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "later")
	sh(t, work, "push", "--quiet", bare, "main")
	for _, depth := range []int{0, 1} {
		g := newClient(t, git.WithDepth(depth))
		dir := filepath.Join(t.TempDir(), "clone")
		if err := g.Clone(ctx(), fileURL(bare), dir, first); err != nil {
			t.Fatalf("depth %d: Clone(sha): %v", depth, err)
		}
		if head, _ := g.HeadSha(ctx(), dir); head != first {
			t.Errorf("depth %d: HEAD = %s, want %s", depth, head, first)
		}
	}
}

func TestGit_RejectsUnsafeInputs(t *testing.T) {
	hermetic(t)
	g := newClient(t)
	dir := filepath.Join(t.TempDir(), "x")
	for _, url := range []string{"", "--upload-pack=touch /tmp/x", "ext::sh -c id", "https://user:secret@example.invalid/r.git"} {
		if err := g.Clone(ctx(), url, dir, "main"); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Clone(%q) = %v, want ErrInvalid", url, err)
		}
	}
	if err := g.Clone(ctx(), "file:///nowhere", dir, "--evil"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Clone with an option-like ref = %v, want ErrInvalid", err)
	}
}

func TestGit_CommitTrailersAndValidation(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	g := newClient(t, git.WithAuthor("Bot", "bot@example.invalid"))
	dir := filepath.Join(t.TempDir(), "clone")
	if err := g.Clone(ctx(), fileURL(bare), dir, "main"); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "x.txt", "x")
	if err := g.Add(ctx(), dir, "x.txt"); err != nil {
		t.Fatal(err)
	}
	for name, tr := range map[string]map[string]string{
		"bad key":     {"Bad Key": "v"},
		"newline":     {"Forge-Ticket": "a\nb"},
		"empty value": {"Forge-Ticket": " "},
	} {
		if _, err := g.Commit(ctx(), dir, "m", tr); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: Commit = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := g.Commit(ctx(), dir, "  \n", nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty message: %v, want ErrInvalid", err)
	}
	sha, err := g.Commit(ctx(), dir, "subject\n\nbody line", map[string]string{"Zeta": "z", git.TrailerSkill: "s1", git.TrailerPass: "2", git.TrailerTicket: "T-5"})
	if err != nil {
		t.Fatal(err)
	}
	log, err := g.Log(ctx(), dir, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 2 || log[0].SHA != sha || log[0].Subject != "subject" || log[0].Author != "Bot" || log[0].Email != "bot@example.invalid" {
		t.Fatalf("Log = %+v", log)
	}
	if tr := log[0].Trailers; tr[git.TrailerTicket] != "T-5" || tr[git.TrailerPass] != "2" || tr[git.TrailerSkill] != "s1" || tr["Zeta"] != "z" {
		t.Errorf("trailers = %v", tr)
	}
	if got := sh(t, dir, "log", "-1", "--format=%B"); !strings.HasSuffix(strings.TrimSpace(got), "Forge-Ticket: T-5\nForge-QA-Pass: 2\nForge-Skill: s1\nZeta: z") {
		t.Errorf("trailer order:\n%s", got)
	}
	if self, err := g.IsSelfCommit(ctx(), dir, sha); err != nil || !self {
		t.Errorf("IsSelfCommit = %v, %v", self, err)
	}
	if _, err := g.IsSelfCommit(ctx(), dir, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("IsSelfCommit(unknown) = %v, want ErrNotFound", err)
	}
	if self, err := g.IsSelfCommit(ctx(), dir, "HEAD~1"); err != nil || self {
		t.Errorf("a developer commit is a self commit: %v, %v", self, err)
	}
}

func TestGit_CreateBranchTwiceConflictsAndFetchSeesNewCommits(t *testing.T) {
	hermetic(t)
	work, bare := fixtureRepo(t)
	g := newClient(t)
	dir := filepath.Join(t.TempDir(), "clone")
	if err := g.Clone(ctx(), fileURL(bare), dir, "main"); err != nil {
		t.Fatal(err)
	}
	if err := g.CreateBranch(ctx(), dir, "qa/T-1/pass1"); err != nil {
		t.Fatal(err)
	}
	if err := g.CreateBranch(ctx(), dir, "qa/T-1/pass1"); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("second CreateBranch = %v, want ErrConflict", err)
	}
	write(t, work, "new.txt", "n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "new")
	sh(t, work, "push", "--quiet", bare, "main")
	if err := g.Fetch(ctx(), dir); err != nil {
		t.Fatal(err)
	}
	if got, want := sh(t, dir, "rev-parse", "origin/main"), sh(t, bare, "rev-parse", "main"); got != want {
		t.Errorf("origin/main = %s after Fetch, want %s", got, want)
	}
}

func TestGit_RequiresTheRepositoryRoot(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	g := newClient(t)
	dir := filepath.Join(t.TempDir(), "clone")
	if err := g.Clone(ctx(), fileURL(bare), dir, "main"); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := g.HeadSha(ctx(), sub); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("HeadSha in a subdirectory = %v, want ErrInvalid", err)
	}
	if _, err := g.HeadSha(ctx(), filepath.Join(dir, "missing")); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("HeadSha of a missing directory = %v, want ErrNotFound", err)
	}
	if err := g.Add(ctx(), bare, "x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Add in a bare repository = %v, want ErrInvalid", err)
	}
}

func TestGit_ReadHelpers(t *testing.T) {
	hermetic(t)
	_, bare := fixtureRepo(t)
	g := newClient(t)
	top, err := g.ListTree(ctx(), bare, "main", "")
	if err != nil || len(top) == 0 {
		t.Fatalf("ListTree(root) = %v, %v", top, err)
	}
	var sawMain bool
	for _, f := range top {
		if f.Path == "main.go" && !f.IsDir && f.Size > 0 {
			sawMain = true
		}
	}
	if !sawMain {
		t.Errorf("root listing lacks main.go: %+v", top)
	}
	b, err := g.ShowFile(ctx(), bare, "main", "main.go")
	if err != nil || !strings.Contains(string(b), "package") {
		t.Fatalf("ShowFile = %q, %v", b, err)
	}
	if _, err := g.ShowFile(ctx(), bare, "main", "nope.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("ShowFile(missing) = %v, want ErrNotFound", err)
	}
	if _, err := g.ShowFile(ctx(), bare, "nobranch", "main.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("ShowFile(unknown ref) = %v, want ErrNotFound", err)
	}
	if _, err := g.ShowFile(ctx(), bare, "main", "../etc/passwd"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("ShowFile(..) = %v, want ErrInvalid", err)
	}
	bl, err := g.Blame(ctx(), bare, "main", "main.go")
	if err != nil || len(bl) == 0 || bl[0].Author != "Fixture" || bl[0].Line != 1 || len(bl[0].Commit) < 40 {
		t.Errorf("Blame = %+v, %v", bl, err)
	}
	hits, err := g.Grep(ctx(), bare, "main", "package")
	if err != nil || len(hits) == 0 {
		t.Errorf("Grep = %v, %v", hits, err)
	}
	if none, err := g.Grep(ctx(), bare, "main", "zzz-no-such-text-zzz"); err != nil || len(none) != 0 {
		t.Errorf("Grep(no match) = %v, %v", none, err)
	}
	created, err := g.EnsureBranch(ctx(), bare, "qa/T-1/pass1", "main")
	if err != nil || !created {
		t.Errorf("EnsureBranch = %v, %v", created, err)
	}
	if created, err := g.EnsureBranch(ctx(), bare, "qa/T-1/pass1", "main"); err != nil || created {
		t.Errorf("second EnsureBranch = %v, %v", created, err)
	}
	if _, err := g.EnsureBranch(ctx(), bare, "qa/T-2/pass1", "nobranch"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("EnsureBranch(unknown base) = %v, want ErrNotFound", err)
	}
}
