package pipeline_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

var allStages = []common.StageID{"S00", "S01", "S02", "S03", "S03b", "S04", "S05", "S06", "S07", "S08", "S09", "S10", "S11"}

func ticket() common.Ticket {
	return common.Ticket{Key: "FQA-1", Source: common.TicketSourceJira, Summary: "A ticket", IssueType: "Story"}
}

// fn adapts a function to a Stage.
type fn struct {
	id  common.StageID
	run func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error)
}

func (f fn) ID() common.StageID { return f.id }
func (f fn) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	return f.run(ctx, rc)
}

func rowStatus(h *pipelinetest.Harness, id common.StageID) common.StageStatus {
	r, ok := h.Row(id)
	if !ok {
		return "missing"
	}
	return r.Status
}

func reason(t *testing.T, row common.StageResult) string {
	t.Helper()
	var doc struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(row.Output, &doc); err != nil {
		t.Fatalf("row %s output: %v", row.Stage, err)
	}
	return doc.Reason
}

func finishedOveralls(h *pipelinetest.Harness) []string {
	var out []string
	for _, e := range h.Events(bus.TypeRunFinished) {
		out = append(out, e.Data["overall"].(string))
	}
	return out
}

func TestPipeline_AC1_StubRunWritesThirteenRowsAndFinishesOnce(t *testing.T) {
	h := pipelinetest.Run(t, ticket())

	if got := h.StageIDs(); !slices.Equal(got, allStages) {
		t.Fatalf("rows = %v, want %v", got, allStages)
	}
	for _, r := range h.Rows() {
		want := common.StageStatusOk
		if r.Stage == common.StageS01 {
			want = common.StageStatusSkipped
		}
		if r.Status != want {
			t.Errorf("%s status = %s, want %s", r.Stage, r.Status, want)
		}
		var doc map[string]any
		if err := json.Unmarshal(r.Output, &doc); err != nil || doc["stub"] != true {
			t.Errorf("%s output = %s, want stub:true", r.Stage, r.Output)
		}
	}
	completed := h.Events(bus.TypeStageCompleted)
	if len(completed) != 13 {
		t.Fatalf("stage.completed events = %d, want 13", len(completed))
	}
	for i, e := range completed {
		if e.Data["stage"] != string(allStages[i]) {
			t.Errorf("stage.completed #%d is %v, want %s", i, e.Data["stage"], allStages[i])
		}
	}
	if got := finishedOveralls(h); !slices.Equal(got, []string{"risk"}) {
		t.Fatalf("run.finished overalls = %v, want exactly [risk]", got)
	}
	if st := h.WorkState(t); st != common.WorkStateDone {
		t.Errorf("work queue state = %s, want done", st)
	}
	if st := h.CurrentRun().Status; st != common.RunStatusRisk {
		t.Errorf("run status = %s, want risk", st)
	}
	if h.Store.Locked(pipelinetest.ProjectID, "FQA-1") {
		t.Error("the ticket lock is still held after the run finished")
	}
}

func TestPipeline_AC1_RedeliveryOfAFinishedRunDoesNothing(t *testing.T) {
	h := pipelinetest.Run(t, ticket())
	saves := h.Store.Saves()
	h.Start(t, pipelinetest.Options{})
	if h.Store.Saves() != saves {
		t.Errorf("a second run.started rewrote rows (%d -> %d saves)", saves, h.Store.Saves())
	}
	if n := len(h.Events(bus.TypeRunFinished)); n != 1 {
		t.Errorf("run.finished published %d times, want 1", n)
	}
	if n := len(h.Events(bus.TypeStageCompleted)); n != 13 {
		t.Errorf("stage.completed published %d times, want 13", n)
	}
}

func TestPipeline_AC2_FromStageWritesOnlyLaterRowsAndLeavesPassOneAlone(t *testing.T) {
	const prev = "01HZZZZZZZZZZZZZZZZZZZZZZ1"
	var before []common.StageResult
	h := pipelinetest.RunWith(t, pipelinetest.Options{
		FromStage: common.StageS09, Pass: 2, Mode: common.RunModeRetest,
		Prepare: func(h *pipelinetest.Harness) {
			h.Store.AddRun(common.Run{ID: prev, ProjectID: pipelinetest.ProjectID, TicketRef: "FQA-1", Pass: 1, Mode: common.RunModeFresh, Status: common.RunStatusRisk})
			for _, id := range allStages[:9] {
				h.Store.AddResult(common.StageResult{RunID: prev, Stage: id, Status: common.StageStatusOk, Output: json.RawMessage(`{"pass":1}`), CostUsdMicros: 5})
			}
			before = h.Store.Results(prev)
			run := h.Run
			run.PreviousRunID = prev
			h.Store.AddRun(run)
		},
	}, ticket())

	if got := h.StageIDs(); !slices.Equal(got, []common.StageID{"S09", "S10", "S11"}) {
		t.Fatalf("pass 2 rows = %v, want S09 S10 S11", got)
	}
	after := h.Store.Results(prev)
	if len(after) != len(before) {
		t.Fatalf("pass 1 rows changed: %d -> %d", len(before), len(after))
	}
	for i := range before {
		if before[i].ID != after[i].ID || string(before[i].Output) != string(after[i].Output) || before[i].Status != after[i].Status {
			t.Errorf("pass 1 row %s was touched", before[i].Stage)
		}
	}
	if n := len(h.Events(bus.TypeStageCompleted)); n != 3 {
		t.Errorf("stage.completed = %d, want 3", n)
	}
}

