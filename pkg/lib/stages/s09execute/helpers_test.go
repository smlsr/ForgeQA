package s09execute_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runners"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s09execute"
)

// handler decides what a command does inside a scripted session.
type handler func(s *session, argv []string, o common.ExecOptions) (common.ExecOutput, error)

type execCall struct {
	Argv       []string
	Env        map[string]string
	TimeoutSec int
}

// scripted is a ports.Sandbox whose commands are Go functions. Unlike the
// in-memory fake it lets a command write files, so evidence appears only after
// the command that makes it ran.
type scripted struct {
	mu       sync.Mutex
	h        handler
	specs    []common.SandboxSpec
	execs    []execCall
	sessions int
	failWith error
	// real, when set, runs every session in a real sandbox instead of the script.
	real ports.Sandbox
}

var sb = &scripted{}

// failStart makes the next sandbox start fail, set by a test and read by run.
var failStart error

func init() {
	ports.Register(ports.KindSandbox, "scripted", func(context.Context, func(string) string) (any, error) { return sb, nil })
}

func (s *scripted) reset(h handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.h, s.specs, s.execs, s.sessions, s.failWith, s.real = h, nil, nil, 0, nil, nil
}

func (s *scripted) calls() []execCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]execCall(nil), s.execs...)
}

func (s *scripted) started() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions
}

func (s *scripted) lastSpec() common.SandboxSpec {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.specs[len(s.specs)-1]
}

// Start implements ports.Sandbox.
func (s *scripted) Start(ctx context.Context, spec common.SandboxSpec) (ports.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.real != nil {
		return s.real.Start(ctx, spec)
	}
	if s.failWith != nil {
		return nil, s.failWith
	}
	s.sessions++
	s.specs = append(s.specs, spec)
	return &session{sb: s, files: map[string][]byte{}}, nil
}

type session struct {
	sb    *scripted
	mu    sync.Mutex
	files map[string][]byte
}

func (s *session) put(path, data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = []byte(data)
}

func (s *session) Exec(_ context.Context, argv []string, o common.ExecOptions) (common.ExecOutput, error) {
	s.sb.mu.Lock()
	s.sb.execs = append(s.sb.execs, execCall{Argv: argv, Env: o.Env, TimeoutSec: o.TimeoutSec})
	h := s.sb.h
	s.sb.mu.Unlock()
	if h == nil {
		return common.ExecOutput{}, nil
	}
	return h(s, argv, o)
}

func (s *session) WriteFile(_ context.Context, path string, data []byte) error {
	s.put(path, string(data))
	return nil
}

func (s *session) ReadFile(_ context.Context, path string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ports.ErrNotFound, path)
	}
	return d, nil
}

func (s *session) Diff(context.Context) (common.DiffResult, error) { return common.DiffResult{}, nil }

func (s *session) Collect(_ context.Context, globs []string) ([]common.SandboxArtifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var paths []string
	for p := range s.files {
		for _, g := range globs {
			if runners.GlobMatch(g, p) {
				paths = append(paths, p)
				break
			}
		}
	}
	sort.Strings(paths)
	var out []common.SandboxArtifact
	for _, p := range paths {
		out = append(out, common.SandboxArtifact{Path: p, Bytes: int64(len(s.files[p])), Data: s.files[p]})
	}
	return out, nil
}

func (s *session) Close(context.Context) error { return nil }

type fn struct {
	id  common.StageID
	run func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error)
}

func (f fn) ID() common.StageID { return f.id }
func (f fn) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	return f.run(ctx, rc)
}

// goTest is one test of a scripted `go test -json` stream.
type goTest struct {
	name   string
	status string
	out    string
}

func goEvents(pkg string, tests ...goTest) string {
	var lines []string
	ev := func(m map[string]any) {
		b, _ := json.Marshal(m)
		lines = append(lines, string(b))
	}
	failed := false
	for _, t := range tests {
		ev(map[string]any{"Action": "run", "Package": pkg, "Test": t.name})
		if t.out != "" {
			ev(map[string]any{"Action": "output", "Package": pkg, "Test": t.name, "Output": t.out})
		}
		ev(map[string]any{"Action": t.status, "Package": pkg, "Test": t.name, "Elapsed": 0.01})
		failed = failed || t.status == "fail"
	}
	last := "pass"
	if failed {
		last = "fail"
	}
	ev(map[string]any{"Action": last, "Package": pkg, "Elapsed": 0.02})
	return strings.Join(lines, "\n") + "\n"
}

