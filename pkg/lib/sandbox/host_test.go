package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func hasReason(err error, want string) bool {
	var de *DeniedError
	if !errors.As(err, &de) {
		return false
	}
	for _, r := range de.Reasons {
		if strings.Contains(r, want) {
			return true
		}
	}
	return false
}

func TestHost_AC1_startExecClose(t *testing.T) {
	repo := fixtureRepo(t)
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{RepoURL: "file://" + repo, Ref: "main", WriteScope: testsOnly()})
	out, err := s.Exec(context.Background(), []string{"go", "test", "./..."}, common.ExecOptions{Env: map[string]string{"GOTOOLCHAIN": "local", "GOCACHE": hostGoCache(t)}})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if out.ExitCode != 0 || !strings.Contains(out.Stdout, "ok") {
		t.Fatalf("go test = exit %d stdout %q stderr %q", out.ExitCode, out.Stdout, out.Stderr)
	}
	dir := s.b.(*hostBackend).dir
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("workspace %s still exists after Close", dir)
	}
	if _, err := s.Exec(context.Background(), []string{"true"}, common.ExecOptions{}); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("Exec after Close = %v, want ErrClosed", err)
	}
	if err := s.Close(context.Background()); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
}

func TestHost_AC2_writeOutsideScopeDenied(t *testing.T) {
	repo := fixtureRepo(t)
	var lc logCapture
	ctx := WithRun(lc.ctx(t), RunInfo{ProjectID: "01P", RunID: "01RUN"})
	s := startHost(t, ctx, Options{}, common.SandboxSpec{RepoURL: repo, Ref: "main", WriteScope: testsOnly()})
	before := mustRead(t, s, "src/main.go")

	_, err := s.Exec(ctx, []string{"sh", "-c", "echo x > src/main.go"}, common.ExecOptions{})
	if !errors.Is(err, ports.ErrPolicyDenied) {
		t.Fatalf("Exec = %v, want ErrPolicyDenied", err)
	}
	if !hasReason(err, "outside_write_scope: src/main.go") {
		t.Errorf("error %q lacks reason outside_write_scope: src/main.go", err)
	}
	if got := mustRead(t, s, "src/main.go"); got != before {
		t.Errorf("src/main.go changed to %q; the write was not reverted", got)
	}
	d, err := s.Diff(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range d.Files {
		if f.Path == "src/main.go" {
			t.Errorf("Diff reports %+v for src/main.go", f)
		}
	}
	for _, want := range []string{`"message":"sandbox_policy_denied"`, "outside_write_scope: src/main.go", `"run_id":"01RUN"`} {
		if !strings.Contains(lc.String(), want) {
			t.Errorf("log lacks %s:\n%s", want, lc.String())
		}
	}

	if _, err := s.Exec(ctx, []string{"sh", "-c", "echo ok > tests/new_test.go"}, common.ExecOptions{}); err != nil {
		t.Errorf("write inside the scope = %v, want nil", err)
	}
	if err := s.WriteFile(ctx, "src/other.go", []byte("package main")); !hasReason(err, "outside_write_scope") {
		t.Errorf("WriteFile outside scope = %v", err)
	}
	if err := s.WriteFile(ctx, "tests/b_test.go", []byte("package tests")); err != nil {
		t.Errorf("WriteFile inside scope = %v", err)
	}
}

func TestHost_deleteOutsideScopeIsRevertedAndDenied(t *testing.T) {
	repo := fixtureRepo(t)
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{RepoURL: repo, WriteScope: testsOnly()})
	_, err := s.Exec(context.Background(), []string{"rm", "src/main_test.go"}, common.ExecOptions{})
	if !errors.Is(err, ports.ErrPolicyDenied) || !hasReason(err, "outside_write_scope: src/main_test.go") {
		t.Fatalf("rm outside scope = %v", err)
	}
	if mustRead(t, s, "src/main_test.go") == "" {
		t.Error("deleted file was not restored")
	}
	if _, err := s.Exec(context.Background(), []string{"rm", "tests/a_test.go"}, common.ExecOptions{}); err != nil {
		t.Errorf("rm inside scope = %v", err)
	}
	d, _ := s.Diff(context.Background())
	if len(d.Files) != 1 || d.Files[0].Status != "deleted" || d.Files[0].Path != "tests/a_test.go" {
		t.Errorf("Diff = %+v, want one deleted tests/a_test.go", d.Files)
	}
}

