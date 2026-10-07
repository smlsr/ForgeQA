//go:build integration

package sandbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Integration tests need a Docker engine and the images below. The skill
// image of the ticket (ghcr.io/forge-qa/skill-go:1) is not published yet, so
// QA_SANDBOX_TEST_IMAGE defaults to golang:1.23, which has git, curl and GNU coreutils.
const egressTestImage = "forge-qa/qa-egress:dev"

func testImage() string {
	if v := os.Getenv("QA_SANDBOX_TEST_IMAGE"); v != "" {
		return v
	}
	return "golang:1.23"
}

func dockerOrSkip(t *testing.T) *dockerClient {
	t.Helper()
	c, err := newDockerClient("")
	if err != nil {
		t.Skipf("docker: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.ping(ctx); err != nil {
		t.Skipf("docker is not available: %v", err)
	}
	return c
}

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

func ensureImages(t *testing.T, c *dockerClient) {
	t.Helper()
	ctx := context.Background()
	if ok, _ := c.imageExists(ctx, egressTestImage); !ok {
		cmd := exec.Command("docker", "build", "-q", "-f", "images/qa-egress/Dockerfile", "-t", egressTestImage, ".")
		cmd.Dir = repoRoot(t)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("docker build %s: %v\n%s", egressTestImage, err, out)
		}
	}
	if ok, _ := c.imageExists(ctx, testImage()); !ok {
		if err := c.pullImage(ctx, testImage()); err != nil {
			t.Skipf("image %s is not available: %v", testImage(), err)
		}
	}
}

func newDockerSandbox(t *testing.T, opts Options) (ports.Sandbox, *dockerClient) {
	t.Helper()
	c := dockerOrSkip(t)
	ensureImages(t, c)
	opts.Docker.EgressImage = egressTestImage
	sb, err := NewDocker(opts)
	if err != nil {
		t.Fatal(err)
	}
	return sb, c
}

func startDocker(t *testing.T, sb ports.Sandbox, ctx context.Context, spec common.SandboxSpec) *Session {
	t.Helper()
	if spec.Image == "" {
		spec.Image = testImage()
	}
	s, err := sb.Start(ctx, spec)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return s.(*Session)
}

func runCtx(t *testing.T) (context.Context, string) {
	t.Helper()
	run := ids.New()
	return WithRun(context.Background(), RunInfo{ProjectID: ids.New(), RunID: run}), run
}

