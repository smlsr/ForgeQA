package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ProxyKeyPlaceholder is the value the agent CLIs get where they expect an API
// key, in a config file (the sandbox refuses key-like environment variables).
// It is not a credential: the model proxy replaces it with the real one.
const ProxyKeyPlaceholder = "qa-model-proxy"

// Options configures the CLI and forge adapters.
type Options struct {
	// ProxyURL is the model proxy endpoint inside the sandbox. Required by the
	// CLI adapters.
	ProxyURL string
	// Model is the logical model; default qa-author.
	Model string
	// Env is extra non-secret environment for the agent process. A name that
	// looks like a credential is refused.
	Env map[string]string
	// TimeoutSec bounds the agent process; default 1800.
	TimeoutSec int
	// Agent runs the job for the forge adapter.
	Agent AgentClient
	// Script scripts the fake adapter.
	Script Script
}

func (o Options) model() string {
	if o.Model != "" {
		return o.Model
	}
	return ModelName
}

func (o Options) timeout() int {
	if o.TimeoutSec > 0 {
		return o.TimeoutSec
	}
	return 1800
}

// New returns the adapter for kind.
func New(kind string, opts Options) (Harness, error) {
	switch kind {
	case KindOpenCodeLocal:
		return newCLI(kind, opts, opencodePlan)
	case KindCursorCLI:
		return newCLI(kind, opts, cursorPlan)
	case KindClaudeCodeCLI:
		return newCLI(kind, opts, claudePlan)
	case KindForge:
		if opts.Agent == nil {
			return nil, fmt.Errorf("%w: the forge harness needs an AgentClient", ports.ErrInvalid)
		}
		return &forgeHarness{opts: opts}, nil
	case KindFake:
		return NewFake(opts.Script), nil
	}
	return nil, fmt.Errorf("%w: unknown harness %q", ports.ErrInvalid, kind)
}

// Kinds lists every harness kind New accepts.
func Kinds() []string {
	return []string{KindOpenCodeLocal, KindCursorCLI, KindClaudeCodeCLI, KindForge, KindFake}
}

// AgentClient runs a coding agent for the forge adapter (Forge's sandbox-agent
// with its OpenCode harness, F-001).
type AgentClient interface {
	// RunAgent runs job inside session and returns what it spent.
	RunAgent(ctx context.Context, session ports.Session, job AgentJob) (Usage, error)
}

// AgentJob is the work sandbox-agent runs.
type AgentJob struct {
	Task  common.HarnessTask
	Model string
	// ResultPath is where the agent writes its result.
	ResultPath string
}

type forgeHarness struct{ opts Options }

var _ Harness = (*forgeHarness)(nil)

// Run implements ports.Harness.
func (h *forgeHarness) Run(ctx context.Context, session ports.Session, task common.HarnessTask) (common.HarnessResult, error) {
	if err := StageBundle(ctx, session, task); err != nil {
		return common.HarnessResult{}, err
	}
	start := time.Now()
	u, err := h.opts.Agent.RunAgent(ctx, session, AgentJob{Task: task, Model: h.opts.model(), ResultPath: ResultPath})
	u.WallMs = time.Since(start).Milliseconds()
	Report(ctx, u)
	if err != nil {
		return common.HarnessResult{}, fmt.Errorf("%w: forge: %v", wrapKind(err), err)
	}
	return ReadResult(ctx, session)
}

// wrapKind keeps a policy denial recognizable and maps everything else to
// ErrHarnessFailed.
func wrapKind(err error) error {
	if errors.Is(err, ports.ErrPolicyDenied) {
		return ports.ErrPolicyDenied
	}
	return ErrHarnessFailed
}

// cliPlan is what one CLI needs: files to stage, the command and its env.
type cliPlan struct {
	Files map[string]string
	Argv  []string
	Env   map[string]string
}

type cliHarness struct {
	kind string
	opts Options
	plan func(o Options, task common.HarnessTask) (cliPlan, error)
}

