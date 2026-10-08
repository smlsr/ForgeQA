package s03impact

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const repoRoot = "../../../.."

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// copyTree copies src into dst, skipping dependency directories.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newRepo commits the base tree on main, then applies change on branch and commits it.
func newRepo(t *testing.T, baseSrc, branch string, change func(dir string)) string {
	t.Helper()
	requireGit(t)
	dir := t.TempDir()
	copyTree(t, baseSrc, dir)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "base")
	git(t, dir, "checkout", "-q", "-b", branch)
	change(dir)
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "change")
	return dir
}

func runOn(branch string) *common.Run {
	return &common.Run{ID: "01HRUN", ProjectID: "p-hos", TicketRef: "FQA-9", Pass: 1, Phase: common.PhaseC, Ref: &common.RunRef{Branch: branch}}
}

func ticket(summary string, acs ...string) *common.Ticket {
	t := &common.Ticket{Key: "FQA-9", Summary: summary, Why: "why", What: "what"}
	for i, a := range acs {
		t.AcceptanceCriteria = append(t.AcceptanceCriteria, common.AcceptanceCriterion{ID: "AC-" + string(rune('1'+i)), Kind: common.AcKindHappy, Text: a})
	}
	return t
}

type env struct {
	run     *common.Run
	ticket  *common.Ticket
	project *common.ProjectConfig
	deps    ports.Deps
}

func newEnv(branch string) *env {
	return &env{run: runOn(branch), ticket: ticket("change"), deps: ports.Deps{BundleWriter: fakes.NewBundleWriter()}}
}

func (e *env) runContext() *pipeline.RunContext {
	return &pipeline.RunContext{Run: e.run, Ticket: e.ticket, Project: e.project, Adapters: e.deps, Logger: zerolog.Nop()}
}

func staticAreas(rules []AreaRule) func(context.Context, string, fs.FS) ([]AreaRule, error) {
	return func(context.Context, string, fs.FS) ([]AreaRule, error) { return rules, nil }
}

func (e *env) stage(t *testing.T, opts Options) (Output, pipeline.StageOutput) {
	t.Helper()
	st, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	so, err := st.Run(context.Background(), e.runContext())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	out, ok := so.Output.(Output)
	if !ok {
		t.Fatalf("output is %T", so.Output)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := jsonschema.Validate("stage-S03", raw); err != nil {
		t.Fatalf("output does not satisfy stage-S03.json: %v\n%s", err, raw)
	}
	return out, so
}

func gitSource(dir string) Source { return GitSource{Dir: dir, BaseRef: "main"} }

func contains(list []string, want ...string) bool {
	set := map[string]bool{}
	for _, v := range list {
		set[v] = true
	}
	for _, w := range want {
		if !set[w] {
			return false
		}
	}
	return true
}

func opOf(out Output, method, path string) (string, bool) {
	for _, o := range out.Impact.APIOperations {
		if o.Method == method && o.Path == path {
			return o.Change, true
		}
	}
	return "", false
}

// stubModels answers qa-planner by what the system prompt asks for.
type stubModels struct {
	mu     sync.Mutex
	seeds  string
	areas  string
	calls  []common.ModelRequest
	failOn string
	err    error
}

func (s *stubModels) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, req)
	if s.err != nil {
		return common.ModelResponse{}, s.err
	}
	body := s.seeds
	if strings.Contains(req.System, "product areas") {
		body = s.areas
	}
	if body == "" {
		body = "{}"
	}
	return common.ModelResponse{Text: body, JSON: json.RawMessage(body), CostUsdMicros: 7}, nil
}

func (s *stubModels) Embed(context.Context, string, []string) ([][]float32, error) { return nil, nil }

func (s *stubModels) count(system string) int {
	n := 0
	for _, c := range s.calls {
		if strings.Contains(c.System, system) {
			n++
		}
	}
	return n
}

func contains2(s, sub string) bool { return strings.Contains(s, sub) }

func replaceOnce(s, from, to string) string { return strings.Replace(s, from, to, 1) }

func removeFile(t *testing.T, dir, rel string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, rel)); err != nil {
		t.Fatal(err)
	}
}