const pkgName = "example.com/go-service"

// profile covers lines 10-11 of service.go and misses line 12.
const profile = "mode: set\n" + pkgName + "/service.go:10.2,11.10 2 1\n" + pkgName + "/service.go:12.2,12.30 1 0\n"

const servicePatch = "diff --git a/service.go b/service.go\n--- a/service.go\n+++ b/service.go\n@@ -9,0 +10,3 @@\n+a := 1\n+b := 2\n+c := 3\n"

func gotestSkill() common.SkillManifest {
	return common.SkillManifest{
		Key: "gotest-unit", Version: "1.0.0", Maturity: common.MaturityApproved, Title: "Go tests",
		Proves:        []common.TestKind{common.TestKindUnit, common.TestKindIntegration},
		Applicability: common.SkillApplicability{CostClass: common.CostClassLow},
		Execution:     common.SkillExecution{Runner: common.RunnerGotest, Image: "ghcr.io/forge-qa/skill-go:1", Command: "go test {targets}", TimeoutMinutes: 15, Parallelism: 1},
		EvidenceRules: common.EvidenceRules{Required: []string{"junit"}, Optional: []string{"coverage", "logs"}},
	}
}

func observabilitySkill() common.SkillManifest {
	return common.SkillManifest{
		Key: "observability-logs-metrics", Version: "1.0.0", Maturity: common.MaturityExperimental, Title: "Observability",
		Proves:        []common.TestKind{common.TestKindObservability},
		Applicability: common.SkillApplicability{CostClass: common.CostClassLow},
		Execution:     common.SkillExecution{Runner: common.RunnerCustom, Image: "ghcr.io/forge-qa/skill-go:1", Command: "observe run", TimeoutMinutes: 10, Parallelism: 1},
		EvidenceRules: common.EvidenceRules{Required: []string{"observations"}, Optional: []string{"logs", "traces", "junit"}},
	}
}

func k6Skill() common.SkillManifest {
	return common.SkillManifest{
		Key: "k6-perf", Version: "1.0.0", Maturity: common.MaturityApproved, Title: "k6",
		Proves:        []common.TestKind{common.TestKindPerf},
		Applicability: common.SkillApplicability{CostClass: common.CostClassMedium},
		Execution:     common.SkillExecution{Runner: common.RunnerK6, Image: "ghcr.io/forge-qa/skill-k6:1", Command: "k6 run", TimeoutMinutes: 10},
		EvidenceRules: common.EvidenceRules{Optional: []string{"report"}},
	}
}

func testCase(id, ac string, skill string, kind common.TestKind) common.TestCase {
	return common.TestCase{ID: id, ACIDs: []string{ac}, Kind: kind, SkillKey: skill, Environment: "local-compose", Target: "target-" + id}
}

// defaultHandler scripts the go tests and the observability command of AC-1.
func defaultHandler(s *session, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
	switch argv[0] {
	case "go":
		if len(argv) > 2 && argv[2] == "-json" { // isolated re-run
			return common.ExecOutput{Stdout: goEvents(pkgName, goTest{name: "TestService_AC1_OrderIsStored", status: "pass"}), DurationMs: 300}, nil
		}
		s.put(".qa/out/coverage.out", profile)
		return common.ExecOutput{Stdout: goEvents(pkgName, goTest{name: "TestService_AC1_OrderIsStored", status: "pass"}), DurationMs: 1200}, nil
	case "observe":
		s.put(".qa/out/observations.json", `[{"kind":"log","matched":true}]`)
		return common.ExecOutput{DurationMs: 800}, nil
	}
	return common.ExecOutput{}, nil
}

type scenario struct {
	cases   []common.TestCase
	skills  []common.SkillManifest
	envs    []common.Environment
	opts    s09execute.Options
	handler handler
	retries *int
	prepare func(h *pipelinetest.Harness)
	after   []pipeline.Stage
	// real runs the suites in a real sandbox instead of the script.
	real ports.Sandbox
}

type env struct {
	*pipelinetest.Harness
	result s09execute.Result
	status common.StageStatus
}

func plan(cases []common.TestCase) common.PlanOutput {
	p := common.PlanOutput{Plan: common.TestPlan{Cases: cases, Estimates: common.PlanEstimates{Cases: len(cases)}}}
	p.Steps = common.TestStepSet{Revision: 1, Status: "in_review", Source: "ai"}
	seen := map[string]bool{}
	for _, c := range cases {
		for _, ac := range c.ACIDs {
			if !seen[ac] {
				seen[ac] = true
				p.Steps.Steps = append(p.Steps.Steps, common.Step{ID: "s" + ac, ACID: ac, Order: len(p.Steps.Steps) + 1, Action: "do", Expected: "done", Kind: common.StepKindManual})
			}
		}
	}
	return p
}