func TestPipeline_AC2_LaterStagesReadThePreviousPassOutput(t *testing.T) {
	const prev = "01HZZZZZZZZZZZZZZZZZZZZZZ1"
	var seen json.RawMessage
	s09 := fn{id: "S09", run: func(_ context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
		seen, _ = rc.Output(common.StageS06)
		return pipeline.StageOutput{Output: map[string]any{}}, nil
	}}
	pipelinetest.RunWith(t, pipelinetest.Options{
		FromStage: common.StageS09, Pass: 2,
		Prepare: func(h *pipelinetest.Harness) {
			h.Store.AddRun(common.Run{ID: prev, ProjectID: pipelinetest.ProjectID, TicketRef: "FQA-1", Pass: 1, Mode: common.RunModeFresh, Status: common.RunStatusRisk})
			h.Store.AddResult(common.StageResult{RunID: prev, Stage: "S06", Status: common.StageStatusOk, Output: json.RawMessage(`{"plan":"p1"}`)})
			run := h.Run
			run.PreviousRunID = prev
			h.Store.AddRun(run)
		},
	}, ticket(), s09)
	if string(seen) != `{"plan":"p1"}` {
		t.Fatalf("S09 read S06 output %s, want the pass 1 plan", seen)
	}
}

// validS06 is a stage output that satisfies schemas/stage-S06.json.
func validS06() map[string]any {
	return map[string]any{
		"plan": map[string]any{
			"cases":     []any{map[string]any{"id": "c1", "acIds": []any{"AC-1"}, "kind": "unit"}},
			"estimates": map[string]any{"cases": 1},
		},
		"steps": map[string]any{"revision": 1, "status": "in_review", "source": "ai", "steps": []any{
			map[string]any{"id": "s1", "acId": "AC-1", "order": 1, "action": "do", "expected": "done", "kind": "manual"},
		}},
	}
}

func TestPipeline_AC3_AwaitingParksTheRunAndResumeWritesTheRowOnce(t *testing.T) {
	var calls atomic.Int32
	s06 := fn{id: "S06", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		if calls.Add(1) == 1 {
			return pipeline.StageOutput{}, pipeline.ErrAwaiting{Reason: pipeline.ReasonPlanApproval, ApprovalID: "apr_1"}
		}
		return pipeline.StageOutput{Output: validS06()}, nil
	}}
	h := pipelinetest.Run(t, ticket(), s06)

	if st := h.CurrentRun().Status; st != common.RunStatusAwaiting {
		t.Fatalf("run status = %s, want awaiting", st)
	}
	if st := h.WorkState(t); st != common.WorkStateAwaitingPlanApproval {
		t.Fatalf("work queue state = %s, want awaiting_plan_approval", st)
	}
	if got := h.StageIDs(); !slices.Equal(got, allStages[:8]) {
		t.Fatalf("rows while parked = %v, want S00..S06", got)
	}
	if st := rowStatus(h, "S06"); st != common.StageStatusAwaiting {
		t.Fatalf("S06 row status = %s, want awaiting", st)
	}
	aw := h.Events(bus.TypeRunAwaiting)
	if len(aw) != 1 || aw[0].Data["reason"] != "plan_approval" || aw[0].Data["approvalId"] != "apr_1" {
		t.Fatalf("run.awaiting = %+v, want one plan_approval event carrying approvalId", aw)
	}
	if n := len(h.Events(bus.TypeRunFinished)); n != 0 {
		t.Fatalf("run.finished published while parked (%d)", n)
	}
	if !h.Store.Locked(pipelinetest.ProjectID, "FQA-1") {
		t.Error("a parked run must keep its ticket lock")
	}

	h.Resume(t, common.StageS06)

	if got := h.StageIDs(); !slices.Equal(got, allStages) {
		t.Fatalf("rows after resume = %v, want all 13 once", got)
	}
	if st := rowStatus(h, "S06"); st != common.StageStatusOk {
		t.Errorf("S06 row status after resume = %s, want ok", st)
	}
	if n := calls.Load(); n != 2 {
		t.Errorf("S06 ran %d times, want 2 (park, resume)", n)
	}
	if st := h.WorkState(t); st != common.WorkStateDone {
		t.Errorf("work queue state = %s, want done", st)
	}
	if got := finishedOveralls(h); !slices.Equal(got, []string{"risk"}) {
		t.Errorf("run.finished = %v, want one risk", got)
	}
	for _, id := range allStages[:6] {
		if n := countRows(h, id); n != 1 {
			t.Errorf("%s has %d rows, want 1", id, n)
		}
	}
}

func countRows(h *pipelinetest.Harness, id common.StageID) int {
	n := 0
	for _, r := range h.Rows() {
		if r.Stage == id {
			n++
		}
	}
	return n
}