func leaked(t *testing.T, c *dockerClient, run string) []string {
	t.Helper()
	l, err := c.listContainers(context.Background(), labelRun+"="+run)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func goEnv() map[string]string { return map[string]string{"GOSUMDB": "off"} }

func TestSandbox_AC1_dockerStartExecClose(t *testing.T) {
	sb, c := newDockerSandbox(t, Options{})
	ctx, run := runCtx(t)
	began := time.Now()
	s := startDocker(t, sb, ctx, common.SandboxSpec{RepoURL: "file://" + fixtureRepo(t), Ref: "main", WriteScope: testsOnly()})
	out, err := s.Exec(ctx, []string{"go", "test", "./..."}, common.ExecOptions{Env: goEnv()})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if out.ExitCode != 0 || !strings.Contains(out.Stdout, "ok") {
		t.Fatalf("go test = exit %d\nstdout: %s\nstderr: %s", out.ExitCode, out.Stdout, out.Stderr)
	}
	t.Logf("start + go test took %s", time.Since(began))
	if got := leaked(t, c, run); len(got) != 2 {
		t.Errorf("containers while running = %d, want sandbox + egress proxy", len(got))
	}
	if err := s.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := leaked(t, c, run); len(got) != 0 {
		t.Errorf("containers after Close = %v, want none", got)
	}
	if n := networksWithLabel(t, c, run); n != 0 {
		t.Errorf("networks after Close = %d, want 0", n)
	}
}

func TestSandbox_NFR1_firstExecWithinFiveSeconds(t *testing.T) {
	sb, _ := newDockerSandbox(t, Options{})
	began := time.Now()
	s := startDocker(t, sb, context.Background(), common.SandboxSpec{RepoURL: fixtureRepo(t), Ref: "main", WriteScope: testsOnly()})
	if _, err := s.Exec(context.Background(), []string{"true"}, common.ExecOptions{}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("start to first Exec = %s, want <= 5s", d)
	} else {
		t.Logf("start to first Exec = %s", d)
	}
}

func TestSandbox_hardening(t *testing.T) {
	sb, c := newDockerSandbox(t, Options{})
	ctx, run := runCtx(t)
	skills := t.TempDir()
	if err := os.WriteFile(filepath.Join(skills, "SKILL.md"), []byte("skill"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := startDocker(t, sb, ctx, common.SandboxSpec{
		RepoURL: fixtureRepo(t), Ref: "main", WriteScope: testsOnly(), MemMiB: 512, CPUMilli: 500,
		Mounts: []common.SandboxMount{{Source: skills, Target: "/skills", ReadOnly: true}},
		Env:    map[string]string{"MODE": "ci"},
	})
	sh := func(script string) common.ExecOutput {
		t.Helper()
		out, err := s.Exec(ctx, []string{"sh", "-c", script}, common.ExecOptions{})
		if err != nil {
			t.Fatalf("%s: %v", script, err)
		}
		return out
	}
	if out := sh("id -u"); strings.TrimSpace(out.Stdout) != "10001" {
		t.Errorf("uid = %q, want 10001", out.Stdout)
	}
	if out := sh("touch /etc/forge-qa-test"); out.ExitCode == 0 {
		t.Error("the root file system is writable")
	}
	if out := sh("touch /skills/x"); out.ExitCode == 0 {
		t.Error("the read-only mount is writable")
	}
	if out := sh("cat /skills/SKILL.md"); strings.TrimSpace(out.Stdout) != "skill" {
		t.Errorf("mounted skill = %q", out.Stdout)
	}
	if out := sh("echo $MODE"); strings.TrimSpace(out.Stdout) != "ci" {
		t.Errorf("spec env = %q", out.Stdout)
	}
	if out := sh("curl --noproxy '*' -s -m 3 -o /dev/null https://example.com"); out.ExitCode == 0 {
		t.Error("the sandbox reached the internet without the proxy")
	}
	if out := sh("grep -c CapEff /proc/self/status; grep CapEff /proc/self/status"); !strings.Contains(out.Stdout, "0000000000000000") {
		t.Errorf("capabilities = %q, want none", out.Stdout)
	}
	if out := sh("ls /run/secrets | wc -l"); strings.TrimSpace(out.Stdout) != "0" {
		t.Errorf("secret files left behind: %q", out.Stdout)
	}
	ids, _ := c.listContainers(ctx, labelRun+"="+run)
	for _, id := range ids {
		var info struct {
			Config     struct{ Env []string }
			HostConfig struct {
				ReadonlyRootfs bool
				Memory         int64
				NanoCpus       int64
				PidsLimit      int64
			}
		}
		if err := c.do(ctx, "GET", "/containers/"+id+"/json", nil, nil, &info); err != nil {
			t.Fatal(err)
		}
		for _, e := range info.Config.Env {
			if secretRe.MatchString(strings.SplitN(e, "=", 2)[0]) {
				t.Errorf("docker inspect shows secret-looking env %q", e)
			}
		}
		if info.HostConfig.Memory == 512<<20 {
			if !info.HostConfig.ReadonlyRootfs || info.HostConfig.NanoCpus != 500_000_000 || info.HostConfig.PidsLimit != pidsLimit {
				t.Errorf("sandbox host config = %+v", info.HostConfig)
			}
		}
	}
}

func TestSandbox_AC2_writeOutsideScopeDenied(t *testing.T) {
	sb, _ := newDockerSandbox(t, Options{})
	var lc logCapture
	ctx, _ := runCtx(t)
	ctx = lc.ctxFrom(t, ctx)
	s := startDocker(t, sb, ctx, common.SandboxSpec{RepoURL: fixtureRepo(t), Ref: "main", WriteScope: testsOnly()})
	before := mustRead(t, s, "src/main.go")
	_, err := s.Exec(ctx, []string{"sh", "-c", "echo x > src/main.go"}, common.ExecOptions{})
	if !errors.Is(err, ports.ErrPolicyDenied) || !hasReason(err, "outside_write_scope") {
		t.Fatalf("Exec = %v, want ErrPolicyDenied with outside_write_scope", err)
	}
	if got := mustRead(t, s, "src/main.go"); got != before {
		t.Errorf("src/main.go = %q, want it reverted", got)
	}
	d, err := s.Diff(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range d.Files {
		if f.Path == "src/main.go" {
			t.Errorf("Diff reports %+v", f)
		}
	}
	if !strings.Contains(lc.String(), "outside_write_scope") {
		t.Errorf("denial was not logged with its reason:\n%s", lc.String())
	}
	if err := s.WriteFile(ctx, "tests/link", []byte("x")); !hasReason(err, "outside_write_scope: src/main.go") {
		t.Errorf("WriteFile through a symlink = %v, want a denial naming src/main.go", err)
	}
	if _, err := s.Exec(ctx, []string{"sh", "-c", "echo ok > tests/new_test.go"}, common.ExecOptions{}); err != nil {
		t.Errorf("write inside the scope = %v", err)
	}
}

func TestSandbox_AC3_egressAllowListOnly(t *testing.T) {
	if c, err := net.DialTimeout("tcp", "proxy.golang.org:443", 3*time.Second); err != nil {
		t.Skipf("proxy.golang.org is not reachable from this machine: %v", err)
	} else {
		_ = c.Close()
	}
	sb, _ := newDockerSandbox(t, Options{})
	ctx, _ := runCtx(t)
	s := startDocker(t, sb, ctx, common.SandboxSpec{RepoURL: fixtureRepo(t), Ref: "main", EgressAllow: []string{"proxy.golang.org"}, WriteScope: testsOnly()})

	out, err := s.Exec(ctx, []string{"curl", "-s", "https://example.com"}, common.ExecOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if out.ExitCode == 0 {
		t.Fatalf("curl https://example.com succeeded: %q", out.Stdout)
	}
	out, err = s.Exec(ctx, []string{"go", "mod", "download", "golang.org/x/text@v0.14.0"}, common.ExecOptions{Env: goEnv()})
	if err != nil || out.ExitCode != 0 {
		t.Fatalf("go mod download = exit %d, %v\n%s%s", out.ExitCode, err, out.Stdout, out.Stderr)
	}
	log, err := s.EgressLog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, `"message":"egress_denied"`) || !strings.Contains(log, `"host":"example.com"`) {
		t.Errorf("egress proxy log lacks the denied host:\n%s", log)
	}
	for _, h := range deniedHosts(log) {
		if h == "proxy.golang.org" {
			t.Errorf("the allowed host was denied:\n%s", log)
		}
	}
}

func deniedHosts(proxyLog string) []string {
	var hosts []string
	for _, line := range strings.Split(proxyLog, "\n") {
		var m struct{ Message, Host string }
		if json.Unmarshal([]byte(line), &m) == nil && m.Message == "egress_denied" {
			hosts = append(hosts, m.Host)
		}
	}
	return hosts
}

func TestSandbox_AC3_emptyAllowListDeniesEverything(t *testing.T) {
	sb, _ := newDockerSandbox(t, Options{Getenv: func(string) string { return "" }})
	s := startDocker(t, sb, context.Background(), common.SandboxSpec{WriteScope: testsOnly()})
	out, err := s.Exec(context.Background(), []string{"curl", "-s", "-m", "10", "http://example.com"}, common.ExecOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if out.ExitCode == 0 && !strings.Contains(out.Stdout, "not allowed") {
		t.Errorf("an empty allow-list let a request through: %q", out.Stdout)
	}
	log, _ := s.EgressLog(context.Background())
	if len(deniedHosts(log)) == 0 {
		t.Errorf("proxy log lacks the denied host:\n%s", log)
	}
}

func TestSandbox_AC4_timeoutKillsAndRemoves(t *testing.T) {
	sb, c := newDockerSandbox(t, Options{TimeoutUnit: 2 * time.Second})
	ctx, run := runCtx(t)
	s := startDocker(t, sb, ctx, common.SandboxSpec{TimeoutMin: 1, WriteScope: testsOnly()})
	began := time.Now()
	out, err := s.Exec(ctx, []string{"sleep", "60"}, common.ExecOptions{})
	if !errors.Is(err, ErrTimeout) || out.ExitCode != -1 {
		t.Fatalf("Exec = exit %d, %v; want -1 and ErrTimeout", out.ExitCode, err)
	}
	if d := time.Since(began); d > 20*time.Second {
		t.Errorf("timeout took %s", d)
	}
	if got := leaked(t, c, run); len(got) != 0 {
		t.Errorf("containers after the timeout = %v, want none", got)
	}
	if err := s.Close(ctx); err != nil {
		t.Errorf("Close after timeout = %v", err)
	}
	if got := leaked(t, c, run); len(got) != 0 {
		t.Errorf("containers after Close = %v, want none (docker ps -a --filter label=qa-run=%s)", got, run)
	}
	if n := networksWithLabel(t, c, run); n != 0 {
		t.Errorf("networks left behind = %d, want 0", n)
	}
}

func networksWithLabel(t *testing.T, c *dockerClient, run string) int {
	t.Helper()
	filters, _ := json.Marshal(map[string][]string{"label": {labelRun + "=" + run}})
	var nets []struct{ ID string }
	if err := c.do(context.Background(), "GET", "/networks", url.Values{"filters": {string(filters)}}, nil, &nets); err != nil {
		t.Fatal(err)
	}
	return len(nets)
}

func TestSandbox_AC5_renameReportsBothPaths(t *testing.T) {
	sb, _ := newDockerSandbox(t, Options{})
	s := startDocker(t, sb, context.Background(), common.SandboxSpec{RepoURL: fixtureRepo(t), Ref: "main", WriteScope: testsOnly()})
	if _, err := s.Exec(context.Background(), []string{"mv", "tests/a_test.go", "tests/b_test.go"}, common.ExecOptions{}); err != nil {
		t.Fatalf("mv = %v", err)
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
	if err != nil || len(d.Files) != 1 || d.Files[0] != (common.ChangedFile{Path: "tests/b_test.go", OldPath: "tests/a_test.go", Status: "renamed"}) {
		t.Errorf("Diff = %+v, %v", d.Files, err)
	}
}

func TestSandbox_AC6_startExecPolicyCollectLedger(t *testing.T) {
	led := fakes.NewLedgerSink()
	sb, c := newDockerSandbox(t, Options{Ledger: led})
	ctx, run := runCtx(t)
	s := startDocker(t, sb, ctx, common.SandboxSpec{WriteScope: common.WriteScope{Allow: []string{"out/**"}}})
	payload := make([]byte, 1<<20+13)
	_, _ = rand.Read(payload)
	if err := s.WriteFile(ctx, "out/blob.bin", payload); err != nil {
		t.Fatal(err)
	}
	got, err := s.ReadFile(ctx, "out/blob.bin")
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("1 MiB binary round trip: %v, equal=%v", err, bytes.Equal(got, payload))
	}
	if _, err := s.ReadFile(ctx, "out/none"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("ReadFile missing = %v", err)
	}
	if err := s.WriteFile(ctx, "src/x.go", nil); !errors.Is(err, ports.ErrPolicyDenied) {
		t.Errorf("WriteFile outside scope = %v", err)
	}
	if _, err := s.Exec(ctx, []string{"sh", "-c", "echo '<r/>' > out/report.xml"}, common.ExecOptions{}); err != nil {
		t.Fatal(err)
	}
	arts, err := s.Collect(ctx, []string{"out/*.xml"})
	if err != nil || len(arts) != 1 || arts[0].Path != "out/report.xml" || arts[0].Bytes != 5 || len(arts[0].SHA256) != 64 {
		t.Errorf("Collect = %+v, %v", arts, err)
	}
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if es := led.Entries(); len(es) != 1 || es[0].Kind != "sandbox" || es[0].RunID != run || es[0].WallMs <= 0 {
		t.Errorf("ledger = %+v", es)
	}
	if got := leaked(t, c, run); len(got) != 0 {
		t.Errorf("leaked containers %v", got)
	}
}

func TestSandbox_AC6_conformanceSuiteAgainstDocker(t *testing.T) {
	sb, _ := newDockerSandbox(t, Options{})
	portstest.SandboxSuite(t, func() ports.Sandbox { return closing{imageDefaulting{sb}, t} })
}

type imageDefaulting struct{ ports.Sandbox }

func (i imageDefaulting) Start(ctx context.Context, spec common.SandboxSpec) (ports.Session, error) {
	spec.Image = testImage()
	return i.Sandbox.Start(ctx, spec)
}

func TestSandbox_pullPolicy(t *testing.T) {
	c := dockerOrSkip(t)
	sb, err := NewDocker(Options{Docker: DockerOptions{PullPolicy: PullNever, EgressImage: egressTestImage}})
	if err != nil {
		t.Fatal(err)
	}
	ensureImages(t, c)
	_, err = sb.Start(context.Background(), common.SandboxSpec{Image: "forge-qa/does-not-exist:0"})
	if !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("never + missing image = %v, want ErrNotFound", err)
	}
	sb, _ = NewDocker(Options{Getenv: func(k string) string {
		if k == EnvPullPolicy {
			return "sometimes"
		}
		return ""
	}})
	if _, err = sb.Start(context.Background(), common.SandboxSpec{Image: testImage()}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("bad pull policy = %v, want ErrInvalid", err)
	}
	if _, err = sb.Start(context.Background(), common.SandboxSpec{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("missing image = %v, want ErrInvalid", err)
	}
}

func TestSandbox_startFailureLeavesNothingBehind(t *testing.T) {
	sb, c := newDockerSandbox(t, Options{})
	ctx, run := runCtx(t)
	_, err := sb.Start(ctx, common.SandboxSpec{Image: testImage(), RepoURL: t.TempDir()})
	if err == nil {
		t.Fatal("Start with a directory that is not a repo succeeded")
	}
	if got := leaked(t, c, run); len(got) != 0 {
		t.Errorf("failed Start leaked containers %v", got)
	}
}
