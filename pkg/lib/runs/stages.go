package runs

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"

// phaseRange is the first and last stage of each phase; S03b sits between S03
// and S04 and belongs to phase B.
var phaseRange = map[common.Phase][2]common.StageID{
	common.PhaseA: {common.StageS00, common.StageS02},
	common.PhaseB: {common.StageS03, common.StageS07},
	common.PhaseC: {common.StageS08, common.StageS11},
}

// PhaseStages returns the stages of phase p in pipeline order, or nil for a
// phase that is not A, B or C.
func PhaseStages(p common.Phase) []common.StageID {
	r, ok := phaseRange[p]
	if !ok {
		return nil
	}
	all := common.StageS00.Values()
	var out []common.StageID
	in := false
	for _, s := range all {
		if s == r[0] {
			in = true
		}
		if in {
			out = append(out, s)
		}
		if s == r[1] {
			break
		}
	}
	return out
}