func TestPipeline_AC3_ReasonsMapToAwaitingStates(t *testing.T) {
	for reason, want := range map[string]common.WorkState{
		pipeline.ReasonClarification: common.WorkStateAwaitingClarification,
		pipeline.ReasonPlanApproval:  common.WorkStateAwaitingPlanApproval,
		pipeline.ReasonStepsAccept:   common.WorkStateAwaitingStepsAccept,
		pipeline.ReasonCostlySkill:   common.WorkStateAwaitingPlanApproval,
	} {
		s := fn{id: "S02", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			return pipeline.StageOutput{}, &pipeline.ErrAwaiting{Reason: reason, ClarificationID: "clr_1"}
		}}
		h := pipelinetest.Run(t, ticket(), s)
		if got := h.WorkState(t); got != want {
			t.Errorf("reason %s: work state %s, want %s", reason, got, want)
		}
		if aw := h.Events(bus.TypeRunAwaiting); len(aw) != 1 || aw[0].Data["clarificationId"] != "clr_1" {
			t.Errorf("reason %s: run.awaiting = %+v", reason, aw)
		}
	}
}

func TestPipeline_AC3_ResumeNeedsAProjectItCanFind(t *testing.T) {
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket())
	err := h.Runner.Resume(context.Background(), pipeline.RunResumed{RunID: "01HUNKNOWN", FromStage: "S06"})
	if err == nil {
		t.Fatal("Resume of an unknown run without projectId returned nil")
	}
}

func TestPipeline_AC3_ResumeKnowsTheProjectOfARunItHandled(t *testing.T) {
	var calls atomic.Int32
	s02 := fn{id: "S02", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		if calls.Add(1) == 1 {
			return pipeline.StageOutput{}, pipeline.ErrAwaiting{Reason: pipeline.ReasonClarification}
		}
		return pipeline.StageOutput{Output: map[string]any{"passed": true}}, nil
	}}
	h := pipelinetest.Run(t, ticket(), s02)
	if err := h.Runner.Resume(context.Background(), pipeline.RunResumed{RunID: pipelinetest.RunID, FromStage: "S02", Actor: "u"}); err != nil {
		t.Fatalf("Resume without projectId: %v", err)
	}
	if got := finishedOveralls(h); len(got) != 1 {
		t.Fatalf("run.finished = %v after resume, want one", got)
	}
}

func TestPipeline_AC3_ReentryModeRerunsTheResumeStage(t *testing.T) {
	for mode, wantRuns := range map[common.RunMode]int32{common.RunModeFresh: 1, common.RunModeStepsRework: 2} {
		var s07, s08 atomic.Int32
		st07 := fn{id: "S07", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			s07.Add(1)
			return pipeline.StageOutput{Output: map[string]any{"tickets": []any{}}}, nil
		}}
		st08 := fn{id: "S08", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			if s08.Add(1) == 1 {
				return pipeline.StageOutput{}, pipeline.ErrAwaiting{Reason: pipeline.ReasonStepsAccept}
			}
			return pipeline.StageOutput{}, nil
		}}
		h := pipelinetest.RunWith(t, pipelinetest.Options{Mode: mode}, ticket(), st07, st08)
		h.Resume(t, common.StageS07)
		if got := s07.Load(); got != wantRuns {
			t.Errorf("mode %s: S07 ran %d times after resuming from S07, want %d", mode, got, wantRuns)
		}
		if got := countRows(h, "S07"); got != 1 {
			t.Errorf("mode %s: S07 has %d rows, want 1", mode, got)
		}
	}
}

func TestPipeline_AC4_CancelledRunStopsBetweenStages(t *testing.T) {
	var h *pipelinetest.Harness
	s03 := fn{id: "S03", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		h.Store.SetRunStatus(pipelinetest.RunID, common.RunStatusCancelled)
		return pipeline.StageOutput{Output: map[string]any{"impact": map[string]any{}, "areas": map[string]any{}}}, nil
	}}
	h = pipelinetest.New(t, pipelinetest.Options{}, ticket(), s03)
	h.Start(t, pipelinetest.Options{})

	if got := h.StageIDs(); !slices.Equal(got, allStages[:4]) {
		t.Fatalf("rows = %v, want S00..S03 and nothing after the cancel", got)
	}
	if h.Store.Locked(pipelinetest.ProjectID, "FQA-1") {
		t.Error("the lock was not released")
	}
	if got := finishedOveralls(h); !slices.Equal(got, []string{"cancelled"}) {
		t.Fatalf("run.finished overalls = %v, want [cancelled]", got)
	}
	if st := h.CurrentRun().Status; st != common.RunStatusCancelled {
		t.Errorf("run status = %s, want cancelled", st)
	}
	if st := h.WorkState(t); st != common.WorkStateDone {
		t.Errorf("work state = %s, want done", st)
	}
	if n := len(h.Events(bus.TypeStageCompleted)); n != 4 {
		t.Errorf("stage.completed = %d, want 4", n)
	}
}

func TestPipeline_AC4_RunCancelledBeforeItStartsIsFinishedWithoutRows(t *testing.T) {
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket())
	h.Store.SetRunStatus(pipelinetest.RunID, common.RunStatusCancelled)
	h.Start(t, pipelinetest.Options{})
	if len(h.Rows()) != 0 {
		t.Fatalf("rows = %v, want none", h.StageIDs())
	}
	if got := finishedOveralls(h); !slices.Equal(got, []string{"cancelled"}) {
		t.Fatalf("run.finished = %v, want [cancelled]", got)
	}
	if h.Store.Locked(pipelinetest.ProjectID, "FQA-1") {
		t.Error("the lock was not released")
	}
}