func TestHost_symlinkCannotWidenTheScope(t *testing.T) {
	repo := fixtureRepo(t)
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{RepoURL: repo, WriteScope: testsOnly()})
	err := s.WriteFile(context.Background(), "tests/link", []byte("package main // pwned"))
	if !hasReason(err, "outside_write_scope: src/main.go") {
		t.Fatalf("WriteFile through symlink = %v, want denial naming the realpath src/main.go", err)
	}
	_, err = s.Exec(context.Background(), []string{"sh", "-c", "echo pwned >> tests/link"}, common.ExecOptions{})
	if !errors.Is(err, ports.ErrPolicyDenied) || !hasReason(err, "src/main.go") {
		t.Fatalf("Exec writing through symlink = %v", err)
	}
	if strings.Contains(mustRead(t, s, "src/main.go"), "pwned") {
		t.Error("src/main.go was modified through the symlink")
	}
	_, err = s.ReadFile(context.Background(), "../../etc/passwd")
	if !errors.Is(err, ports.ErrPolicyDenied) || !hasReason(err, "outside_workspace") {
		t.Errorf("ReadFile outside workspace = %v", err)
	}
}

func TestHost_gitInfoExcludeCannotHideChanges(t *testing.T) {
	repo := fixtureRepo(t)
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{RepoURL: repo, WriteScope: testsOnly()})
	_, err := s.Exec(context.Background(), []string{"sh", "-c", "echo 'src/hidden.go' >> .git/info/exclude; echo x > src/hidden.go"}, common.ExecOptions{})
	if !hasReason(err, "outside_write_scope: src/hidden.go") {
		t.Fatalf("hidden write = %v, want denial", err)
	}
	if _, err := s.ReadFile(context.Background(), "src/hidden.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("hidden file still exists: %v", err)
	}
}

func TestHost_AC4_timeoutKillsCommand(t *testing.T) {
	repo := fixtureRepo(t)
	s := startHost(t, context.Background(), Options{TimeoutUnit: 300 * time.Millisecond}, common.SandboxSpec{RepoURL: repo, TimeoutMin: 1, WriteScope: testsOnly()})
	dir := s.b.(*hostBackend).dir
	began := time.Now()
	out, err := s.Exec(context.Background(), []string{"sh", "-c", "sleep 30 & sleep 30"}, common.ExecOptions{})
	if !errors.Is(err, ErrTimeout) || out.ExitCode != -1 {
		t.Fatalf("Exec = exit %d, %v; want -1, ErrTimeout", out.ExitCode, err)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("timeout took %s", took)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("workspace %s was not removed after the timeout", dir)
	}
	if _, err := s.Exec(context.Background(), []string{"true"}, common.ExecOptions{}); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("Exec after timeout = %v, want ErrClosed", err)
	}
}

func TestHost_AC4_execTimeoutSecIsTheShorterLimit(t *testing.T) {
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{TimeoutMin: 5, WriteScope: testsOnly()})
	began := time.Now()
	out, err := s.Exec(context.Background(), []string{"sleep", "30"}, common.ExecOptions{TimeoutSec: 1})
	if !errors.Is(err, ErrTimeout) || out.ExitCode != -1 || time.Since(began) > 10*time.Second {
		t.Fatalf("Exec = exit %d, %v after %s", out.ExitCode, err, time.Since(began))
	}
}

