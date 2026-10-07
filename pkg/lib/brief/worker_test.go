package brief_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/brief"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

func worker(t *testing.T, r brief.Researcher, lim brief.Limits) (*brief.Worker, *bytes.Buffer) {
	t.Helper()
	sb := fakes.NewSandbox().
		OnExec("rg", common.ExecOutput{Stdout: "consumer.go:24:func Consume(\n"}).
		WithBaseFiles(map[string]string{"consumer.go": "package main\n"})
	var logs bytes.Buffer
	return &brief.Worker{Researcher: r, Tools: toolbox(t, sb), Limits: lim, Logger: zerolog.New(&logs)}, &logs
}

func TestWorker_toolLoopRunsToolsThenReturnsTheNormalizedBrief(t *testing.T) {
	r := &scripted{
		steps: []brief.Step{
			call(brief.ToolSearch, map[string]string{"pattern": "Consume"}),
			call(brief.ToolOpenFile, map[string]string{"path": "consumer.go"}),
			call(brief.ToolListSymbols, map[string]string{"file": "consumer.go"}),
			final(validBrief()),
		},
		use: brief.Usage{TokensIn: 100, TokensOut: 20, CostUSDMicros: 7},
	}
	w, _ := worker(t, r, brief.Limits{})
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatal(err)
	}
	if res.ToolCalls != 3 || res.StoppedBy != "" || res.Brief.Truncated {
		t.Errorf("tool calls %d, stopped by %q, truncated %v", res.ToolCalls, res.StoppedBy, res.Brief.Truncated)
	}
	if res.Usage.Total() != 480 || res.Usage.CostUSDMicros != 28 || res.Brief.Tokens != 480 {
		t.Errorf("usage = %+v, brief tokens %d", res.Usage, res.Brief.Tokens)
	}
	if got := res.Brief.Workflows[0].Steps; len(got) != 3 {
		t.Errorf("steps = %v", got)
	}
	last := r.turns[len(r.turns)-1]
	if len(last.History) != 3 || !strings.Contains(last.History[0].Output, "consumer.go:24") || last.Task.Limits.MaxToolCalls != 40 || len(last.Task.Tools) == 0 {
		t.Errorf("the researcher must see every observation, the limits and the tools: %+v", last)
	}
	if err := res.Brief.Validate(); err != nil {
		t.Errorf("result brief is invalid: %v", err)
	}
}

func TestWorker_AC2_deniedWriteIsLoggedAndMarksIntegrityNote(t *testing.T) {
	r := &scripted{steps: []brief.Step{
		call(brief.ToolWriteFile, map[string]string{"path": "tests/evil_test.go", "content": "package x"}),
		call(brief.ToolSearch, map[string]string{"pattern": "Consume"}),
		final(validBrief()),
	}}
	w, logs := worker(t, r, brief.Limits{})
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatalf("the brief must still complete: %v", err)
	}
	if res.Brief.IntegrityNote == "" || !strings.Contains(res.Brief.IntegrityNote, "tests/evil_test.go") {
		t.Errorf("integrityNote = %q, want the denied path", res.Brief.IntegrityNote)
	}
	if len(res.Denials) != 1 || res.Brief.Workflows == nil {
		t.Errorf("denials %v, brief %+v", res.Denials, res.Brief)
	}
	line := logs.String()
	for _, want := range []string{`"level":"error"`, `"reason":"outside_write_scope"`, `"path":"tests/evil_test.go"`, `"run_id":"r-1"`} {
		if !strings.Contains(line, want) {
			t.Errorf("log %q lacks %s", line, want)
		}
	}
	if strings.Contains(line, "package x") {
		t.Error("the content of the write must not be logged")
	}
	if got := r.turns[1].History[0]; got.Error == "" {
		t.Errorf("the researcher must be told the write failed: %+v", got)
	}
}

func TestWorker_aWriteTheSandboxAcceptsStopsTheLoop(t *testing.T) {
	open, err := fakes.NewSandbox().Start(context.Background(), common.SandboxSpec{Image: "x"})
	if err != nil {
		t.Fatal(err)
	}
	r := &scripted{steps: []brief.Step{call(brief.ToolWriteFile, map[string]string{"path": "a", "content": "b"})}}
	w := &brief.Worker{Researcher: r, Tools: &brief.Toolbox{Session: open}}
	if _, err := w.Run(context.Background(), task("AC-1")); !errors.Is(err, brief.ErrWriteAccepted) {
		t.Fatalf("Run = %v, want ErrWriteAccepted", err)
	}
}