func TestPipeline_AC6_SchemaViolationFailsTheStageAndStopsTheRun(t *testing.T) {
	bad := fn{id: "S04", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Output: map[string]any{"task": "not an object"}, CostUSDMicros: 7}, nil
	}}
	h := pipelinetest.Run(t, ticket(), bad)

	row, ok := h.Row("S04")
	if !ok || row.Status != common.StageStatusFail {
		t.Fatalf("S04 row = %+v, want status fail", row)
	}
	if got := reason(t, row); got != pipeline.ReasonSchemaInvalid {
		t.Errorf("reason = %q, want schema_invalid", got)
	}
	var doc struct {
		Violations []struct{ Pointer, Message string } `json:"violations"`
	}
	if err := json.Unmarshal(row.Output, &doc); err != nil || len(doc.Violations) == 0 {
		t.Errorf("fail document lacks violations: %s", row.Output)
	}
	if got := h.StageIDs(); !slices.Equal(got, allStages[:6]) {
		t.Fatalf("rows = %v, want S00..S04 only", got)
	}
	if got := finishedOveralls(h); !slices.Equal(got, []string{"fail"}) {
		t.Errorf("run.finished = %v, want [fail]", got)
	}
	if st := h.CurrentRun().Status; st != common.RunStatusFailed {
		t.Errorf("run status = %s, want failed", st)
	}
	if st := h.WorkState(t); st != common.WorkStateFailed {
		t.Errorf("work state = %s, want failed", st)
	}
	if row.CostUsdMicros != 7 {
		t.Errorf("cost of the failed stage = %d, want 7 (spend is kept)", row.CostUsdMicros)
	}
}

func TestPipeline_AC7_StubOutputsSatisfyTheirSchemas(t *testing.T) {
	h := pipelinetest.Run(t, ticket())
	for _, r := range h.Rows() {
		if r.Status == common.StageStatusFail {
			t.Errorf("stub %s failed validation: %s", r.Stage, r.Output)
		}
	}
}

func TestPipeline_AC7_OrderingFollowsStageOrderNotRegistrationOrder(t *testing.T) {
	var order []common.StageID
	var mu sync.Mutex
	track := func(id common.StageID) pipeline.Stage {
		return fn{id: id, run: func(_ context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
			mu.Lock()
			order = append(order, id)
			mu.Unlock()
			if id == "S01" {
				return pipeline.StageOutput{Status: common.StageStatusSkipped, Reason: "x"}, nil
			}
			return pipeline.StageOutput{Output: map[string]any{"passed": true, "score": 1, "runId": rc.Run.ID}}, nil
		}}
	}
	pipelinetest.Run(t, ticket(), track("S02"), track("S01"))
	if !slices.Equal(order, []common.StageID{"S01", "S02"}) {
		t.Fatalf("stages ran in order %v", order)
	}
}

func TestPipeline_AC7_PhaseRangesFromStageAndOptionStages(t *testing.T) {
	cases := []struct {
		name string
		sel  pipeline.Selection
		want []common.StageID
		err  error
	}{
		{"all", pipeline.Selection{}, allStages, nil},
		{"phase A", pipeline.Selection{Phase: common.PhaseA}, allStages[:3], nil},
		{"phase B", pipeline.Selection{Phase: common.PhaseB}, allStages[3:9], nil},
		{"phase C", pipeline.Selection{Phase: common.PhaseC}, allStages[9:], nil},
		{"from S05", pipeline.Selection{From: "S05"}, allStages[6:], nil},
		{"phase B from S05", pipeline.Selection{Phase: common.PhaseB, From: "S05"}, allStages[6:9], nil},
		{"from before the phase", pipeline.Selection{Phase: common.PhaseC, From: "S02"}, allStages[9:], nil},
		{"options.stages", pipeline.Selection{Stages: []common.StageID{"S10", "S03b", "S00"}}, []common.StageID{"S00", "S03b", "S10"}, nil},
		{"stages within phase", pipeline.Selection{Phase: common.PhaseA, Stages: []common.StageID{"S00", "S09"}}, []common.StageID{"S00"}, nil},
		{"from after the phase", pipeline.Selection{Phase: common.PhaseA, From: "S09"}, nil, pipeline.ErrNoStages},
	}
	for _, c := range cases {
		got, err := pipeline.Plan(c.sel)
		if !errors.Is(err, c.err) || !slices.Equal(got, c.want) {
			t.Errorf("%s: Plan = %v, %v; want %v, %v", c.name, got, err, c.want, c.err)
		}
	}
	if _, err := pipeline.Plan(pipeline.Selection{From: "S99"}); err == nil {
		t.Error("an unknown fromStage was accepted")
	}
	if _, err := pipeline.Plan(pipeline.Selection{Stages: []common.StageID{"S99"}}); err == nil {
		t.Error("an unknown options.stages entry was accepted")
	}
	if _, err := pipeline.Plan(pipeline.Selection{Phase: "Z"}); err == nil {
		t.Error("an unknown phase was accepted")
	}
}

