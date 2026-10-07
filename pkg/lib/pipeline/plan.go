package pipeline

import (
	"errors"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ErrNoStages is returned by Plan when the phase, the stage list and fromStage
// leave nothing to run.
var ErrNoStages = errors.New("pipeline: no stages to run")

var phaseRange = map[common.Phase][2]common.StageID{
	common.PhaseA: {common.StageS00, common.StageS02},
	common.PhaseB: {common.StageS03, common.StageS07},
	common.PhaseC: {common.StageS08, common.StageS11},
}

// Selection narrows the stages of a run.
type Selection struct {
	// Phase runs only the stages of phase A (S00-S02), B (S03-S07) or C (S08-S11).
	Phase common.Phase
	// Stages (options.stages) runs only these stages.
	Stages []common.StageID
	// From (fromStage) drops every stage before it.
	From common.StageID
}

// Plan returns the stages to run in pipeline order: all of them by default,
// cut to the phase range, then to options.stages, then to those at or after
// fromStage.
func Plan(sel Selection) ([]common.StageID, error) {
	lo, hi := 0, len(stageOrder)-1
	if sel.Phase != "" {
		r, ok := phaseRange[sel.Phase]
		if !ok {
			return nil, fmt.Errorf("pipeline: unknown phase %q", sel.Phase)
		}
		lo, hi = stageIndex(r[0]), stageIndex(r[1])
	}
	if sel.From != "" {
		i := stageIndex(sel.From)
		if i < 0 {
			return nil, fmt.Errorf("pipeline: unknown fromStage %q", sel.From)
		}
		lo = max(lo, i)
	}
	var only map[common.StageID]bool
	if len(sel.Stages) > 0 {
		only = map[common.StageID]bool{}
		for _, s := range sel.Stages {
			if stageIndex(s) < 0 {
				return nil, fmt.Errorf("pipeline: unknown stage %q in options.stages", s)
			}
			only[s] = true
		}
	}
	var out []common.StageID
	for i := lo; i <= hi; i++ {
		if only == nil || only[stageOrder[i]] {
			out = append(out, stageOrder[i])
		}
	}
	if len(out) == 0 {
		return nil, ErrNoStages
	}
	return out, nil
}
