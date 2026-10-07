package git_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/git"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestGit_AC1_CloneBranchCommitPushToBareRemote(t *testing.T) {
	needGit(t)
	bare := bareRemote(t, seedRepo(t, fixtureDir))
	c := newClient(t)
	work := filepath.Join(t.TempDir(), "work")

	if err := c.CloneOpts(bg, fileURL(bare), work, "main", git.Options{Depth: 1}); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if got := sh(t, work, "rev-parse", "--is-shallow-repository"); got != "true" {
		t.Errorf("is-shallow-repository = %q, want true (depth 1)", got)
	}
	if err := c.CreateBranch(bg, work, "qa/HOS-77/pass1"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	write(t, filepath.Join(work, "tests", "qa_pass1_test.go"), "package tests\n")
	if err := c.Add(bg, work, "tests/qa_pass1_test.go"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	sha, err := c.Commit(bg, work, "QA: add tests for HOS-77", map[string]string{"Forge-QA-Pass": "1", "Forge-Ticket": "HOS-77"})
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := c.Push(bg, work, "origin", "qa/HOS-77/pass1"); err != nil {
		t.Fatalf("Push: %v", err)
	}

	if got := sh(t, bare, "rev-parse", "qa/HOS-77/pass1"); got != sha {
		t.Errorf("remote branch = %s, want the pushed commit %s", got, sha)
	}
	if n := sh(t, bare, "rev-list", "--count", "main..qa/HOS-77/pass1"); n != "1" {
		t.Errorf("commits on the branch beyond main = %s, want 1", n)
	}
	msg := sh(t, bare, "log", "-1", "--format=%B", "qa/HOS-77/pass1")
	if !strings.HasSuffix(strings.TrimSpace(msg), "Forge-Ticket: HOS-77\nForge-QA-Pass: 1") {
		t.Errorf("message does not end with the trailers:\n%s", msg)
	}
	if got := sh(t, bare, "log", "-1", "--format=%an <%ae>", "qa/HOS-77/pass1"); got != "Forge QA <forge-qa@forge-qa.invalid>" {
		t.Errorf("author = %q", got)
	}
}

func TestGit_AC2_PushToMainIsRefusedBeforeAnyGitCall(t *testing.T) {
	needGit(t)
	bin, calls := spyGit(t)
	c := newClient(t, func(cfg *git.Config) { cfg.Bin = bin })

	for _, branch := range []string{"main", "master", "Main", "refs/heads/main"} {
		err := c.Push(bg, t.TempDir(), "origin", branch)
		if !errors.Is(err, git.ErrProtectedBranch) || !errors.Is(err, ports.ErrPolicyDenied) {
			t.Errorf("Push(%q) = %v, want ErrProtectedBranch", branch, err)
		}
	}
	for _, branch := range []string{"hotfix/x", "develop"} {
		if err := c.Push(bg, t.TempDir(), "origin", branch); !errors.Is(err, git.ErrProtectedBranch) {
			t.Errorf("Push(%q) without AllowAny = %v, want ErrProtectedBranch", branch, err)
		}
	}
	if err := c.PushOpts(bg, t.TempDir(), "origin", "main", git.Options{AllowAny: true}); !errors.Is(err, git.ErrProtectedBranch) {
		t.Errorf("Push(main) with AllowAny = %v, want ErrProtectedBranch: AllowAny never lifts main", err)
	}
	if b, err := os.ReadFile(calls); err == nil {
		t.Errorf("git was started %d time(s) for refused pushes:\n%s", bytes.Count(b, []byte("\n")), b)
	}
}

func TestGit_AC2_AllowAnyLiftsThePrefixRuleOnly(t *testing.T) {
	needGit(t)
	bare := bareRemote(t, seedRepo(t, ""))
	c := newClient(t)
	work := filepath.Join(t.TempDir(), "work")
	if err := c.Clone(bg, fileURL(bare), work, "main"); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"hotfix/x", "feature/FQA-1-x", "qa/FQA-1/pass1"} {
		if err := c.CreateBranch(bg, work, b); err != nil {
			t.Fatal(err)
		}
	}
	for _, ok := range []string{"feature/FQA-1-x", "qa/FQA-1/pass1"} {
		if err := c.Push(bg, work, "origin", ok); err != nil {
			t.Errorf("Push(%s) = %v, want nil", ok, err)
		}
	}
	if err := c.PushOpts(bg, work, "origin", "hotfix/x", git.Options{AllowAny: true}); err != nil {
		t.Errorf("PushOpts(hotfix/x, AllowAny) = %v, want nil", err)
	}
	if got := sh(t, bare, "branch", "--list", "hotfix/x"); !strings.Contains(got, "hotfix/x") {
		t.Errorf("hotfix/x missing on the remote after AllowAny push")
	}
}