func TestPipeline_AC7_RunStartedPhaseAndStagesSelectRows(t *testing.T) {
	h := pipelinetest.RunWith(t, pipelinetest.Options{Phase: common.PhaseA}, ticket())
	if got := h.StageIDs(); !slices.Equal(got, allStages[:3]) {
		t.Errorf("phase A rows = %v", got)
	}
	h = pipelinetest.RunWith(t, pipelinetest.Options{Stages: []common.StageID{"S00", "S02"}}, ticket())
	if got := h.StageIDs(); !slices.Equal(got, []common.StageID{"S00", "S02"}) {
		t.Errorf("options.stages rows = %v", got)
	}
}

func TestPipeline_AC7_BudgetStopSkipsTheStageAndEndsTheRunAtRisk(t *testing.T) {
	var h *pipelinetest.Harness
	s02 := fn{id: "S02", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		h.Deps.Budget.(*fakes.Budget).Spend(pipelinetest.RunID, 1_000)
		return pipeline.StageOutput{Output: map[string]any{"passed": true}, CostUSDMicros: 1_000}, nil
	}}
	h = pipelinetest.New(t, pipelinetest.Options{}, ticket(), s02)
	h.Deps.Budget.(*fakes.Budget).SetLimit(pipelinetest.RunID, 1_000)
	h.Start(t, pipelinetest.Options{})

	if got := h.StageIDs(); !slices.Equal(got, allStages[:4]) {
		t.Fatalf("rows = %v, want S00..S02 and a skipped S03", got)
	}
	row, _ := h.Row("S03")
	if row.Status != common.StageStatusSkipped || reason(t, row) != pipeline.ReasonBudget {
		t.Fatalf("S03 row = %s %s, want skipped/budget", row.Status, row.Output)
	}
	if got := finishedOveralls(h); !slices.Equal(got, []string{"risk"}) {
		t.Errorf("run.finished = %v, want [risk]", got)
	}
	if st := h.CurrentRun().Status; st != common.RunStatusRisk {
		t.Errorf("run status = %s, want risk", st)
	}
	if h.CurrentRun().CostUsdMicros != 1_000 {
		t.Errorf("run cost = %d, want 1000", h.CurrentRun().CostUsdMicros)
	}
}

func TestPipeline_AC7_BudgetSkipIsRetriedAfterTheBudgetGrows(t *testing.T) {
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket())
	budget := h.Deps.Budget.(*fakes.Budget)
	budget.SetLimit(pipelinetest.RunID, 1).Spend(pipelinetest.RunID, 5)
	h.Start(t, pipelinetest.Options{})
	if row, _ := h.Row("S00"); row.Status != common.StageStatusSkipped {
		t.Fatalf("S00 = %s, want skipped for budget", row.Status)
	}
}

func TestPipeline_AC7_StageErrorPanicTimeoutAndBadStatusFailTheStage(t *testing.T) {
	cases := map[string]struct {
		run  func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error)
		want string
	}{
		"error": {func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			return pipeline.StageOutput{}, errors.New("boom Bearer abc.def.ghi")
		}, pipeline.ReasonStageError},
		"panic": {func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			panic("kaput")
		}, pipeline.ReasonStageError},
		"status": {func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			return pipeline.StageOutput{Status: "bogus"}, nil
		}, pipeline.ReasonInvalidStatus},
		"awaiting without error": {func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			return pipeline.StageOutput{Status: common.StageStatusAwaiting}, nil
		}, pipeline.ReasonInvalidStatus},
		"unencodable output": {func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
			return pipeline.StageOutput{Output: make(chan int)}, nil
		}, pipeline.ReasonStageError},
	}
	for name, c := range cases {
		h := pipelinetest.Run(t, ticket(), fn{id: "S03", run: c.run})
		row, ok := h.Row("S03")
		if !ok || row.Status != common.StageStatusFail || reason(t, row) != c.want {
			t.Errorf("%s: S03 row = %+v, want fail/%s", name, row, c.want)
		}
		if got := h.StageIDs(); got[len(got)-1] != "S03" {
			t.Errorf("%s: run did not stop at S03: %v", name, got)
		}
		if got := finishedOveralls(h); !slices.Equal(got, []string{"fail"}) {
			t.Errorf("%s: run.finished = %v", name, got)
		}
		if name == "error" && containsAny(string(row.Output), "abc.def.ghi") {
			t.Errorf("error text leaked a bearer token: %s", row.Output)
		}
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
	}
	return false
}