func TestHost_AC5_renameReportsBothPaths(t *testing.T) {
	repo := fixtureRepo(t)
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{RepoURL: repo, WriteScope: testsOnly()})
	if _, err := s.Exec(context.Background(), []string{"mv", "tests/a_test.go", "tests/b_test.go"}, common.ExecOptions{}); err != nil {
		t.Fatalf("mv inside scope = %v", err)
	}
	paths, err := s.ChangedPaths(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := ChangedPath{Status: "R", Path: "tests/b_test.go", OldPath: "tests/a_test.go", RealPath: "tests/b_test.go", OldRealPath: "tests/a_test.go"}
	if len(paths) != 1 || paths[0] != want {
		t.Fatalf("ChangedPaths = %+v, want [%+v]", paths, want)
	}
	d, err := s.Diff(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Files) != 1 || d.Files[0] != (common.ChangedFile{Path: "tests/b_test.go", OldPath: "tests/a_test.go", Status: "renamed"}) {
		t.Errorf("Diff.Files = %+v", d.Files)
	}
	if !strings.Contains(d.Patch, "rename from tests/a_test.go") || !strings.Contains(d.Patch, "rename to tests/b_test.go") {
		t.Errorf("patch lacks the rename:\n%s", d.Patch)
	}
}

func TestHost_diffCoversAddModifyDeleteAndCommittedChanges(t *testing.T) {
	repo := fixtureRepo(t)
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{RepoURL: repo, WriteScope: common.WriteScope{Allow: []string{"**"}, Deny: []string{"src/main.go"}}})
	ctx := context.Background()
	_ = s.WriteFile(ctx, "tests/new_test.go", []byte("package tests"))
	_ = s.WriteFile(ctx, "src/main_test.go", []byte("package main"))
	if _, err := s.Exec(ctx, []string{"git", "commit", "-a", "-q", "-m", "agent commit"}, common.ExecOptions{}); err != nil {
		t.Fatal(err)
	}
	d, err := s.Diff(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range d.Files {
		got[f.Path] = f.Status
	}
	if got["tests/new_test.go"] != "added" || got["src/main_test.go"] != "modified" || len(got) != 2 {
		t.Errorf("Diff files = %v, want added tests/new_test.go and modified src/main_test.go even after the agent committed", got)
	}
}

func TestHost_readOnlySessionRevertsEveryChange(t *testing.T) {
	repo := fixtureRepo(t)
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{RepoURL: repo, ReadOnly: true, WriteScope: common.WriteScope{Allow: []string{"**"}}})
	if err := s.WriteFile(context.Background(), "tests/x.go", nil); !hasReason(err, "read_only_session") {
		t.Errorf("WriteFile = %v", err)
	}
	_, err := s.Exec(context.Background(), []string{"sh", "-c", "echo x > tests/y.go"}, common.ExecOptions{})
	if !hasReason(err, "read_only_session") {
		t.Errorf("Exec write = %v", err)
	}
	if d, _ := s.Diff(context.Background()); len(d.Files) != 0 {
		t.Errorf("Diff = %+v, want empty", d.Files)
	}
	if out, err := s.Exec(context.Background(), []string{"cat", "src/main.go"}, common.ExecOptions{}); err != nil || out.ExitCode != 0 {
		t.Errorf("read-only Exec = %v, exit %d", err, out.ExitCode)
	}
}

func TestHost_collectReturnsMatchingFilesWithHashes(t *testing.T) {
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{WriteScope: common.WriteScope{Allow: []string{"out/**"}}})
	ctx := context.Background()
	if err := s.WriteFile(ctx, "out/reports/r.xml", []byte("<r/>")); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteFile(ctx, "out/log.txt", []byte("log")); err != nil {
		t.Fatal(err)
	}
	arts, err := s.Collect(ctx, []string{"out/**/*.xml"})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("<r/>"))
	if len(arts) != 1 || arts[0].Path != "out/reports/r.xml" || arts[0].Bytes != 4 || arts[0].SHA256 != hex.EncodeToString(sum[:]) || string(arts[0].Data) != "<r/>" {
		t.Errorf("Collect = %+v", arts)
	}
	if arts, _ := s.Collect(ctx, []string{".git/**"}); len(arts) != 0 {
		t.Errorf("Collect returned .git files: %+v", arts)
	}
	if _, err := s.ReadFile(ctx, "out/none"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("ReadFile missing = %v", err)
	}
}

