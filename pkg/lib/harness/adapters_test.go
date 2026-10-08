package harness

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const proxy = "http://127.0.0.1:4010"

// recordedCLI replays what a CLI printed: it writes RESULT.json like the agent
// and prints a usage document.
func recordedCLI(stdout string, exit int, writeResult bool) func(*memSession, []string) common.ExecOutput {
	return func(s *memSession, _ []string) common.ExecOutput {
		if writeResult {
			s.put("RESULT.json", `{"summary":"recorded run","testsAdded":["tests/redis/retention_ac1_test.go"]}`)
		}
		return common.ExecOutput{ExitCode: exit, Stdout: stdout, Stderr: "boom: secret prompt text that is long"}
	}
}

func task(t *testing.T) common.HarnessTask {
	t.Helper()
	tk, err := BuildTask(baseInput(skill("redis-inject", "# Redis", []string{"playwright-mcp"})))
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestHarness_AC6_cliAdaptersRunTheirCLIAndReportUsage(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "sk-host-secret-value")
	t.Setenv("OPENAI_API_KEY", "sk-host-secret-value")
	const usageJSON = `{"type":"result","total_cost_usd":0.0125,"usage":{"input_tokens":1200,"output_tokens":340}}`
	tests := []struct {
		kind    string
		binary  string
		want    []string
		staged  string
		envName string
	}{
		{KindOpenCodeLocal, "opencode", []string{"run", "--model", "qa-proxy/qa-author", "--file", ".qa-task/TASK.md"}, ".qa-task/opencode.json", "OPENCODE_CONFIG"},
		{KindCursorCLI, "cursor-agent", []string{"-p", "--force", "--model", "qa-author"}, ".cursor/mcp.json", "QA_MODEL_PROXY_URL"},
		{KindClaudeCodeCLI, "claude", []string{"-p", "--output-format", "json", "--mcp-config", ".qa-task/mcp.json", "--settings"}, ".qa-task/claude-settings.json", "QA_MODEL_PROXY_URL"},
	}
	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			h, err := New(tc.kind, Options{ProxyURL: proxy})
			if err != nil {
				t.Fatal(err)
			}
			s := newMemSession()
			s.onExec = recordedCLI(usageJSON, 0, true)
			ctx, meter := WithMeter(context.Background())
			res, err := h.Run(ctx, s, task(t))
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if res.Summary != "recorded run" || len(res.TestsAdded) != 1 {
				t.Errorf("result = %+v", res)
			}
			call := s.lastExec()
			if call.Argv[0] != tc.binary {
				t.Errorf("binary = %q, want %q", call.Argv[0], tc.binary)
			}
			line := strings.Join(call.Argv, " ")
			for _, w := range tc.want {
				if !strings.Contains(line, w) {
					t.Errorf("argv %q lacks %q", line, w)
				}
			}
			if _, ok := call.Opts.Env[tc.envName]; !ok {
				t.Errorf("env lacks %s: %v", tc.envName, call.Opts.Env)
			}
			if !has(s.paths(), tc.staged) {
				t.Errorf("session lacks staged file %s: %v", tc.staged, s.paths())
			}
			if !has(s.paths(), ".qa-task/skills/redis-inject/SKILL.md") {
				t.Errorf("task bundle was not staged: %v", s.paths())
			}
			for k, v := range call.Opts.Env {
				if strings.Contains(v, "sk-host-secret-value") {
					t.Errorf("env %s carries the host provider key", k)
				}
			}
			if got := call.Opts.Env["ANTHROPIC_BASE_URL"]; got != proxy {
				t.Errorf("ANTHROPIC_BASE_URL = %q, want the proxy %q", got, proxy)
			}
			for k := range call.Opts.Env {
				if credentialName.MatchString(k) {
					t.Errorf("env %s looks like a credential; the sandbox would refuse it", k)
				}
			}
			if u := meter.Usage(); u.TokensIn != 1200 || u.TokensOut != 340 || u.CostUsdMicros != 12500 {
				t.Errorf("usage = %+v, want 1200/340/12500", u)
			}
		})
	}
}