func TestGit_AC3_DiffListsRenameAndModificationAndPatchApplies(t *testing.T) {
	needGit(t)
	dir := seedRepo(t, "")
	body := strings.Repeat("func TestSomething(t *testing.T) { t.Log(\"line\") }\n", 12)
	write(t, filepath.Join(dir, "tests", "a_test.go"), body)
	write(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
	sh(t, dir, "add", "-A")
	sh(t, dir, "commit", "--quiet", "-m", "base")
	base := sh(t, dir, "rev-parse", "HEAD")

	sh(t, dir, "mv", "tests/a_test.go", "tests/b_test.go")
	write(t, filepath.Join(dir, "tests", "b_test.go"), body+"// renamed\n")
	write(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() { println(1) }\n")
	write(t, filepath.Join(dir, "new.txt"), "new\n")
	sh(t, dir, "rm", "--quiet", "README.md")
	sh(t, dir, "add", "-A")
	sh(t, dir, "commit", "--quiet", "-m", "head")
	head := sh(t, dir, "rev-parse", "HEAD")

	d, err := newClient(t).Diff(bg, dir, base, head)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	want := map[string]common.ChangedFile{
		"tests/b_test.go": {Path: "tests/b_test.go", OldPath: "tests/a_test.go", Status: "renamed"},
		"main.go":         {Path: "main.go", Status: "modified"},
		"new.txt":         {Path: "new.txt", Status: "added"},
		"README.md":       {Path: "README.md", Status: "deleted"},
	}
	if len(d.Files) != len(want) {
		t.Fatalf("Files = %+v, want %d entries", d.Files, len(want))
	}
	for _, f := range d.Files {
		if w, ok := want[f.Path]; !ok || w != f {
			t.Errorf("file %+v, want %+v", f, w)
		}
	}
	if !strings.Contains(d.Patch, "rename from tests/a_test.go") {
		t.Errorf("patch has no rename header:\n%s", d.Patch)
	}

	at := filepath.Join(t.TempDir(), "at-base")
	sh(t, "", "clone", "--quiet", dir, at)
	sh(t, at, "checkout", "--quiet", base)
	shIn(t, at, d.Patch, "apply", "--check", "-")
	shIn(t, at, d.Patch, "apply", "-")
	if got := sh(t, at, "status", "--porcelain"); got == "" {
		t.Errorf("patch applied but changed nothing")
	}
}

func TestGit_AC3_DiffRejectsOptionLikeRevisions(t *testing.T) {
	needGit(t)
	dir := seedRepo(t, "")
	c := newClient(t)
	for _, rev := range []string{"--output=/tmp/x", "-p", "a b", ""} {
		if _, err := c.Diff(bg, dir, rev, "HEAD"); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Diff(%q) = %v, want ErrInvalid", rev, err)
		}
	}
	if _, err := c.Diff(bg, dir, "no-such-ref", "HEAD"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Diff(unknown ref) = %v, want ErrNotFound", err)
	}
}

const secretToken = "tok-0123456789-abcdefghij"

func TestGit_AC4_CredentialFileIsRemovedAndNoTokenInConfig(t *testing.T) {
	needGit(t)
	root := t.TempDir()
	sh(t, "", "clone", "--quiet", "--bare", seedRepo(t, ""), filepath.Join(root, "remote.git"))
	sh(t, filepath.Join(root, "remote.git"), "config", "http.receivepack", "true")
	tmp := t.TempDir()
	srv := httpBackend(t, root, secretToken, tmp)
	c := newClient(t, func(cfg *git.Config) { cfg.TempDir = tmp })
	url := srv.URL + "/remote.git"
	work := filepath.Join(t.TempDir(), "work")
	opts := git.Options{Depth: 1, Token: secretToken}

	if err := c.CloneOpts(bg, url, work, "main", opts); err != nil {
		t.Fatalf("Clone with token: %v", err)
	}
	dirs, modes := srv.sawCredentials()
	if len(dirs) == 0 {
		t.Fatalf("the server never saw a credential file: the helper was not used")
	}
	for _, m := range modes {
		if m != 0o600 {
			t.Errorf("credential file mode = %o, want 600", m)
		}
	}
	assertNoCredentialLeft(t, tmp)

	if err := c.CreateBranch(bg, work, "qa/HOS-9/pass1"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work, "t_test.go"), "package x\n")
	if err := c.Add(bg, work, "t_test.go"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Commit(bg, work, "QA", map[string]string{"Forge-Ticket": "HOS-9"}); err != nil {
		t.Fatal(err)
	}
	if err := c.PushOpts(bg, work, "origin", "qa/HOS-9/pass1", opts); err != nil {
		t.Fatalf("Push with token: %v", err)
	}
	if err := c.FetchOpts(bg, work, opts); err != nil {
		t.Fatalf("Fetch with token: %v", err)
	}
	assertNoCredentialLeft(t, tmp)

	cfgList := exec.Command("git", "config", "--list")
	cfgList.Dir = work
	cfgList.Env = gitEnv()
	out, err := cfgList.Output()
	if err != nil {
		t.Fatalf("git config --list: %v", err)
	}
	if bytes.Contains(out, []byte(secretToken)) || bytes.Contains(out, []byte("credential")) {
		t.Errorf("git config --list leaks a token or a helper:\n%s", out)
	}
	err = filepath.Walk(filepath.Join(work, ".git"), func(p string, info os.FileInfo, werr error) error {
		if werr != nil || info.IsDir() {
			return werr
		}
		b, rerr := os.ReadFile(p)
		if rerr == nil && bytes.Contains(b, []byte(secretToken)) {
			t.Errorf("token found in %s", p)
		}
		return rerr
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGit_AC4_WrongTokenFailsWithoutLeakingAndStillCleansUp(t *testing.T) {
	needGit(t)
	root := t.TempDir()
	sh(t, "", "clone", "--quiet", "--bare", seedRepo(t, ""), filepath.Join(root, "remote.git"))
	tmp := t.TempDir()
	srv := httpBackend(t, root, secretToken, tmp)
	c := newClient(t, func(cfg *git.Config) { cfg.TempDir = tmp })
	wrong := "wrong-0123456789-zzzzzzzz"

	err := c.CloneOpts(bg, srv.URL+"/remote.git", filepath.Join(t.TempDir(), "w"), "", git.Options{Token: wrong})
	if err == nil {
		t.Fatalf("Clone with a wrong token succeeded")
	}
	if strings.Contains(err.Error(), wrong) || strings.Contains(err.Error(), secretToken) {
		t.Errorf("error leaks a token: %v", err)
	}
	assertNoCredentialLeft(t, tmp)
}

func TestGit_AC4_UrlWithCredentialsIsRejected(t *testing.T) {
	needGit(t)
	c := newClient(t)
	for _, u := range []string{"https://user:pw@example.invalid/r.git", "https://token@example.invalid/r.git", "--upload-pack=x", ""} {
		err := c.Clone(bg, u, filepath.Join(t.TempDir(), "w"), "")
		if !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Clone(%q) = %v, want ErrInvalid", u, err)
		}
	}
}

func assertNoCredentialLeft(t testing.TB, tmp string) {
	t.Helper()
	left, _ := filepath.Glob(filepath.Join(tmp, "qa-git-cred-*"))
	if len(left) != 0 {
		t.Errorf("credential files left behind: %v", left)
	}
}

func TestGit_CommitWithNothingStagedAndBadTrailers(t *testing.T) {
	needGit(t)
	dir := seedRepo(t, "")
	c := newClient(t)
	if _, err := c.Commit(bg, dir, "empty", nil); !errors.Is(err, ports.ErrNothingToCommit) {
		t.Errorf("Commit(nothing staged) = %v, want ErrNothingToCommit", err)
	}
	write(t, filepath.Join(dir, "x.txt"), "x")
	if err := c.Add(bg, dir, "x.txt"); err != nil {
		t.Fatal(err)
	}
	for name, tr := range map[string]map[string]string{
		"newline in value": {"Forge-Ticket": "A\nB"},
		"space in key":     {"Forge Ticket": "A"},
		"empty value":      {"Forge-Ticket": " "},
	} {
		if _, err := c.Commit(bg, dir, "m", tr); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: Commit = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := c.Commit(bg, dir, "  ", nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty message: Commit = %v, want ErrInvalid", err)
	}
}

func TestGit_FormatMessageOrdersTrailers(t *testing.T) {
	got, err := git.FormatMessage("Subject\n\nBody line", map[string]string{
		"Z-Extra": "z", "Forge-Skill": "gotest", "Forge-QA-Pass": "2", "Forge-Ticket": "HOS-1", "A-Extra": "a",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "Subject\n\nBody line\n\nForge-Ticket: HOS-1\nForge-QA-Pass: 2\nForge-Skill: gotest\nA-Extra: a\nZ-Extra: z\n"
	if got != want {
		t.Errorf("FormatMessage =\n%q\nwant\n%q", got, want)
	}
	tr := git.ParseTrailers(got)
	if tr["Forge-Ticket"] != "HOS-1" || tr["Forge-QA-Pass"] != "2" || len(tr) != 5 {
		t.Errorf("ParseTrailers = %v", tr)
	}
	if got := git.ParseTrailers("Subject\n\nnot: a trailer block\nbecause this line is prose"); len(got) != 0 {
		t.Errorf("ParseTrailers of prose = %v, want none", got)
	}
}

func TestGit_AC5_IsSelfCommitAndLog(t *testing.T) {
	needGit(t)
	dir := seedRepo(t, "")
	c := newClient(t)
	add := func(name, msg string, tr map[string]string) string {
		write(t, filepath.Join(dir, name), name)
		if err := c.Add(bg, dir, name); err != nil {
			t.Fatal(err)
		}
		sha, err := c.Commit(bg, dir, msg, tr)
		if err != nil {
			t.Fatal(err)
		}
		return sha
	}
	ours := add("a.txt", "QA pass", map[string]string{"Forge-QA-Pass": "1", "Forge-Ticket": "T-1", "Forge-Skill": "gotest"})
	theirs := add("b.txt", "Forge-QA-Pass: 1 mentioned in prose only", nil)

	for sha, want := range map[string]bool{ours: true, theirs: false} {
		got, err := c.IsSelfCommit(bg, dir, sha)
		if err != nil || got != want {
			t.Errorf("IsSelfCommit(%s) = %v, %v; want %v", sha[:7], got, err, want)
		}
	}
	if _, err := c.IsSelfCommit(bg, dir, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("IsSelfCommit(unknown) = %v, want ErrNotFound", err)
	}

	log, err := c.Log(bg, dir, "HEAD", 2)
	if err != nil || len(log) != 2 {
		t.Fatalf("Log = %v, %v", log, err)
	}
	if log[1].SHA != ours || log[1].Subject != "QA pass" || log[1].Author != "Forge QA" ||
		log[1].Trailers["Forge-Skill"] != "gotest" || log[1].Time.IsZero() {
		t.Errorf("Log[1] = %+v", log[1])
	}
	if log[0].SHA != theirs || len(log[0].Trailers) != 0 {
		t.Errorf("Log[0] = %+v", log[0])
	}
}

func TestGit_AC5_CheckoutFetchesARefAShallowCloneLacks(t *testing.T) {
	needGit(t)
	seed := seedRepo(t, "")
	first := sh(t, seed, "rev-parse", "HEAD")
	write(t, filepath.Join(seed, "two.txt"), "2")
	sh(t, seed, "add", "-A")
	sh(t, seed, "commit", "--quiet", "-m", "two")
	sh(t, seed, "branch", "other", first)
	bare := bareRemote(t, seed)

	c := newClient(t)
	work := filepath.Join(t.TempDir(), "w")
	if err := c.CloneOpts(bg, fileURL(bare), work, "", git.Options{Depth: 1}); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckoutOpts(bg, work, "other", git.Options{Depth: 1}); err != nil {
		t.Fatalf("Checkout(other branch missing from shallow clone): %v", err)
	}
	if got, _ := c.HeadSha(bg, work); got != first {
		t.Errorf("HEAD = %s, want %s", got, first)
	}
	if err := c.Checkout(bg, work, "no-such-branch"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Checkout(unknown) = %v, want ErrNotFound", err)
	}

	byRef := filepath.Join(t.TempDir(), "w2")
	if err := c.Clone(bg, fileURL(bare), byRef, first); err != nil {
		t.Fatalf("Clone at a sha: %v", err)
	}
	if got, _ := c.HeadSha(bg, byRef); got != first {
		t.Errorf("Clone(ref=sha) HEAD = %s, want %s", got, first)
	}
}

func TestGit_CreateBranchValidatesAndRefusesExisting(t *testing.T) {
	needGit(t)
	dir := seedRepo(t, "")
	c := newClient(t)
	for _, bad := range []string{"-x", "a..b", "a b", "x.lock", "/x", ""} {
		if err := c.CreateBranch(bg, dir, bad); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("CreateBranch(%q) = %v, want ErrInvalid", bad, err)
		}
	}
	if err := c.CreateBranch(bg, dir, "qa/T-1/pass1"); err != nil {
		t.Fatal(err)
	}
	if err := c.CreateBranch(bg, dir, "qa/T-1/pass1"); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("CreateBranch(existing) = %v, want ErrConflict", err)
	}
	if err := c.Add(bg, dir); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Add() = %v, want ErrInvalid", err)
	}
	if err := c.Add(bg, dir, "missing.txt"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Add(missing) = %v, want ErrNotFound", err)
	}
}

func TestGit_HostGitEnvironmentDoesNotLeakIn(t *testing.T) {
	needGit(t)
	dir := seedRepo(t, "")
	other := seedRepo(t, "")
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_AUTHOR_NAME", "Somebody Else")
	c := newClient(t)

	want := sh(t, dir, "rev-parse", "HEAD")
	if got, err := c.HeadSha(bg, dir); err != nil || got != want {
		t.Fatalf("HeadSha = %q, %v; want %q (GIT_DIR of the host must be ignored)", got, err, want)
	}
	write(t, filepath.Join(dir, "x.txt"), "x")
	if err := c.Add(bg, dir, "x.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Commit(bg, dir, "m", nil); err != nil {
		t.Fatal(err)
	}
	if got := sh(t, dir, "log", "-1", "--format=%an"); got != git.DefaultAuthorName {
		t.Errorf("author = %q, want %q", got, git.DefaultAuthorName)
	}
}

func TestGit_DirectoryInsideAnotherRepositoryIsNotARepository(t *testing.T) {
	needGit(t)
	parent := seedRepo(t, "")
	inner := filepath.Join(parent, "not-a-repo")
	if err := os.MkdirAll(inner, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := newClient(t).HeadSha(bg, inner); err == nil {
		t.Errorf("HeadSha of a plain directory inside a repository returned no error")
	}
}

func TestGit_AC5_ClientPassesTheGitPortSuite(t *testing.T) {
	needGit(t)
	bare := bareRemote(t, seedRepo(t, fixtureDir))
	portstest.GitSuite(t, func() ports.Git { return newClient(t) }, fileURL(bare))
}