func TestPipeline_AC7_StageTimeoutComesFromConfig(t *testing.T) {
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket())
	slow := fn{id: "S02", run: func(ctx context.Context, _ *pipeline.RunContext) (pipeline.StageOutput, error) {
		<-ctx.Done()
		return pipeline.StageOutput{}, ctx.Err()
	}}
	reg := pipeline.NewStubRegistry()
	reg.Register(slow)
	r, err := pipeline.NewRunner(pipeline.Options{
		Deps: h.Deps, Store: h.Store, Queue: h.Queue, Events: h.Bus, Registry: reg, Logger: zerolog.Nop(),
		Config: pipeline.Config{StageTimeouts: map[common.StageID]time.Duration{"S02": 20 * time.Millisecond}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Handle(context.Background(), pipeline.RunStarted{RunID: pipelinetest.RunID, ProjectID: pipelinetest.ProjectID}); err != nil {
		t.Fatal(err)
	}
	row, _ := h.Row("S02")
	if row.Status != common.StageStatusFail || reason(t, row) != pipeline.ReasonTimeout {
		t.Fatalf("S02 row = %s %s, want fail/timeout", row.Status, row.Output)
	}
}

func TestPipeline_AC7_UnregisteredStageFailsTheRun(t *testing.T) {
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket())
	r, err := pipeline.NewRunner(pipeline.Options{
		Deps: h.Deps, Store: h.Store, Queue: h.Queue, Events: h.Bus, Registry: pipeline.NewRegistry(), Logger: zerolog.Nop(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Handle(context.Background(), pipeline.RunStarted{RunID: pipelinetest.RunID, ProjectID: pipelinetest.ProjectID}); err != nil {
		t.Fatal(err)
	}
	row, _ := h.Row("S00")
	if row.Status != common.StageStatusFail || reason(t, row) != pipeline.ReasonNotRegistered {
		t.Fatalf("S00 row = %s %s, want fail/stage_not_registered", row.Status, row.Output)
	}
}

func TestPipeline_AC7_StageReplacesItsStubThroughRegister(t *testing.T) {
	called := false
	pipeline.Register(fn{id: "S07", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		called = true
		return pipeline.StageOutput{Output: map[string]any{"tickets": []any{}}}, nil
	}})
	t.Cleanup(func() { pipeline.Default = pipeline.NewStubRegistry() })
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket())
	r, err := pipeline.NewRunner(pipeline.Options{Deps: h.Deps, Store: h.Store, Queue: h.Queue, Events: h.Bus, Logger: zerolog.Nop()})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Handle(context.Background(), pipeline.RunStarted{RunID: pipelinetest.RunID, ProjectID: pipelinetest.ProjectID}); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("the Default registry did not use the registered S07")
	}
}

func TestPipeline_AC7_KickBackWritesTheTrackerStopsTheRunAndPublishes(t *testing.T) {
	var h *pipelinetest.Harness
	s01 := fn{id: "S01", run: func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.KickBack(ctx, rc, "completeness", "## Needs work\nwhy is too short", "why", "acceptanceCriteria")
	}}
	h = pipelinetest.New(t, pipelinetest.Options{}, ticket(), s01)
	tr := h.Deps.Tracker.(*fakes.Tracker)
	tr.OnGetIssue("FQA-1", common.RawIssue{Summary: "A ticket", Labels: []string{"qa:pass", "area:x"}})
	h.Start(t, pipelinetest.Options{})

	if got := h.StageIDs(); !slices.Equal(got, []common.StageID{"S00", "S01"}) {
		t.Fatalf("rows = %v, want S00 S01", got)
	}
	if st := rowStatus(h, "S01"); st != common.StageStatusKickedBack {
		t.Errorf("S01 status = %s, want kicked_back", st)
	}
	issue, err := tr.GetIssue(context.Background(), "FQA-1")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(issue.Labels, "qa:needs-clarification") || slices.Contains(issue.Labels, "qa:pass") || !slices.Contains(issue.Labels, "area:x") {
		t.Errorf("labels = %v, want qa:needs-clarification added, qa:pass removed, area:x kept", issue.Labels)
	}
	comments, _ := tr.ListComments(context.Background(), "FQA-1", time.Time{})
	if len(comments) != 1 {
		t.Fatalf("comments = %d, want 1", len(comments))
	}
	if n := len(tr.CallsTo("Transition")); n != 1 {
		t.Errorf("Transition calls = %d, want 1", n)
	}
	if st := h.WorkState(t); st != common.WorkStateWaitingAuthor {
		t.Errorf("work state = %s, want waiting-author", st)
	}
	kb := h.Events(bus.TypeRunKickedBack)
	if len(kb) != 1 || kb[0].Data["reason"] != "completeness" || len(kb[0].Data["missing"].([]any)) != 2 {
		t.Fatalf("run.kicked_back = %+v", kb)
	}
	if got := finishedOveralls(h); !slices.Equal(got, []string{"kicked_back"}) {
		t.Errorf("run.finished = %v, want [kicked_back]", got)
	}
	if st := h.CurrentRun().Status; st != common.RunStatusKickedBack {
		t.Errorf("run status = %s", st)
	}
	if h.Store.Locked(pipelinetest.ProjectID, "FQA-1") {
		t.Error("lock still held after kick-back")
	}
}

func TestPipeline_AC7_KickBackSurfacesATrackerFailure(t *testing.T) {
	s01 := fn{id: "S01", run: func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.KickBack(ctx, rc, "completeness", "body")
	}}
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket(), s01)
	h.Deps.Tracker.(*fakes.Tracker).FailWith("UpsertComment", ports.ErrNotFound)
	h.Start(t, pipelinetest.Options{})
	row, _ := h.Row("S01")
	if row.Status != common.StageStatusFail || reason(t, row) != pipeline.ReasonStageError {
		t.Fatalf("S01 = %s %s, want fail/stage_error", row.Status, row.Output)
	}
	if n := len(h.Events(bus.TypeRunKickedBack)); n != 0 {
		t.Errorf("run.kicked_back published although the comment failed")
	}
}