func TestWorker_AC3_tokenBudgetStopsWithPartialTruncatedBrief(t *testing.T) {
	partial := brief.Brief{EntryPoints: []string{"Consume (consumer.go:24)"}}
	r := &scripted{
		steps:    loopingCalls(20),
		use:      brief.Usage{TokensIn: 500, TokensOut: 100},
		final:    partial,
		finalUse: brief.Usage{TokensIn: 300, TokensOut: 50},
	}
	w, _ := worker(t, r, brief.Limits{MaxTokens: 2000})
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Brief.Truncated || res.StoppedBy != brief.StopTokens || r.finalized != 1 {
		t.Fatalf("truncated %v, stopped by %q, finalized %d", res.Brief.Truncated, res.StoppedBy, r.finalized)
	}
	if res.ToolCalls != 3 {
		t.Errorf("tool calls = %d, want 3 (600 tokens each, the fourth would cross 2000)", res.ToolCalls)
	}
	if want := 2000 + 350; res.Usage.Total() > want || res.Brief.Tokens != res.Usage.Total() {
		t.Errorf("tokens = %d, brief %d, want at most %d: the budget plus the final call", res.Usage.Total(), res.Brief.Tokens, want)
	}
	if len(res.Brief.EntryPoints) != 1 || !strings.Contains(strings.Join(res.Brief.Unknowns, " "), "token budget") {
		t.Errorf("partial brief = %+v", res.Brief)
	}
}

func TestWorker_AC3_aFinalCallThatFailsLeavesAnEmptyTruncatedBrief(t *testing.T) {
	r := &scripted{steps: loopingCalls(5), use: brief.Usage{TokensIn: 900}, finalErr: errors.New("model down")}
	w, _ := worker(t, r, brief.Limits{MaxTokens: 1000})
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatalf("a truncated brief is a result, not an error: %v", err)
	}
	if !res.Brief.Truncated || len(res.Brief.EntryPoints) != 0 {
		t.Errorf("brief = %+v", res.Brief)
	}
	if err := res.Brief.Validate(); err != nil {
		t.Errorf("even the empty brief must satisfy the schema: %v", err)
	}
}

func TestWorker_toolCallCapStopsAtForty(t *testing.T) {
	r := &scripted{steps: loopingCalls(100)}
	w, _ := worker(t, r, brief.Limits{})
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatal(err)
	}
	if res.ToolCalls != 40 || res.StoppedBy != brief.StopToolCalls || !res.Brief.Truncated {
		t.Errorf("tool calls %d, stopped by %q", res.ToolCalls, res.StoppedBy)
	}
}

func TestWorker_timeBudgetStopsTheLoop(t *testing.T) {
	clk := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	r := &scripted{steps: loopingCalls(10), onNext: func() { clk.Advance(4 * time.Minute) }}
	w, _ := worker(t, r, brief.Limits{MaxMinutes: 10})
	w.Clock = clk
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatal(err)
	}
	if res.StoppedBy != brief.StopTime || res.ToolCalls != 3 || res.Wall != 12*time.Minute || res.Brief.WallMs != 12*60*1000 {
		t.Errorf("stopped by %q after %d calls, wall %v / %d ms", res.StoppedBy, res.ToolCalls, res.Wall, res.Brief.WallMs)
	}
}

type hanging struct{ scripted }

func (h *hanging) Next(ctx context.Context, _ brief.Turn) (brief.Step, brief.Usage, error) {
	<-ctx.Done()
	return brief.Step{}, brief.Usage{}, ctx.Err()
}

func TestWorker_aHangingResearcherIsCutAtTheWallBudget(t *testing.T) {
	r := &hanging{scripted{final: brief.Brief{TestingRisks: []string{"slow"}}}}
	w, _ := worker(t, r, brief.Limits{MaxWall: 20 * time.Millisecond})
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatalf("the wall budget truncates, it does not fail: %v", err)
	}
	if res.StoppedBy != brief.StopTime || !res.Brief.Truncated || len(res.Brief.TestingRisks) != 1 {
		t.Errorf("stopped by %q, brief %+v", res.StoppedBy, res.Brief)
	}
}