func newCLI(kind string, opts Options, plan func(Options, common.HarnessTask) (cliPlan, error)) (Harness, error) {
	if strings.TrimSpace(opts.ProxyURL) == "" {
		return nil, fmt.Errorf("%w: %s needs the model proxy URL", ports.ErrInvalid, kind)
	}
	if err := checkEnv(opts.Env); err != nil {
		return nil, err
	}
	return &cliHarness{kind: kind, opts: opts, plan: plan}, nil
}

var credentialName = regexp.MustCompile(`(?i)(api[_-]?key|secret|token|password|credential|auth)`)

// checkEnv refuses an environment variable that looks like a credential: the
// agent gets the model proxy endpoint, never a provider key.
func checkEnv(env map[string]string) error {
	for k := range env {
		if credentialName.MatchString(k) {
			return fmt.Errorf("%w: environment variable %s looks like a credential; the harness uses the model proxy", ports.ErrInvalid, k)
		}
	}
	return nil
}

const taskPrompt = "Read " + taskFile + " and carry out the task it describes. Follow every rule in it. Write " + ResultPath + " when you are done."

// Run implements ports.Harness.
func (h *cliHarness) Run(ctx context.Context, session ports.Session, task common.HarnessTask) (common.HarnessResult, error) {
	plan, err := h.plan(h.opts, task)
	if err != nil {
		return common.HarnessResult{}, err
	}
	if err := StageBundle(ctx, session, task); err != nil {
		return common.HarnessResult{}, err
	}
	for _, p := range sortedKeys(plan.Files) {
		if err := session.WriteFile(ctx, p, []byte(plan.Files[p])); err != nil {
			return common.HarnessResult{}, fmt.Errorf("harness: stage %s: %w", p, err)
		}
	}
	env := map[string]string{}
	for k, v := range h.opts.Env {
		env[k] = v
	}
	for k, v := range plan.Env {
		env[k] = v
	}
	start := time.Now()
	out, err := session.Exec(ctx, plan.Argv, common.ExecOptions{Env: env, TimeoutSec: h.opts.timeout()})
	u := parseUsage(out.Stdout)
	u.WallMs = time.Since(start).Milliseconds()
	Report(ctx, u)
	if err != nil {
		return common.HarnessResult{}, err
	}
	if out.ExitCode != 0 {
		return common.HarnessResult{}, fmt.Errorf("%w: %s exit %d: %s", ErrHarnessFailed, h.kind, out.ExitCode, tail(out.Stderr, 400))
	}
	return ReadResult(ctx, session)
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[len(s)-n:]
	}
	return strings.ReplaceAll(s, "\n", " ")
}

func baseEnv(o Options) map[string]string {
	return map[string]string{
		"QA_MODEL_PROXY_URL": o.ProxyURL,
		"QA_MODEL":           o.model(),
		"ANTHROPIC_BASE_URL": o.ProxyURL,
		"OPENAI_BASE_URL":    o.ProxyURL,
	}
}