func TestPipeline_AC7_ConcurrencyLimitHoldsAcrossRuns(t *testing.T) {
	const runs, limit = 6, 2
	store := pipeline.NewMemStore()
	items := workqueue.NewMemStore()
	fb := bus.NewFakeBus("qa-worker")
	var inFlight, peak atomic.Int32
	gate := make(chan struct{})
	block := fn{id: "S00", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		n := inFlight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		<-gate
		inFlight.Add(-1)
		return pipeline.StageOutput{Status: common.StageStatusSkipped, Reason: "test"}, nil
	}}
	reg := pipeline.NewRegistry()
	reg.Register(block)
	runner, err := pipeline.NewRunner(pipeline.Options{
		Store: store, Queue: workqueue.New(items, nil), Events: fb, Registry: reg, Logger: zerolog.Nop(),
		Config: pipeline.Config{Concurrency: limit},
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range runs {
		id := string(rune('a'+i)) + "run"
		store.AddRun(common.Run{ID: id, ProjectID: "p1", TicketRef: id, Pass: 1, Mode: common.RunModeFresh, Status: common.RunStatusQueued})
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := runner.Handle(context.Background(), pipeline.RunStarted{RunID: id, ProjectID: "p1", Stages: []common.StageID{"S00"}}); err != nil {
				t.Errorf("Handle(%s): %v", id, err)
			}
		}()
	}
	waitFor(t, func() bool { return inFlight.Load() == limit })
	time.Sleep(50 * time.Millisecond)
	if n := inFlight.Load(); n != limit {
		t.Fatalf("%d runs in flight, want exactly the limit %d", n, limit)
	}
	close(gate)
	wg.Wait()
	if p := peak.Load(); p > limit {
		t.Fatalf("peak concurrency %d exceeded the limit %d", p, limit)
	}
	if n := len(fb.EventsOfType(bus.TypeRunFinished)); n != runs {
		t.Fatalf("run.finished = %d, want %d", n, runs)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("condition not reached in 5s")
}

func TestPipeline_AC7_GracefulShutdownFinishesTheCurrentStageThenStops(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var s03runs atomic.Int32
	s03 := fn{id: "S03", run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		if s03runs.Add(1) == 1 {
			close(started)
			<-release
		}
		return pipeline.StageOutput{Output: map[string]any{"impact": map[string]any{}, "areas": map[string]any{}}}, nil
	}}
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket(), s03)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- h.Runner.Handle(ctx, pipeline.RunStarted{RunID: pipelinetest.RunID, ProjectID: pipelinetest.ProjectID})
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("S03 never started")
	}
	cancel()
	time.Sleep(20 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("Handle returned (%v) while the stage was still running", err)
	default:
	}
	close(release)
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Handle error = %v, want context.Canceled so the bus redelivers", err)
	}

	if got := h.StageIDs(); !slices.Equal(got, allStages[:4]) {
		t.Fatalf("rows = %v, want S00..S03 (the current stage completed)", got)
	}
	if n := len(h.Events(bus.TypeRunFinished)); n != 0 {
		t.Fatalf("run.finished published during shutdown")
	}
	if st := h.WorkState(t); st != common.WorkStateRunning {
		t.Fatalf("work state = %s, want running so a redelivery continues", st)
	}

	if err := h.Runner.Handle(context.Background(), pipeline.RunStarted{RunID: pipelinetest.RunID, ProjectID: pipelinetest.ProjectID}); err != nil {
		t.Fatalf("redelivery: %v", err)
	}
	if got := h.StageIDs(); !slices.Equal(got, allStages) {
		t.Fatalf("rows after redelivery = %v, want all 13", got)
	}
	if n := s03runs.Load(); n != 1 {
		t.Errorf("S03 ran %d times, want once", n)
	}
	if n := len(h.Events(bus.TypeRunFinished)); n != 1 {
		t.Errorf("run.finished = %d, want 1", n)
	}
}

func TestPipeline_AC7_LimiterServesProjectsFairlyAndHonoursCancel(t *testing.T) {
	l := pipeline.NewLimiter(1)
	first, err := l.Acquire(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var order []string
	var wg sync.WaitGroup
	start := func(project string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rel, err := l.Acquire(context.Background(), project)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			order = append(order, project)
			mu.Unlock()
			rel()
		}()
		time.Sleep(15 * time.Millisecond)
	}
	start("a")
	start("a")
	start("a")
	start("b")

	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.Acquire(cctx, "c"); !errors.Is(err, context.Canceled) {
		t.Errorf("Acquire with a cancelled context = %v", err)
	}
	first()
	wg.Wait()
	if len(order) != 4 || order[1] != "b" {
		t.Fatalf("service order %v: project b must be served second, not after all of a", order)
	}
	if l.Active() != 0 {
		t.Errorf("active = %d after every release", l.Active())
	}
}

func TestPipeline_AC7_LimiterCancelledWaiterGivesUpItsPlace(t *testing.T) {
	l := pipeline.NewLimiter(1)
	hold, _ := l.Acquire(context.Background(), "a")
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := l.Acquire(ctx, "a")
		errc <- err
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiter error = %v", err)
	}
	hold()
	rel, err := l.Acquire(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	rel()
	rel()
	if l.Active() != 0 {
		t.Errorf("active = %d; a double release must not go negative", l.Active())
	}
}