func TestHost_execOptionsAreChecked(t *testing.T) {
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{WriteScope: testsOnly()})
	ctx := context.Background()
	for name, tc := range map[string]struct {
		argv []string
		opts common.ExecOptions
	}{
		"empty argv":           {nil, common.ExecOptions{}},
		"cwd outside":          {[]string{"true"}, common.ExecOptions{Cwd: "../.."}},
		"abs cwd":              {[]string{"true"}, common.ExecOptions{Cwd: "/etc"}},
		"proxy override":       {[]string{"true"}, common.ExecOptions{Env: map[string]string{"NO_PROXY": "*"}}},
		"secret in env":        {[]string{"true"}, common.ExecOptions{Env: map[string]string{"GITHUB_TOKEN": "x"}}},
		"bad env name":         {[]string{"true"}, common.ExecOptions{Env: map[string]string{"A=B": "x"}}},
		"git index redirected": {[]string{"true"}, common.ExecOptions{Env: map[string]string{"GIT_INDEX_FILE": "/tmp/x"}}},
	} {
		if _, err := s.Exec(ctx, tc.argv, tc.opts); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: Exec = %v, want ErrInvalid", name, err)
		}
	}
	out, err := s.Exec(ctx, []string{"sh", "-c", "pwd; echo $FOO; echo $HOME"}, common.ExecOptions{Cwd: "tests", Env: map[string]string{"FOO": "bar"}})
	if err == nil {
		t.Errorf("cwd tests does not exist in an empty workspace but Exec succeeded: %+v", out)
	}
	if err := s.WriteFile(ctx, "tests/d/x.txt", []byte("x")); err != nil {
		t.Fatal(err)
	}
	out, err = s.Exec(ctx, []string{"sh", "-c", "pwd; echo $FOO"}, common.ExecOptions{Cwd: "tests/d", Env: map[string]string{"FOO": "bar"}})
	if err != nil || !strings.HasSuffix(strings.Split(out.Stdout, "\n")[0], "tests/d") || !strings.Contains(out.Stdout, "bar") {
		t.Errorf("Exec in cwd = %q, %v", out.Stdout, err)
	}
	if out, _ := s.Exec(ctx, []string{"sh", "-c", "echo $SECRET_FROM_HOST"}, common.ExecOptions{}); strings.TrimSpace(out.Stdout) != "" {
		t.Errorf("host environment leaked into the sandbox: %q", out.Stdout)
	}
	if out, _ := s.Exec(ctx, []string{"definitely-not-a-command"}, common.ExecOptions{}); out.ExitCode != 127 {
		t.Errorf("missing command exit = %d, want 127", out.ExitCode)
	}
	if out, _ := s.Exec(ctx, []string{"sh", "-c", "exit 3"}, common.ExecOptions{}); out.ExitCode != 3 {
		t.Errorf("exit code = %d, want 3", out.ExitCode)
	}
}

func TestHost_outputIsCapped(t *testing.T) {
	s := startHost(t, context.Background(), Options{MaxOutputBytes: 1000}, common.SandboxSpec{WriteScope: testsOnly()})
	out, err := s.Exec(context.Background(), []string{"sh", "-c", "yes | head -c 100000"}, common.ExecOptions{})
	if err != nil || len(out.Stdout) != 1000 {
		t.Errorf("stdout = %d bytes, %v; want 1000", len(out.Stdout), err)
	}
}

func TestHost_policyCanBeInjectedAndFailsClosed(t *testing.T) {
	pol := fakes.NewPolicy().AllowPaths("tests/**").AllowCommands("true")
	s := startHost(t, context.Background(), Options{Policy: pol}, common.SandboxSpec{WriteScope: testsOnly()})
	if _, err := s.Exec(context.Background(), []string{"true"}, common.ExecOptions{}); err != nil {
		t.Errorf("allowed command = %v", err)
	}
	if _, err := s.Exec(context.Background(), []string{"false"}, common.ExecOptions{}); !hasReason(err, "command_not_allowed") {
		t.Errorf("unlisted command = %v", err)
	}
	pol.FailWith("Evaluate", errors.New("opa down"))
	if _, err := s.Exec(context.Background(), []string{"true"}, common.ExecOptions{}); !errors.Is(err, ports.ErrPolicyDenied) || !hasReason(err, "policy_error") {
		t.Errorf("policy failure = %v, want denial with policy_error", err)
	}
	if err := s.WriteFile(context.Background(), "tests/a.go", nil); !errors.Is(err, ports.ErrPolicyDenied) {
		t.Errorf("WriteFile during policy failure = %v", err)
	}
}