func mcpFromTask(task common.HarnessTask) (map[string]MCPServer, error) {
	raw, ok := task.Files[mcpFile]
	if !ok {
		return map[string]MCPServer{}, nil
	}
	var doc struct {
		Servers map[string]MCPServer `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, fmt.Errorf("harness: %s: %w", mcpFile, err)
	}
	if doc.Servers == nil {
		doc.Servers = map[string]MCPServer{}
	}
	return doc.Servers, nil
}

func opencodePlan(o Options, task common.HarnessTask) (cliPlan, error) {
	servers, err := mcpFromTask(task)
	if err != nil {
		return cliPlan{}, err
	}
	mcp := map[string]any{}
	for name, s := range servers {
		mcp[name] = map[string]any{"type": "local", "command": append([]string{s.Command}, s.Args...), "enabled": true}
	}
	cfg := map[string]any{
		"$schema": "https://opencode.ai/config.json",
		"model":   "qa-proxy/" + o.model(),
		"provider": map[string]any{"qa-proxy": map[string]any{
			"npm":     "@ai-sdk/openai-compatible",
			"options": map[string]any{"baseURL": o.ProxyURL, "apiKey": ProxyKeyPlaceholder},
			"models":  map[string]any{o.model(): map[string]any{}},
		}},
		"mcp":        mcp,
		"permission": map[string]any{"edit": "allow", "bash": "allow"},
	}
	env := baseEnv(o)
	env["OPENCODE_CONFIG"] = TaskDir + "/opencode.json"
	return cliPlan{
		Files: map[string]string{TaskDir + "/opencode.json": string(mustJSON(cfg))},
		Argv:  []string{"opencode", "run", "--model", "qa-proxy/" + o.model(), "--format", "json", "--file", taskFile, taskPrompt},
		Env:   env,
	}, nil
}

// CursorMCPPath is where cursor-agent reads project MCP servers from.
const CursorMCPPath = ".cursor/mcp.json"

func cursorPlan(o Options, task common.HarnessTask) (cliPlan, error) {
	files := map[string]string{}
	if raw, ok := task.Files[mcpFile]; ok {
		files[CursorMCPPath] = raw
	}
	return cliPlan{
		Files: files,
		Argv:  []string{"cursor-agent", "-p", taskPrompt, "--output-format", "json", "--force", "--approve-mcps", "--model", o.model()},
		Env:   baseEnv(o),
	}, nil
}

const claudeSettingsPath = TaskDir + "/claude-settings.json"

// claudePlan keeps the credential out of the environment: the settings file
// names the proxy and a key helper that prints the placeholder.
func claudePlan(o Options, task common.HarnessTask) (cliPlan, error) {
	settings := map[string]any{
		"apiKeyHelper": "echo " + ProxyKeyPlaceholder,
		"env":          map[string]string{"ANTHROPIC_BASE_URL": o.ProxyURL},
	}
	argv := []string{"claude", "-p", taskPrompt, "--output-format", "json", "--model", o.model(),
		"--permission-mode", "acceptEdits", "--allowedTools", "Read Edit Write Bash",
		"--mcp-config", mcpFile, "--settings", claudeSettingsPath}
	return cliPlan{Files: map[string]string{claudeSettingsPath: string(mustJSON(settings))}, Argv: argv, Env: baseEnv(o)}, nil
}

// InfraGlobs are the workspace paths harness adapters write for their own use.
// A caller adds them to the write scope and drops them from the diff.
func InfraGlobs() []string {
	return []string{TaskDir + "/**", ResultPath, CursorMCPPath}
}

// IsInfra reports whether p is one of the adapters' own files.
func IsInfra(p string) bool {
	return p == ResultPath || p == CursorMCPPath || strings.HasPrefix(p, TaskDir+"/")
}

// parseUsage reads the token and cost fields an agent CLI prints in its JSON
// output. It accepts one JSON document or JSON lines and keeps the last
// object that carries usage.
func parseUsage(stdout string) Usage {
	var best Usage
	try := func(raw string) {
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return
		}
		var u Usage
		var found bool
		walk(v, func(k string, val any) {
			f, ok := val.(float64)
			if !ok {
				return
			}
			switch strings.ToLower(strings.ReplaceAll(k, "_", "")) {
			case "inputtokens", "prompttokens", "tokensin":
				u.TokensIn, found = int(f), true
			case "outputtokens", "completiontokens", "tokensout":
				u.TokensOut, found = int(f), true
			case "totalcostusd", "costusd":
				u.CostUsdMicros, found = int64(math.Round(f*1e6)), true
			case "costusdmicros":
				u.CostUsdMicros, found = int64(f), true
			}
		})
		if found {
			best = u
		}
	}
	trimmed := strings.TrimSpace(stdout)
	if trimmed == "" {
		return best
	}
	try(trimmed)
	if best == (Usage{}) {
		for _, line := range strings.Split(trimmed, "\n") {
			try(strings.TrimSpace(line))
		}
	}
	return best
}

func walk(v any, fn func(k string, val any)) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fn(k, x[k])
			walk(x[k], fn)
		}
	case []any:
		for _, e := range x {
			walk(e, fn)
		}
	}
}