func TestPipeline_AC7_HandlersDecodeEventsAndDropMalformedOnes(t *testing.T) {
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket())
	handlers := h.Runner.Handlers()
	bad := bus.CloudEvent{ID: "1", Type: bus.TypeRunStarted, Data: map[string]any{"runId": "r"}}
	if err := handlers[bus.TypeRunStarted](context.Background(), bad); err != nil {
		t.Errorf("a malformed run.started must be dropped, not retried: %v", err)
	}
	badResume := bus.CloudEvent{ID: "2", Type: bus.TypeRunResumed, Data: map[string]any{"actor": "x"}}
	if err := handlers[bus.TypeRunResumed](context.Background(), badResume); err != nil {
		t.Errorf("a malformed run.resumed must be dropped: %v", err)
	}
	if _, err := pipeline.DecodeRunStarted(bad); !errors.Is(err, pipeline.ErrInvalidEvent) {
		t.Errorf("DecodeRunStarted error = %v", err)
	}
	ev, err := pipeline.DecodeRunStarted(bus.CloudEvent{Data: map[string]any{
		"runId": "r", "projectId": "p", "ticketRef": "T", "pass": 2, "mode": "retest", "phase": "intake", "fromStage": "S09",
	}})
	if err != nil || ev.Phase != "" || ev.FromStage != "S09" {
		t.Errorf("DecodeRunStarted = %+v, %v; want phase ignored, fromStage S09", ev, err)
	}
	if _, err := pipeline.DecodeRunStarted(bus.CloudEvent{Data: map[string]any{"runId": "r", "projectId": "p", "fromStage": "S99"}}); !errors.Is(err, pipeline.ErrInvalidEvent) {
		t.Errorf("unknown fromStage error = %v", err)
	}
	if err := pipeline.Subscribe(bus.NewSubscriber("qa-worker", bus.NewMemoryDedupe(nil)), h.Runner); err != nil {
		t.Errorf("Subscribe: %v", err)
	}
}

func TestPipeline_AC7_NewRunnerRequiresItsDependencies(t *testing.T) {
	for name, o := range map[string]pipeline.Options{
		"store": {Queue: workqueue.New(workqueue.NewMemStore(), nil), Events: bus.NewFakeBus("x")},
		"queue": {Store: pipeline.NewMemStore(), Events: bus.NewFakeBus("x")},
		"bus":   {Store: pipeline.NewMemStore(), Queue: workqueue.New(workqueue.NewMemStore(), nil)},
	} {
		if _, err := pipeline.NewRunner(o); err == nil {
			t.Errorf("NewRunner without %s succeeded", name)
		}
	}
}

func TestPipeline_AC7_UnknownRunIsAnError(t *testing.T) {
	h := pipelinetest.New(t, pipelinetest.Options{}, ticket())
	err := h.Runner.Handle(context.Background(), pipeline.RunStarted{RunID: "nope", ProjectID: pipelinetest.ProjectID})
	if !errors.Is(err, pipeline.ErrRunNotFound) {
		t.Fatalf("Handle(unknown run) = %v, want ErrRunNotFound", err)
	}
}

func TestPipeline_AC7_RunContextCarriesConfigMemoryTicketAndPrevious(t *testing.T) {
	var got *pipeline.RunContext
	s := fn{id: "S02", run: func(_ context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
		got = rc
		return pipeline.StageOutput{Output: map[string]any{"passed": true}}, nil
	}}
	pipelinetest.RunWith(t, pipelinetest.Options{
		Prepare: func(h *pipelinetest.Harness) {
			h.Deps.Config.(*fakes.ConfigReader).Set(pipelinetest.ProjectID, common.ProjectConfig{Pipeline: &common.PipelineConfig{PlanApproval: true}}, nil)
			mem := h.Deps.Memory.(*fakes.Memory)
			e, err := mem.Propose(context.Background(), common.MemoryEntry{ProjectID: pipelinetest.ProjectID, Section: common.MemorySectionPurpose, Body: "make run", Status: common.MemoryStatusProposed, Confidence: 1})
			if err != nil {
				t.Fatalf("seed memory: %v", err)
			}
			if _, err := mem.Confirm(context.Background(), e.ID, "u"); err != nil {
				t.Fatalf("confirm memory: %v", err)
			}
		},
	}, ticket(), s)
	if got == nil {
		t.Fatal("S02 did not run")
	}
	if got.Ticket == nil || got.Ticket.Key != "FQA-1" {
		t.Errorf("Ticket = %+v", got.Ticket)
	}
	if got.Project == nil || got.Project.Pipeline == nil || !got.Project.Pipeline.PlanApproval {
		t.Errorf("Project = %+v, want the merged config", got.Project)
	}
	if len(got.Memory) != 1 || got.Memory[0].Body != "make run" {
		t.Errorf("Memory = %+v", got.Memory)
	}
	if got.Events == nil || got.Queue == nil || got.Adapters.Tracker == nil {
		t.Error("Events, Queue or Adapters missing from the RunContext")
	}
	if _, ok := got.Output(common.StageS00); !ok {
		t.Error("S00 output not readable by S02")
	}
}
