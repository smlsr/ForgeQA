package sandbox

import (
	"context"
	"errors"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestSandbox_AC6_hostModeRefusedInProd(t *testing.T) {
	for _, env := range []string{"prod", "production", "PROD"} {
		opts := Options{Getenv: envOf(map[string]string{EnvQAEnv: env, EnvKind: "host"})}
		if _, err := NewHost(opts); !errors.Is(err, ErrHostModeInProd) {
			t.Errorf("QA_ENV=%s: NewHost = %v, want ErrHostModeInProd", env, err)
		}
		if _, err := New(opts); !errors.Is(err, ErrHostModeInProd) {
			t.Errorf("QA_ENV=%s: New = %v, want ErrHostModeInProd", env, err)
		}
	}
	// A sandbox built while the environment was still dev must refuse to Start once it turns prod.
	cur := "dev"
	sb, err := NewHost(Options{Getenv: func(k string) string {
		if k == EnvQAEnv {
			return cur
		}
		return ""
	}})
	if err != nil {
		t.Fatal(err)
	}
	cur = "prod"
	if _, err := sb.Start(context.Background(), common.SandboxSpec{}); !errors.Is(err, ErrHostModeInProd) {
		t.Errorf("Start in prod = %v, want ErrHostModeInProd", err)
	}
	for _, env := range []string{"", "dev", "staging"} {
		if _, err := NewHost(Options{Getenv: envOf(map[string]string{EnvQAEnv: env})}); err != nil {
			t.Errorf("QA_ENV=%q: NewHost = %v, want nil", env, err)
		}
	}
}

func TestSandbox_newSelectsTheKind(t *testing.T) {
	sb, err := New(Options{Getenv: envOf(map[string]string{EnvKind: "host"})})
	if err != nil || sb == nil {
		t.Fatalf("host: %v", err)
	}
	if _, ok := sb.(*hostSandbox); !ok {
		t.Errorf("QA_SANDBOX_KIND=host built %T", sb)
	}
	sb, err = New(Options{Getenv: envOf(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sb.(*dockerSandbox); !ok {
		t.Errorf("default kind built %T, want docker", sb)
	}
	for _, kind := range []string{"k8s-job", "forge", "nonsense"} {
		if _, err := New(Options{Getenv: envOf(map[string]string{EnvKind: kind})}); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("QA_SANDBOX_KIND=%s: New = %v, want ErrInvalid", kind, err)
		}
	}
	v, err := NewPort(context.Background(), envOf(map[string]string{EnvKind: "host"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := v.(ports.Sandbox); !ok {
		t.Errorf("NewPort built %T, which is not a ports.Sandbox", v)
	}
}

func TestFake_AC6_recordsExecAndReturnsScriptedResults(t *testing.T) {
	f := NewFake().OnExec("go test", common.ExecOutput{ExitCode: 0, Stdout: "ok example.com/x 0.01s"})
	s, err := f.Start(context.Background(), common.SandboxSpec{Image: "skill-go"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Exec(context.Background(), []string{"go", "test", "./..."}, common.ExecOptions{})
	if err != nil || !strings.Contains(out.Stdout, "ok") {
		t.Fatalf("scripted Exec = %+v, %v", out, err)
	}
	calls := f.CallsTo("Exec")
	if len(calls) != 1 || calls[0].Args[0] != "go test ./..." {
		t.Errorf("recorded Exec calls = %+v", calls)
	}
}

func TestFake_AC6_conformance(t *testing.T) {
	portstest.SandboxSuite(t, func() ports.Sandbox { return NewFake() })
}

func TestHost_AC6_conformance(t *testing.T) {
	portstest.SandboxSuite(t, func() ports.Sandbox {
		sb, err := NewHost(Options{})
		if err != nil {
			t.Fatal(err)
		}
		return closing{sb, t}
	})
}

// gitServer serves a repository over smart HTTP, with basic auth, so the token
// path of Start can be exercised without a network.
func gitServer(t *testing.T, repo, user, token string, seen *[]string) string {
	t.Helper()
	backend, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	execPath, err := exec.Command(backend, "--exec-path").Output()
	if err != nil {
		t.Skip("git --exec-path failed")
	}
	cgiPath := strings.TrimSpace(string(execPath)) + "/git-http-backend"
	if _, err := os.Stat(cgiPath); err != nil {
		t.Skip("git-http-backend not installed")
	}
	h := &cgi.Handler{Path: cgiPath, Env: []string{"GIT_PROJECT_ROOT=" + repo + "/..", "GIT_HTTP_EXPORT_ALL=1"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		*seen = append(*seen, u+":"+p)
		if !ok || u != user || p != token {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestHost_gitTokenIsInjectedAsAFileAndRemoved(t *testing.T) {
	repo := fixtureRepo(t)
	var seen []string
	base := gitServer(t, repo, "x-access-token", "short-lived-token", &seen)
	var asked string
	opts := Options{GitToken: func(_ context.Context, u string) (string, error) { asked = u; return "short-lived-token", nil }}
	url := base + "/go-service"
	s := startHost(t, context.Background(), opts, common.SandboxSpec{RepoURL: url, Ref: "main", WriteScope: testsOnly()})
	if asked != url {
		t.Errorf("token source asked for %q, want %q", asked, url)
	}
	if got := mustRead(t, s, "src/main.go"); !strings.Contains(got, "func Add") {
		t.Errorf("clone over http did not produce the repo: %q", got)
	}
	if len(seen) == 0 || seen[len(seen)-1] != "x-access-token:short-lived-token" {
		t.Errorf("credentials seen by the server = %v", seen)
	}
	if entries, _ := os.ReadDir(s.b.secretDir()); len(entries) != 0 {
		t.Errorf("secret files left after the clone: %v", entries)
	}
	if out, _ := s.Exec(context.Background(), []string{"git", "config", "--get-regexp", "token"}, common.ExecOptions{}); strings.Contains(out.Stdout, "short-lived") {
		t.Errorf("token reached git config: %q", out.Stdout)
	}
	if out, _ := s.Exec(context.Background(), []string{"sh", "-c", "env"}, common.ExecOptions{}); strings.Contains(out.Stdout, "short-lived") {
		t.Errorf("token reached the environment: %q", out.Stdout)
	}
}

func TestHost_gitTokenFailuresAreReported(t *testing.T) {
	sb, _ := NewHost(Options{GitToken: func(context.Context, string) (string, error) { return "", errors.New("scm down") }})
	if _, err := sb.Start(context.Background(), common.SandboxSpec{RepoURL: "https://example.invalid/r.git"}); err == nil || !strings.Contains(err.Error(), "scm down") {
		t.Errorf("Start = %v, want the token source's error", err)
	}
}

func TestScopePolicy_decisions(t *testing.T) {
	p := ScopePolicy(common.WriteScope{Allow: []string{"tests/**", "docs/*.md"}, Deny: []string{"tests/golden/**"}}, []string{"proxy.golang.org", "*.corp.example"})
	cases := []struct {
		in     common.PolicyInput
		allow  bool
		reason string
	}{
		{common.PolicyInput{Kind: "write", Path: "tests/a_test.go"}, true, ""},
		{common.PolicyInput{Kind: "write", Path: "docs/a.md"}, true, ""},
		{common.PolicyInput{Kind: "write", Path: "docs/sub/a.md"}, false, "outside_write_scope"},
		{common.PolicyInput{Kind: "write", Path: "src/main.go"}, false, "outside_write_scope: src/main.go"},
		{common.PolicyInput{Kind: "write", Path: "tests/golden/x.json"}, false, "path_denied"},
		{common.PolicyInput{Kind: "write", Path: "tests/a.go", RealPath: "src/main.go"}, false, "outside_write_scope: src/main.go"},
		{common.PolicyInput{Kind: "write", Path: "tests/a.go", RealPath: "../x"}, false, "outside_workspace"},
		{common.PolicyInput{Kind: "write", Path: "/etc/passwd"}, false, "outside_workspace"},
		{common.PolicyInput{Kind: "delete", Path: "tests/.git/config"}, false, "git_dir_is_read_only"},
		{common.PolicyInput{Kind: "write", Path: ".git/hooks/pre-commit"}, false, "git_dir_is_read_only"},
		{common.PolicyInput{Kind: "write"}, false, "no_path"},
		{common.PolicyInput{Kind: "exec", Command: "go", Argv: []string{"go", "test"}}, true, ""},
		{common.PolicyInput{Kind: "exec"}, false, "no_command"},
		{common.PolicyInput{Kind: "network", Host: "proxy.golang.org"}, true, ""},
		{common.PolicyInput{Kind: "network", Host: "a.corp.example"}, true, ""},
		{common.PolicyInput{Kind: "network", Host: "example.com"}, false, "host_not_allowed"},
		{common.PolicyInput{Kind: "teleport"}, false, "unknown_kind"},
	}
	for _, c := range cases {
		d, err := p.Evaluate(context.Background(), c.in)
		if err != nil {
			t.Fatal(err)
		}
		if d.Allow != c.allow {
			t.Errorf("%+v: allow = %v, want %v (%v)", c.in, d.Allow, c.allow, d.Reasons)
		}
		if !c.allow && !strings.Contains(strings.Join(d.Reasons, ";"), c.reason) {
			t.Errorf("%+v: reasons %v lack %q", c.in, d.Reasons, c.reason)
		}
	}
	if d, _ := ScopePolicy(common.WriteScope{}, nil).Evaluate(context.Background(), common.PolicyInput{Kind: "write", Path: "tests/a.go"}); d.Allow {
		t.Error("an empty scope must allow nothing")
	}
}

func TestGlobMatch(t *testing.T) {
	for _, c := range []struct {
		pat, name string
		want      bool
	}{
		{"tests/**", "tests/a/b.go", true},
		{"tests/**", "tests", false},
		{"**/*.xml", "a.xml", true},
		{"**/*.xml", "a/b/c.xml", true},
		{"out/*.xml", "out/a/b.xml", false},
		{"a?c", "abc", true},
		{"a?c", "a/c", false},
		{"x.go", "xzgo", false},
	} {
		if got := globMatch(c.pat, c.name); got != c.want {
			t.Errorf("globMatch(%q, %q) = %v", c.pat, c.name, got)
		}
	}
}
