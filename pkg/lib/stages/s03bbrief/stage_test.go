package s03bbrief_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/brief"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/wiring"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s03bbrief"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const fixtureDir = "../../../../fixtures/qa/go-service"

// scripted plays back steps; every Next call spends use.
type scripted struct {
	mu       sync.Mutex
	steps    []brief.Step
	use      brief.Usage
	final    brief.Brief
	finalUse brief.Usage
	calls    int
}

func (s *scripted) Next(context.Context, brief.Turn) (brief.Step, brief.Usage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if len(s.steps) == 0 {
		return brief.Step{}, s.use, brief.ErrBadAction
	}
	st := s.steps[0]
	s.steps = s.steps[1:]
	return st, s.use, nil
}

func (s *scripted) Finalize(context.Context, brief.Turn) (brief.Brief, brief.Usage, error) {
	return s.final, s.finalUse, nil
}

func tool(name string, args any) brief.Step {
	raw, _ := json.Marshal(args)
	return brief.Step{Call: &brief.ToolCall{Name: name, Args: raw}}
}

// fixtureFiles reads the files of the go-service fixture into a sandbox tree.
func fixtureFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, name := range []string{"consumer.go", "service.go", "store.go", "http.go", "Makefile", "service_test.go"} {
		raw, err := os.ReadFile(filepath.Join(fixtureDir, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(raw)
	}
	files["openapi.yaml"] = "openapi: 3.0.3\npaths:\n  /orders/{id}:\n    get:\n      operationId: getOrder\n      summary: Fetch one order\n"
	return files
}

func hos77() common.Ticket {
	t := common.Ticket{Key: "HOS-77", Source: common.TicketSourceJira, Summary: "Logger: log every consumed order", IssueType: "Story", Layer: common.LayerBackend}
	t.AcceptanceCriteria = []common.AcceptanceCriterion{
		{ID: "AC-1", Kind: common.AcKindHappy, Text: "Given an order on the stream when the consumer handles it then one structured log line carries the order id"},
		{ID: "AC-2", Kind: common.AcKindNegative, Text: "Given a malformed message when the consumer handles it then the skip is logged and the message acknowledged"},
	}
	return t
}

type scenario struct {
	ticket     common.Ticket
	researcher brief.Researcher
	opts       s03bbrief.Options
	prepare    func(t *testing.T, h *pipelinetest.Harness)
	sandbox    func(sb *fakes.Sandbox)
	project    common.ProjectConfig
	stages     []pipeline.Stage
}

type env struct {
	*pipelinetest.Harness
	store   *brief.MemStore
	sandbox *fakes.Sandbox
}

func run(t *testing.T, sc scenario) *env {
	t.Helper()
	e := &env{store: brief.NewMemStore()}
	sc.opts.Store = e.store
	sc.opts.Researcher = sc.researcher
	stage, err := s03bbrief.New(sc.opts)
	if err != nil {
		t.Fatal(err)
	}
	tk := sc.ticket
	if tk.Key == "" {
		tk = hos77()
	}
	o := pipelinetest.Options{Prepare: func(h *pipelinetest.Harness) {
		e.sandbox = h.Deps.Sandbox.(*fakes.Sandbox)
		e.sandbox.WithBaseFiles(fixtureFiles(t)).
			OnExec("rg", common.ExecOutput{Stdout: "consumer.go:24:func Consume(ctx context.Context, s Stream, svc *Service) error {\n"})
		if sc.sandbox != nil {
			sc.sandbox(e.sandbox)
		}
		h.Deps.Config.(*fakes.ConfigReader).Set(pipelinetest.ProjectID, sc.project, nil)
		if sc.prepare != nil {
			sc.prepare(t, h)
		}
	}}
	e.Harness = pipelinetest.RunWith(t, o, tk, append(sc.stages, stage)...)
	return e
}

func (e *env) output(t *testing.T) s03bbrief.Output {
	t.Helper()
	row, ok := e.Row(common.StageS03b)
	if !ok || row.Status != common.StageStatusOk {
		t.Fatalf("S03b row = %+v (found %v), rows %v", row, ok, e.StageIDs())
	}
	var out s03bbrief.Output
	if err := json.Unmarshal(row.Output, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func seedMemory(t *testing.T, h *pipelinetest.Harness, section common.MemorySection, body string) {
	t.Helper()
	m := h.Deps.Memory.(*fakes.Memory)
	e, err := m.Propose(context.Background(), common.MemoryEntry{ProjectID: pipelinetest.ProjectID, Section: section, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Confirm(context.Background(), e.ID, "tester"); err != nil {
		t.Fatal(err)
	}
}

func goServiceBrief() brief.Brief {
	return brief.Brief{
		EntryPoints: []string{"Consume (consumer.go:24)"},
		DataStructures: []brief.DataStructure{{
			Name: "Message", Fields: []string{"ID", "Fields"}, UsedBy: []string{"Consume", "redisStream.Read"},
		}},
		Workflows: []brief.Workflow{{
			Name: "consume an order",
			StepRefs: []brief.StepRef{
				{Symbol: "Consume", File: "consumer.go", Line: 24},
				{Symbol: "Service.Handle", File: "service.go", Line: 42},
				{Symbol: "pgStore.Save", File: "store.go", Line: 28},
			},
			Mermaid: "sequenceDiagram\n  participant S as Stream\n  S->>Consume: Read\n  Consume->>Service: Handle\n  Service->>pgStore: Save",
		}},
		Integrations:     []string{"Redis stream orders", "Postgres table orders"},
		ExistingTestRefs: []brief.TestRef{{File: "service_test.go", RelatesToAC: []string{"AC-1", "AC-2"}}},
		TestingRisks:     []string{"the consumer loop sleeps one second after a failed read"},
		HowTo: brief.HowTo{
			Build: "make build", Run: "docker compose up -d --wait", Test: "make test",
			Sources: map[string]string{"test": "memory", "run": "memory"},
		},
	}
}

func TestStage_AC1_goServiceBriefListsEntryStructureWorkflowAndMemoryHowTo(t *testing.T) {
	cfg := common.ProjectConfig{OpenAPI: []string{"openapi.yaml"}}
	r := &scripted{
		steps: []brief.Step{
			tool(brief.ToolSearch, map[string]string{"pattern": "Consume"}),
			tool(brief.ToolOpenFile, map[string]any{"path": "consumer.go", "from": 20, "to": 40}),
			tool(brief.ToolListSymbols, map[string]string{"file": "consumer.go"}),
			tool(brief.ToolReadOpenAPI, map[string]string{"operation": "getOrder"}),
			tool(brief.ToolReadMemory, map[string]any{"sections": []string{"test_commands", "build_run"}}),
			{Final: ptr(goServiceBrief())},
		},
		use: brief.Usage{TokensIn: 800, TokensOut: 100, CostUSDMicros: 90},
	}
	e := run(t, scenario{researcher: r, project: cfg, prepare: func(t *testing.T, h *pipelinetest.Harness) {
		seedMemory(t, h, common.MemorySectionTestCommands, "`make test` (go test ./...); one test: `go test -run AC2 ./...`.")
		seedMemory(t, h, common.MemorySectionBuildRun, "Build: `make build`. Run: `docker compose up -d --wait` starts redis, postgres and the service.")
		h.Deps.CodeIndex.(*fakes.CodeIndex).
			Define(common.CodeSymbol{Name: "Consume", Kind: "func", File: "consumer.go", Line: 24}).
			Define(common.CodeSymbol{Name: "Message", Kind: "type", File: "consumer.go", Line: 12})
	}})

	out := e.output(t)
	assertStepsAreInTheFixture(t, out.Workflows[0].StepRefs)
	if len(out.EntryPoints) != 1 || !strings.HasPrefix(out.EntryPoints[0], "Consume") {
		t.Errorf("entryPoints = %v, want the consumer", out.EntryPoints)
	}
	if len(out.DataStructures) != 1 || out.DataStructures[0].Name != "Message" || len(out.DataStructures[0].Fields) != 2 {
		t.Errorf("dataStructures = %+v, want the stream message with its fields", out.DataStructures)
	}
	if len(out.Workflows) != 1 || len(out.Workflows[0].StepRefs) < 3 || len(out.Workflows[0].Steps) < 3 {
		t.Fatalf("workflows = %+v, want one with at least three symbol steps", out.Workflows)
	}
	for _, s := range out.Workflows[0].StepRefs {
		if s.Symbol == "" || s.File == "" || s.Line == 0 {
			t.Errorf("step %+v lacks symbol, file or line", s)
		}
	}
	if !strings.HasPrefix(out.Workflows[0].Mermaid, "sequenceDiagram") {
		t.Errorf("mermaid = %q", out.Workflows[0].Mermaid)
	}
	if out.HowTo.Test != "make test" || out.HowTo.Sources["test"] != "memory" {
		t.Errorf("howTo = %+v, want make test sourced from memory", out.HowTo)
	}
	if out.Truncated || out.IntegrityNote != "" || len(out.ExistingTests) != 1 {
		t.Errorf("truncated %v, note %q, tests %v", out.Truncated, out.IntegrityNote, out.ExistingTests)
	}

	row, _ := e.store.ByRun(context.Background(), pipelinetest.ProjectID, pipelinetest.RunID)
	if row == nil || row.HowTo.Test != "make test" || e.store.Rows() != 1 {
		t.Fatalf("qa_code_briefs row = %+v (rows %d)", row, e.store.Rows())
	}
	if u := e.store.UsageOf(pipelinetest.ProjectID, pipelinetest.RunID); u.TokensIn != 6*800 || u.TokensOut != 6*100 {
		t.Errorf("saved usage = %+v", u)
	}

	sess := e.sandbox.CallsTo("Start")
	if len(sess) != 1 {
		t.Fatalf("sandbox starts = %d", len(sess))
	}
	if err := jsonschema.Validate("stage-S03b", []byte(mustRow(t, e).Output)); err != nil {
		t.Errorf("the stage output must satisfy schemas/stage-S03b.json: %v", err)
	}
	if got := e.Deps.BundleWriter.(*fakes.BundleWriter).CallsTo("PutStage"); len(got) != 1 || got[0].Args[1] != s03bbrief.BundleName {
		t.Errorf("bundle writes = %+v", got)
	}
	ledger := e.Deps.LedgerSink.(*fakes.LedgerSink).Entries()
	if len(ledger) != 1 || ledger[0].Stage != common.StageS03b || ledger[0].TokensIn != 4800 || ledger[0].WallMs < 0 {
		t.Errorf("ledger = %+v", ledger)
	}
	if row := mustRow(t, e); row.CostUsdMicros != 6*90 {
		t.Errorf("stage cost = %d", row.CostUsdMicros)
	}
}

// assertStepsAreInTheFixture keeps the scripted brief honest: every step names
// a line of the go-service fixture that really declares the symbol.
func assertStepsAreInTheFixture(t *testing.T, steps []brief.StepRef) {
	t.Helper()
	files := fixtureFiles(t)
	for _, s := range steps {
		lines := strings.Split(files[s.File], "\n")
		name := s.Symbol[strings.LastIndex(s.Symbol, ".")+1:]
		if s.Line < 1 || s.Line > len(lines) || !strings.Contains(lines[s.Line-1], "func ") || !strings.Contains(lines[s.Line-1], name+"(") {
			t.Errorf("step %+v does not point at a declaration of %s in the fixture", s, name)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func mustRow(t *testing.T, e *env) common.StageResult {
	t.Helper()
	r, ok := e.Row(common.StageS03b)
	if !ok {
		t.Fatal("no S03b row")
	}
	return r
}

func TestStage_AC1_theSandboxIsReadOnlyAtTheRunsRef(t *testing.T) {
	repo := "https://bitbucket.org/ttec-digital-ip/hos-forgeqa"
	tk := hos77()
	tk.ForgeRepo = &repo
	var started common.SandboxSpec
	deps := pipelineDeps(t)
	deps.Sandbox = specSpy{Sandbox: fakes.NewSandbox().WithBaseFiles(fixtureFiles(t)), got: &started}
	stage, err := s03bbrief.New(s03bbrief.Options{
		Store: brief.NewMemStore(), Image: "skill-go",
		Researcher: &scripted{steps: []brief.Step{{Final: ptr(goServiceBrief())}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run := &common.Run{ID: "r-1", ProjectID: "p-hos", TicketRef: "HOS-77", Ref: &common.RunRef{Branch: "main", Commit: "abc123"}}
	rc := &pipeline.RunContext{Run: run, Ticket: &tk, Adapters: deps, Logger: zerolog.Nop()}
	if _, err := stage.Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if !started.ReadOnly || started.Image != "skill-go" || started.RepoURL != repo || started.Ref != "abc123" ||
		len(started.WriteScope.Allow) != 0 || started.TimeoutMin != 12 {
		t.Errorf("sandbox spec = %+v, want read-only at the commit, no write scope, 10+2 minutes", started)
	}

	run.Ref = &common.RunRef{Branch: "feature/x"}
	rc.Ticket = &tk
	stage, _ = s03bbrief.New(s03bbrief.Options{
		Store: brief.NewMemStore(), Researcher: &scripted{steps: []brief.Step{{Final: ptr(goServiceBrief())}}},
		Repo: func(context.Context, *pipeline.RunContext) (s03bbrief.RepoRef, error) {
			return s03bbrief.RepoRef{URL: "file:///repo", Ref: "v1"}, nil
		},
	})
	if _, err := stage.Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if started.RepoURL != "file:///repo" || started.Ref != "v1" || started.Image != s03bbrief.DefaultImage {
		t.Errorf("sandbox spec with a Repo hook = %+v", started)
	}
}

func pipelineDeps(t *testing.T) ports.Deps {
	t.Helper()
	deps, err := wiring.Build(context.Background(), wiring.Options{
		Getenv:   func(k string) string { return map[string]string{wiring.EnvVar: wiring.EnvDev}[k] },
		Required: ports.Kinds(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return deps
}

type specSpy struct {
	ports.Sandbox
	got *common.SandboxSpec
}

func (s specSpy) Start(ctx context.Context, spec common.SandboxSpec) (ports.Session, error) {
	*s.got = spec
	return s.Sandbox.Start(ctx, spec)
}

func TestStage_AC2_deniedWriteStillCompletes(t *testing.T) {
	r := &scripted{steps: []brief.Step{
		tool(brief.ToolWriteFile, map[string]string{"path": "service_test.go", "content": "package main"}),
		{Final: ptr(goServiceBrief())},
	}}
	e := run(t, scenario{researcher: r})
	out := e.output(t)
	if !strings.Contains(out.IntegrityNote, "service_test.go") {
		t.Errorf("integrityNote = %q, want the denied path", out.IntegrityNote)
	}
	if len(out.EntryPoints) == 0 {
		t.Error("the brief must still be complete")
	}
	files := e.sandbox.CallsTo("WriteFile")
	if len(files) != 1 {
		t.Fatalf("the write must reach the sandbox once to be denied, got %d", len(files))
	}
	row, _ := e.store.ByRun(context.Background(), pipelinetest.ProjectID, pipelinetest.RunID)
	if row == nil || row.IntegrityNote == "" {
		t.Errorf("the stored brief must carry the note: %+v", row)
	}
}

func TestStage_AC3_ledgerStaysWithinBudgetPlusOneFinalCall(t *testing.T) {
	r := &scripted{
		steps:    []brief.Step{tool(brief.ToolSearch, map[string]string{"pattern": "a"}), tool(brief.ToolSearch, map[string]string{"pattern": "b"}), tool(brief.ToolSearch, map[string]string{"pattern": "c"}), tool(brief.ToolSearch, map[string]string{"pattern": "d"})},
		use:      brief.Usage{TokensIn: 500, TokensOut: 100},
		final:    brief.Brief{EntryPoints: []string{"Consume (consumer.go:24)"}},
		finalUse: brief.Usage{TokensIn: 250, TokensOut: 50},
	}
	e := run(t, scenario{researcher: r, project: common.ProjectConfig{Brief: &common.BriefConfig{MaxTokens: 2000}}})
	out := e.output(t)
	if !out.Truncated {
		t.Fatalf("truncated = false, output %+v", out)
	}
	ledger := e.Deps.LedgerSink.(*fakes.LedgerSink).Entries()
	if len(ledger) != 1 {
		t.Fatalf("ledger = %+v", ledger)
	}
	got := ledger[0].TokensIn + ledger[0].TokensOut
	if want := 2000 + 300; got > want {
		t.Errorf("ledger tokens = %d, want at most %d (budget plus one final call)", got, want)
	}
	if out.Tokens != got {
		t.Errorf("brief tokens %d != ledger %d", out.Tokens, got)
	}
}

func TestStage_AC4_unknownRunBlocksAnACAndAsksTheClarificationPort(t *testing.T) {
	b := goServiceBrief()
	b.HowTo.Run, b.HowTo.Sources = "", map[string]string{"test": "memory"}
	r := &scripted{steps: []brief.Step{{Final: &b}}}
	e := run(t, scenario{researcher: r, prepare: func(t *testing.T, h *pipelinetest.Harness) {
		seedMemory(t, h, common.MemorySectionTestCommands, "`make test` (go test ./...)")
	}})
	out := e.output(t)

	if out.HowTo.Run != "" || out.HowTo.Sources["run"] != "unknown" {
		t.Errorf("howTo = %+v", out.HowTo)
	}
	qs := out.BlockingQuestions()
	if len(qs) != 1 || qs[0].Why == "" || len(qs[0].Blocks) != 2 {
		t.Fatalf("unknownQuestions = %+v, want one with why and blocks", out.UnknownQuestions)
	}
	if len(out.Unknowns) != 1 || out.Unknowns[0] != qs[0].Text {
		t.Errorf("unknowns = %v", out.Unknowns)
	}

	clar := e.Deps.Clarify.(*fakes.Clarify)
	reqs := clar.CallsTo("Request")
	if len(reqs) != 1 || reqs[0].Args[1] != string(common.StageS03b) {
		t.Fatalf("the clarification port was asked %+v", reqs)
	}
	if out.ClarificationID == "" {
		t.Error("the stage output must carry the clarification id")
	}
	if state := e.CurrentRun().Status; state == common.RunStatusAwaiting {
		t.Error("S03b must not park the run: S06 owns the wait")
	}
}

func TestStage_AC4_aQuestionWithoutBlocksIsNotAskedButStaysAnUnknown(t *testing.T) {
	b := goServiceBrief()
	b.UnknownQuestions = []brief.Question{{Text: "Is the stream trimmed?", Why: "affects replay"}}
	r := &scripted{steps: []brief.Step{{Final: &b}}}
	e := run(t, scenario{researcher: r})
	out := e.output(t)
	if len(out.Unknowns) != 1 || out.ClarificationID != "" {
		t.Errorf("unknowns %v, clarification %q", out.Unknowns, out.ClarificationID)
	}
	if got := e.Deps.Clarify.(*fakes.Clarify).CallsTo("Request"); len(got) != 0 {
		t.Errorf("clarification requests = %+v, want none", got)
	}
}

func TestStage_AC4_aFailingClarificationPortFailsTheStageAfterTheBriefIsStored(t *testing.T) {
	b := goServiceBrief()
	b.HowTo.Run = ""
	r := &scripted{steps: []brief.Step{{Final: &b}}}
	e := run(t, scenario{researcher: r, prepare: func(t *testing.T, h *pipelinetest.Harness) {
		h.Deps.Clarify.(*fakes.Clarify).FailWith("Request", errors.New("clarify down"))
	}})
	row := mustRow(t, e)
	if row.Status != common.StageStatusFail {
		t.Fatalf("status = %s", row.Status)
	}
	if e.store.Rows() != 1 {
		t.Error("the brief must be stored before the clarification is asked, so a retry does not research again")
	}
}

func TestStage_AC5_aRetryReusesTheStoredBriefAndDoesNotResearchAgain(t *testing.T) {
	r := &scripted{steps: []brief.Step{{Final: ptr(goServiceBrief())}}}
	e := run(t, scenario{researcher: r})
	e.output(t)
	if r.calls != 1 {
		t.Fatalf("researcher calls = %d", r.calls)
	}
	stage, err := s03bbrief.New(s03bbrief.Options{Store: e.store, Researcher: r})
	if err != nil {
		t.Fatal(err)
	}
	rc := &pipeline.RunContext{Run: &common.Run{ID: pipelinetest.RunID, ProjectID: pipelinetest.ProjectID, TicketRef: "HOS-77"}, Ticket: ptr(hos77()), Adapters: e.Deps, Logger: zerolog.Nop()}
	out, err := stage.Run(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	if r.calls != 1 || e.sandbox.Sessions() != 1 {
		t.Errorf("researcher calls %d, sandbox sessions %d: a retry must not research again", r.calls, e.sandbox.Sessions())
	}
	if o, ok := out.Output.(s03bbrief.Output); !ok || o.HowTo.Test != "make test" {
		t.Errorf("output = %+v", out.Output)
	}
}

func TestStage_AC5_skipConditions(t *testing.T) {
	never := func(context.Context, string) (bool, error) { return false, nil }
	r := &scripted{}

	e := run(t, scenario{researcher: r, opts: s03bbrief.Options{Enabled: never}})
	row := mustRow(t, e)
	if row.Status != common.StageStatusSkipped || !strings.Contains(string(row.Output), s03bbrief.ReasonDisabled) {
		t.Errorf("brief.enabled=false: row %s %s", row.Status, row.Output)
	}

	pr := hos77()
	pr.Source = common.TicketSourcePr
	e = run(t, scenario{ticket: pr, researcher: r})
	row = mustRow(t, e)
	if row.Status != common.StageStatusSkipped || !strings.Contains(string(row.Output), s03bbrief.ReasonKickedBack) {
		t.Errorf("synthesized PR ticket that S01 did not pass: row %s %s", row.Status, row.Output)
	}

	if r.calls != 0 || e.sandbox.Sessions() != 0 || e.store.Rows() != 0 {
		t.Errorf("a skipped stage must cost nothing: researcher %d, sandboxes %d, rows %d", r.calls, e.sandbox.Sessions(), e.store.Rows())
	}
	if got := e.Deps.LedgerSink.(*fakes.LedgerSink).Entries(); len(got) != 0 {
		t.Errorf("ledger = %+v", got)
	}
}

func TestStage_AC5_aPRTicketThatPassedS01IsBriefed(t *testing.T) {
	pr := hos77()
	pr.Source = common.TicketSourcePr
	s01 := okStage{id: common.StageS01, out: map[string]any{"passed": true, "score": 1.0}}
	r := &scripted{steps: []brief.Step{{Final: ptr(goServiceBrief())}}}
	e := run(t, scenario{ticket: pr, researcher: r, stages: []pipeline.Stage{s01}})
	e.output(t)
}

type okStage struct {
	id  common.StageID
	out any
}

func (o okStage) ID() common.StageID { return o.id }
func (o okStage) Run(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
	return pipeline.StageOutput{Output: o.out}, nil
}

func TestStage_AC5_failuresAreStageFailures(t *testing.T) {
	cases := map[string]scenario{
		"researcher gives up": {researcher: &scripted{}},
		"sandbox will not start": {researcher: &scripted{}, prepare: func(t *testing.T, h *pipelinetest.Harness) {
			h.Deps.Sandbox.(*fakes.Sandbox).FailWith("Start", errors.New("no docker"))
		}},
		"store down": {researcher: &scripted{steps: []brief.Step{{Final: ptr(goServiceBrief())}}}, opts: s03bbrief.Options{Enabled: func(context.Context, string) (bool, error) {
			return true, errors.New("settings unavailable")
		}}},
	}
	for name, sc := range cases {
		t.Run(name, func(t *testing.T) {
			e := run(t, sc)
			if row := mustRow(t, e); row.Status != common.StageStatusFail {
				t.Errorf("status = %s, want fail", row.Status)
			}
			if e.store.Rows() != 0 {
				t.Error("nothing may be stored for a failed stage")
			}
		})
	}
	if _, err := s03bbrief.New(s03bbrief.Options{}); err == nil {
		t.Error("New without a store must fail")
	}
}

func TestStage_AC5_theModelResearcherIsTheDefault(t *testing.T) {
	e := run(t, scenario{})
	row := mustRow(t, e)
	// The fake router answers {} to a schema request: not an action, so the
	// default researcher gives up after three bad answers and the stage fails.
	if row.Status != common.StageStatusFail {
		t.Fatalf("status = %s", row.Status)
	}
	calls := e.Deps.Models.(*fakes.Models).CallsTo("Complete")
	if len(calls) != 3 || calls[0].Args[0] != "qa-researcher" {
		t.Errorf("model calls = %+v, want three to qa-researcher", calls)
	}
	if e.sandbox.Sessions() != 1 {
		t.Errorf("sandbox sessions = %d", e.sandbox.Sessions())
	}
}