func ticket(cases []common.TestCase) common.Ticket {
	t := common.Ticket{Key: "FQA-1", Source: common.TicketSourceJira, Summary: "A ticket", IssueType: "Story"}
	seen := map[string]bool{}
	for _, c := range cases {
		for _, ac := range c.ACIDs {
			if !seen[ac] {
				seen[ac] = true
				t.AcceptanceCriteria = append(t.AcceptanceCriteria, common.AcceptanceCriterion{ID: ac, Kind: common.AcKindHappy, Text: "Given x when y then " + ac + " holds"})
			}
		}
	}
	return t
}

func run(t *testing.T, sc scenario) *env {
	t.Helper()
	h := sc.handler
	if h == nil {
		h = defaultHandler
	}
	sb.reset(h)
	sb.failWith, sb.real = failStart, sc.real
	opts := sc.opts
	if sc.retries != nil {
		r := *sc.retries
		opts.Thresholds = func(context.Context, string) (common.Thresholds, error) { return common.Thresholds{Retries: r}, nil }
	}
	if opts.Environments == nil {
		envs := sc.envs
		opts.Environments = func(context.Context, string) ([]common.Environment, error) { return envs, nil }
	}
	stage := s09execute.New(opts)
	p := plan(sc.cases)
	s06 := fn{id: common.StageS06, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Output: p}, nil
	}}
	e := &env{}
	o := pipelinetest.Options{Prepare: func(h *pipelinetest.Harness) {
		sk := h.Deps.Skills.(*fakes.Skills)
		for _, m := range sc.skills {
			sk.Enable(pipelinetest.ProjectID, m)
		}
		if sc.prepare != nil {
			sc.prepare(h)
		}
	}}
	stages := append([]pipeline.Stage{s06, stage}, sc.after...)
	e.Harness = pipelinetest.RunWith(t, o, ticket(sc.cases), stages...)
	row, ok := e.Row(common.StageS09)
	if !ok {
		t.Fatalf("no S09 row, rows: %v", e.StageIDs())
	}
	e.status = row.Status
	if row.Status == common.StageStatusOk {
		if err := json.Unmarshal(row.Output, &e.result); err != nil {
			t.Fatalf("S09 output: %v", err)
		}
	} else {
		t.Fatalf("S09 status = %s, output %s", row.Status, row.Output)
	}
	return e
}

func (e *env) suite(t *testing.T, skill string) s09execute.Suite {
	t.Helper()
	for _, s := range e.result.Suites {
		if s.SkillKey == skill {
			return s
		}
	}
	t.Fatalf("no suite for %s in %+v", skill, e.result.Suites)
	return s09execute.Suite{}
}

func (e *env) ledger() []common.LedgerEntry {
	return e.Deps.LedgerSink.(*fakes.LedgerSink).Entries()
}

func kinds(s s09execute.Suite) []string {
	var out []string
	for _, a := range s.Artifacts {
		out = append(out, a.Kind)
	}
	sort.Strings(out)
	return out
}

func (e *env) open(t *testing.T, ref common.ArtifactRef) string {
	t.Helper()
	rc, err := e.Deps.Evidence.Open(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	b, _ := io.ReadAll(rc)
	return string(b)
}

func artifact(s s09execute.Suite, kind string) (common.ArtifactRef, bool) {
	for _, a := range s.Artifacts {
		if a.Kind == kind {
			return a, true
		}
	}
	return common.ArtifactRef{}, false
}

// health is an environment health endpoint whose status a test changes.
type health struct {
	*httptest.Server
	code atomic.Int32
	hits atomic.Int32
}

func newHealth(t *testing.T, code int) *health {
	h := &health{}
	h.code.Store(int32(code))
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		h.hits.Add(1)
		w.WriteHeader(int(h.code.Load()))
	}))
	t.Cleanup(h.Close)
	return h
}

func (h *health) environment(allowLoad bool) common.Environment {
	return common.Environment{Name: "local-compose", BaseURL: h.URL, Healthcheck: h.URL + "/healthz", Capabilities: []string{"docker"}, AllowLoad: allowLoad}
}

func TestMain(m *testing.M) { os.Exit(m.Run()) }