func TestHarness_AC6_claudeSettingsNameTheProxyAndAKeyHelper(t *testing.T) {
	h, _ := New(KindClaudeCodeCLI, Options{ProxyURL: proxy})
	s := newMemSession()
	s.onExec = recordedCLI("{}", 0, true)
	if _, err := h.Run(context.Background(), s, task(t)); err != nil {
		t.Fatal(err)
	}
	cfg, _ := s.ReadFile(context.Background(), ".qa-task/claude-settings.json")
	for _, want := range []string{proxy, "echo " + ProxyKeyPlaceholder} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("claude-settings.json lacks %q:\n%s", want, cfg)
		}
	}
}

func TestHarness_AC6_opencodeConfigPointsAtTheProxyAndMountsMCP(t *testing.T) {
	h, _ := New(KindOpenCodeLocal, Options{ProxyURL: proxy})
	s := newMemSession()
	s.onExec = recordedCLI("{}", 0, true)
	if _, err := h.Run(context.Background(), s, task(t)); err != nil {
		t.Fatal(err)
	}
	cfg, _ := s.ReadFile(context.Background(), ".qa-task/opencode.json")
	for _, want := range []string{proxy, ProxyKeyPlaceholder, "mcp-server-playwright", "qa-proxy/qa-author"} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("opencode.json lacks %q:\n%s", want, cfg)
		}
	}
}

func TestHarness_AC6_cliFailureAndMissingResult(t *testing.T) {
	h, _ := New(KindClaudeCodeCLI, Options{ProxyURL: proxy})

	s := newMemSession()
	s.onExec = recordedCLI(`{"usage":{"input_tokens":5,"output_tokens":6},"total_cost_usd":0.001}`, 3, false)
	ctx, meter := WithMeter(context.Background())
	_, err := h.Run(ctx, s, task(t))
	if !errors.Is(err, ErrHarnessFailed) || !strings.Contains(err.Error(), "exit 3") {
		t.Errorf("exit 3: err = %v, want ErrHarnessFailed", err)
	}
	if meter.Usage().CostUsdMicros != 1000 {
		t.Errorf("a failed run still reports its cost, got %+v", meter.Usage())
	}

	s = newMemSession()
	s.onExec = recordedCLI("{}", 0, false)
	if _, err := h.Run(context.Background(), s, task(t)); !errors.Is(err, ErrNoResult) {
		t.Errorf("no RESULT.json: err = %v, want ErrNoResult", err)
	}
}

