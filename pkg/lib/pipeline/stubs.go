package pipeline

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// stubStage stands in for a stage whose ticket has not landed. It spends
// nothing, writes {"stub": true} plus the keys its schema requires, and
// reports ok. S01 reports skipped until W-004 builds the completeness gate.
type stubStage struct{ id common.StageID }

// ID implements Stage.
func (s stubStage) ID() common.StageID { return s.id }

// Run implements Stage.
func (s stubStage) Run(_ context.Context, rc *RunContext) (StageOutput, error) {
	if s.id == common.StageS01 {
		return StageOutput{
			Status: common.StageStatusSkipped,
			Reason: "completeness gate not built yet (W-004)",
			Output: map[string]any{"stub": true, "reason": "completeness gate not built yet (W-004)"},
		}, nil
	}
	return StageOutput{Output: stubOutput(s.id, rc.Run)}, nil
}

func stubScore(kind string) map[string]any {
	return map[string]any{"kind": kind, "score": 0}
}

// stubOutput is the smallest document that satisfies schemas/stage-<id>.json.
// The overall of the placeholder run is risk: no stage has produced evidence.
func stubOutput(id common.StageID, run *common.Run) map[string]any {
	out := map[string]any{"stub": true}
	switch id {
	case common.StageS00:
		out["runId"], out["ticketRef"], out["source"] = run.ID, run.TicketRef, string(common.TicketSourceApi)
		out["pass"], out["mode"] = run.Pass, string(run.Mode)
	case common.StageS02:
		out["passed"] = true
	case common.StageS03:
		out["impact"], out["areas"] = map[string]any{}, map[string]any{}
	case common.StageS03b:
		out["howTo"] = map[string]any{}
	case common.StageS04:
		out["task"], out["testing"], out["blastRadius"] = stubScore("task"), stubScore("testing"), stubScore("blastRadius")
	case common.StageS05:
		out["coverage"], out["regression"] = map[string]any{}, map[string]any{}
	case common.StageS06:
		out["plan"] = map[string]any{
			"cases":     []any{map[string]any{"id": "stub-1", "acIds": []any{"AC-1"}, "kind": "manual"}},
			"estimates": map[string]any{"cases": 1},
		}
		out["steps"] = map[string]any{"revision": 1, "status": "in_review", "source": "ai", "steps": []any{
			map[string]any{"id": "stub-1", "acId": "AC-1", "order": 1, "action": "stub", "expected": "stub", "kind": "manual"},
		}}
	case common.StageS07:
		out["tickets"] = []any{}
	case common.StageS10:
		out["runId"], out["projectId"], out["ticketRef"], out["pass"] = run.ID, run.ProjectID, run.TicketRef, run.Pass
		out["overall"] = string(common.OverallRisk)
	}
	return out
}

// NewStubRegistry returns a registry holding the 13 stub stages.
func NewStubRegistry() *Registry {
	r := NewRegistry()
	for _, id := range stageOrder {
		r.Register(stubStage{id: id})
	}
	return r
}