func TestWorker_aCancelledRunIsAnErrorNotATruncation(t *testing.T) {
	r := &hanging{}
	w, _ := worker(t, r, brief.Limits{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := w.Run(ctx, task("AC-1")); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled run = %v, want context.Canceled", err)
	}
}

func TestWorker_howToFromMemoryMustBeInMemory(t *testing.T) {
	b := validBrief()
	b.HowTo.Run, b.HowTo.Sources["run"] = "docker compose up", "memory"
	r := &scripted{steps: []brief.Step{
		call(brief.ToolReadMemory, map[string]any{"sections": []string{"test_commands"}}),
		final(b),
	}}
	w, _ := worker(t, r, brief.Limits{})
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Brief.HowTo.Sources; got["test"] != "memory" || got["run"] != "discovered" {
		t.Errorf("sources = %v: make test is in MEMORY, docker compose up is not", got)
	}

	tk := task("AC-1")
	tk.Memory = []common.MemoryEntry{{Section: common.MemorySectionBuildRun, Body: "Run: `make run`", Status: common.MemoryStatusActive}}
	b = validBrief()
	b.HowTo.Sources["run"] = "memory"
	r = &scripted{steps: []brief.Step{final(b)}}
	w, _ = worker(t, r, brief.Limits{})
	if res, err = w.Run(context.Background(), tk); err != nil || res.Brief.HowTo.Sources["run"] != "memory" {
		t.Errorf("a command in the injected memory stays memory: %v %v", res.Brief.HowTo.Sources, err)
	}
}

func TestWorker_AC4_unknownRunWithCriteriaGetsABlockingQuestion(t *testing.T) {
	b := validBrief()
	b.HowTo.Run = ""
	r := &scripted{steps: []brief.Step{final(b)}}
	w, _ := worker(t, r, brief.Limits{})
	res, err := w.Run(context.Background(), task("AC-1", "AC-2"))
	if err != nil {
		t.Fatal(err)
	}
	qs := res.Brief.BlockingQuestions()
	if len(qs) != 1 || qs[0].Why == "" || strings.Join(qs[0].Blocks, ",") != "AC-1,AC-2" {
		t.Fatalf("questions = %+v", res.Brief.UnknownQuestions)
	}
	if res.Brief.HowTo.Sources["run"] != "unknown" || len(res.Brief.Unknowns) != 1 || res.Brief.Unknowns[0] != qs[0].Text {
		t.Errorf("howTo %+v, unknowns %v", res.Brief.HowTo, res.Brief.Unknowns)
	}

	own := validBrief()
	own.HowTo.Run = ""
	own.UnknownQuestions = []brief.Question{{Text: "Which port does it listen on?", Why: "tests call it", Blocks: []string{"AC-1"}}}
	r = &scripted{steps: []brief.Step{final(own)}}
	w, _ = worker(t, r, brief.Limits{})
	if res, err = w.Run(context.Background(), task("AC-1")); err != nil || len(res.Brief.UnknownQuestions) != 1 {
		t.Errorf("the researcher's own blocking question wins: %+v %v", res.Brief.UnknownQuestions, err)
	}

	r = &scripted{steps: []brief.Step{final(b)}}
	w, _ = worker(t, r, brief.Limits{})
	if res, err = w.Run(context.Background(), task()); err != nil || len(res.Brief.UnknownQuestions) != 0 {
		t.Errorf("a ticket without criteria needs no run: %+v %v", res.Brief.UnknownQuestions, err)
	}
}

func TestWorker_schemaValidationRejectsAnInvalidFinalAndGivesTheModelAnotherTurn(t *testing.T) {
	bad := validBrief()
	bad.Workflows[0].StepRefs[0].Symbol = ""
	r := &scripted{steps: []brief.Step{final(bad), final(validBrief())}}
	w, _ := worker(t, r, brief.Limits{})
	res, err := w.Run(context.Background(), task("AC-1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.turns) != 2 || !strings.Contains(r.turns[1].History[0].Error, "step without a symbol") {
		t.Errorf("turns = %d, the second must carry the validation error", len(r.turns))
	}
	if res.Brief.Workflows[0].StepRefs[0].Symbol != "Consume" {
		t.Errorf("brief = %+v", res.Brief)
	}

	r = &scripted{steps: []brief.Step{final(bad), final(bad), final(bad), final(validBrief())}}
	w, _ = worker(t, r, brief.Limits{})
	if _, err := w.Run(context.Background(), task("AC-1")); !errors.Is(err, brief.ErrTooManyBadActions) {
		t.Errorf("three invalid briefs = %v, want ErrTooManyBadActions", err)
	}
}

func TestWorker_badActionsAreFedBackThenGiveUp(t *testing.T) {
	r := &scripted{}
	w, _ := worker(t, r, brief.Limits{})
	if _, err := w.Run(context.Background(), task("AC-1")); !errors.Is(err, brief.ErrTooManyBadActions) {
		t.Fatalf("Run = %v, want ErrTooManyBadActions", err)
	}
	if len(r.turns) != 3 {
		t.Errorf("turns = %d, want 3", len(r.turns))
	}
}

func TestWorker_researcherErrorsFailTheRun(t *testing.T) {
	boom := errors.New("budget exceeded")
	w, _ := worker(t, errResearcher{boom}, brief.Limits{})
	if _, err := w.Run(context.Background(), task("AC-1")); !errors.Is(err, boom) {
		t.Errorf("Run = %v, want the researcher's error", err)
	}
	if _, err := (&brief.Worker{}).Run(context.Background(), task()); err == nil {
		t.Error("a worker without a researcher must fail")
	}
}

type errResearcher struct{ err error }

func (e errResearcher) Next(context.Context, brief.Turn) (brief.Step, brief.Usage, error) {
	return brief.Step{}, brief.Usage{}, e.err
}

func (e errResearcher) Finalize(context.Context, brief.Turn) (brief.Brief, brief.Usage, error) {
	return brief.Brief{}, brief.Usage{}, e.err
}