func TestHarness_AC6_cliNeverTakesProviderKeys(t *testing.T) {
	for _, k := range []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GITHUB_TOKEN", "client_secret", "DB_PASSWORD"} {
		if _, err := New(KindCursorCLI, Options{ProxyURL: proxy, Env: map[string]string{k: "x"}}); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("env %s: err = %v, want ErrInvalid", k, err)
		}
	}
	if _, err := New(KindCursorCLI, Options{ProxyURL: proxy, Env: map[string]string{"GOFLAGS": "-mod=mod"}}); err != nil {
		t.Errorf("a plain env var was refused: %v", err)
	}
	if _, err := New(KindOpenCodeLocal, Options{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no proxy URL: err = %v, want ErrInvalid", err)
	}
	if _, err := New("vim", Options{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown kind: err = %v", err)
	}
}

type fakeAgent struct {
	job   AgentJob
	usage Usage
	err   error
	write bool
}

func (a *fakeAgent) RunAgent(ctx context.Context, s ports.Session, job AgentJob) (Usage, error) {
	a.job = job
	if a.write {
		_ = s.WriteFile(ctx, job.ResultPath, []byte(`{"summary":"forge run"}`))
	}
	return a.usage, a.err
}

func TestHarness_AC6_forgeAdapterDelegatesToSandboxAgent(t *testing.T) {
	agent := &fakeAgent{usage: Usage{TokensIn: 7, TokensOut: 8, CostUsdMicros: 9}, write: true}
	h, err := New(KindForge, Options{Agent: agent})
	if err != nil {
		t.Fatal(err)
	}
	s := newMemSession()
	ctx, meter := WithMeter(context.Background())
	res, err := h.Run(ctx, s, task(t))
	if err != nil || res.Summary != "forge run" {
		t.Fatalf("Run = %+v, %v", res, err)
	}
	if agent.job.Model != ModelName || agent.job.ResultPath != "RESULT.json" || !has(s.paths(), ".qa-task/TASK.md") {
		t.Errorf("job = %+v, paths %v", agent.job, s.paths())
	}
	if u := meter.Usage(); u.TokensIn != 7 || u.CostUsdMicros != 9 {
		t.Errorf("usage = %+v", u)
	}

	agent.err = errors.New("agent crashed")
	if _, err := h.Run(context.Background(), newMemSession(), task(t)); !errors.Is(err, ErrHarnessFailed) {
		t.Errorf("crash: err = %v, want ErrHarnessFailed", err)
	}
	agent.err = ports.ErrPolicyDenied
	if _, err := h.Run(context.Background(), newMemSession(), task(t)); !errors.Is(err, ports.ErrPolicyDenied) {
		t.Errorf("denied: err = %v, want ErrPolicyDenied", err)
	}
	if _, err := New(KindForge, Options{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("forge without agent: err = %v", err)
	}
}

func TestHarness_AC6_fakeWritesScriptedFilesAndResult(t *testing.T) {
	f := NewFake(Script{
		Files: map[string]string{"tests/redis/retention_ac1_test.go": "package redis\n", "docs/x.md": "x"},
		Usage: Usage{TokensIn: 10, CostUsdMicros: 42},
	})
	s := newMemSession()
	s.deny = func(p string) bool { return strings.HasPrefix(p, "docs/") }
	ctx, meter := WithMeter(context.Background())
	_, err := f.Run(ctx, s, task(t))
	var de *DeniedWritesError
	if !errors.As(err, &de) || !errors.Is(err, ports.ErrPolicyDenied) || de.Paths[0] != "docs/x.md" {
		t.Fatalf("err = %v, want a DeniedWritesError naming docs/x.md", err)
	}
	if !has(s.paths(), "tests/redis/retention_ac1_test.go") || has(s.paths(), "docs/x.md") {
		t.Errorf("paths = %v: allowed file must be written, denied one must not", s.paths())
	}
	if meter.Usage().CostUsdMicros != 42 || len(f.Tasks()) != 1 {
		t.Errorf("usage %+v, tasks %d", meter.Usage(), len(f.Tasks()))
	}

	s = newMemSession()
	res, err := NewFake(Script{Files: map[string]string{"a_test.go": "x"}}).Run(context.Background(), s, task(t))
	if err != nil || len(res.TestsAdded) != 1 || res.TestsAdded[0] != "a_test.go" {
		t.Errorf("derived result = %+v, %v", res, err)
	}
	if _, err := NewFake(Script{NoResult: true}).Run(context.Background(), newMemSession(), task(t)); !errors.Is(err, ErrNoResult) {
		t.Errorf("NoResult: err = %v", err)
	}
	if h, err := New(KindFake, Options{}); err != nil || h == nil {
		t.Errorf("New(fake) = %v, %v", h, err)
	}
}

func TestHarness_AC6_parseUsageReadsJSONLinesAndSkipsNoise(t *testing.T) {
	cases := map[string]Usage{
		`{"usage":{"prompt_tokens":3,"completion_tokens":4},"cost_usd":0.5}`:                       {TokensIn: 3, TokensOut: 4, CostUsdMicros: 500000},
		"log line\n{\"event\":\"x\"}\n{\"inputTokens\":9,\"outputTokens\":1,\"costUsdMicros\":77}": {TokensIn: 9, TokensOut: 1, CostUsdMicros: 77},
		"not json at all": {},
		"":                {},
	}
	for in, want := range cases {
		if got := parseUsage(in); got != want {
			t.Errorf("parseUsage(%q) = %+v, want %+v", in, got, want)
		}
	}
	if !IsInfra("RESULT.json") || !IsInfra(".qa-task/x") || IsInfra("tests/a_test.go") || len(InfraGlobs()) != 3 {
		t.Error("infra path helpers are wrong")
	}
	if len(Kinds()) != 5 {
		t.Errorf("Kinds = %v", Kinds())
	}
	if _, ok := interface{}(ports.Harness(NewFake(Script{}))).(Harness); !ok {
		t.Error("Fake does not implement ports.Harness")
	}
}