func TestHost_closeLedgersWallTime(t *testing.T) {
	led := fakes.NewLedgerSink()
	ctx := WithRun(context.Background(), RunInfo{ProjectID: "01PROJECT", RunID: "01RUN", TicketRef: "FQA-1", Stage: "S09", SkillKey: "gotest"})
	s := startHost(t, ctx, Options{Ledger: led}, common.SandboxSpec{WriteScope: testsOnly()})
	time.Sleep(20 * time.Millisecond)
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	_ = s.Close(ctx)
	es := led.Entries()
	if len(es) != 1 {
		t.Fatalf("ledger entries = %d, want 1", len(es))
	}
	e := es[0]
	if e.Kind != "sandbox" || e.ProjectID != "01PROJECT" || e.RunID != "01RUN" || e.TicketRef != "FQA-1" || e.SkillKey != "gotest" || e.WallMs < 20 || e.CostUsdMicros != 0 {
		t.Errorf("ledger entry = %+v", e)
	}
}

func TestHost_specValidation(t *testing.T) {
	sb, _ := NewHost(Options{})
	for name, spec := range map[string]common.SandboxSpec{
		"negative mem":  {MemMiB: -1},
		"secret env":    {Env: map[string]string{"MODEL_API_KEY": "x"}},
		"password env":  {Env: map[string]string{"DB_PASSWORD": "x"}},
		"bad ref":       {Ref: "--upload-pack=x"},
		"dotdot ref":    {Ref: "a/../b"},
		"dash url":      {RepoURL: "--upload-pack=x"},
		"ssh url":       {RepoURL: "ssh://git@example.com/r.git"},
		"url password":  {RepoURL: "https://u:pw@example.com/r.git"},
		"bad egress":    {EgressAllow: []string{"a.com,b.com"}},
		"empty egress":  {EgressAllow: []string{""}},
		"protected env": {Env: map[string]string{"https_proxy": "http://x"}},
	} {
		if _, err := sb.Start(context.Background(), spec); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: Start = %v, want ErrInvalid", name, err)
		}
	}
}

func TestHost_cloneFailureIsReportedWithoutLeakingURLCredentials(t *testing.T) {
	sb, _ := NewHost(Options{})
	_, err := sb.Start(context.Background(), common.SandboxSpec{RepoURL: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "clone") {
		t.Errorf("Start with a directory that is not a repo = %v", err)
	}
	if _, err := sb.Start(context.Background(), common.SandboxSpec{RepoURL: "file:///definitely/not/here"}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Start with a missing local repo = %v, want ErrInvalid", err)
	}
	if got := redactURL("https://user@example.com/r.git"); got != "https://***@example.com/r.git" {
		t.Errorf("redactURL = %q", got)
	}
}

func TestHost_noRepoStartsFromAnEmptyBaseline(t *testing.T) {
	s := startHost(t, context.Background(), Options{}, common.SandboxSpec{WriteScope: common.WriteScope{Allow: []string{"**"}}})
	if err := s.WriteFile(context.Background(), "a/b.txt", []byte("x")); err != nil {
		t.Fatal(err)
	}
	d, err := s.Diff(context.Background())
	if err != nil || len(d.Files) != 1 || d.Files[0].Status != "added" || d.Files[0].Path != "a/b.txt" {
		t.Errorf("Diff = %+v, %v", d.Files, err)
	}
}

func TestHost_resolveLinksFollowsDanglingLinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(dir+"/missing/target.txt", dir+"/dangling"); err != nil {
		t.Fatal(err)
	}
	got, err := resolveLinks(dir+"/dangling", 0)
	if err != nil {
		t.Fatal(err)
	}
	real, _ := os.Readlink(dir + "/dangling")
	if got != real {
		t.Errorf("resolveLinks = %q, want %q", got, real)
	}
	if err := os.Symlink("loop2", dir+"/loop1"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop1", dir+"/loop2"); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveLinks(dir+"/loop1", 0); err == nil {
		t.Error("symlink loop must fail")
	}
}

func hostGoCache(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		t.Skipf("go env GOCACHE: %v", err)
	}
	return strings.TrimSpace(string(out))
}
