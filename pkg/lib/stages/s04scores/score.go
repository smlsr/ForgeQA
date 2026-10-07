package s04scores

import (
	"math"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Compute returns the three scores for in under w, without rationales. It is a
// pure function: the same in and w give the same integers and the same factor
// tables. w must hold a weight for every factor; use [DefaultWeights] or
// [WithOverrides].
func Compute(in Input, w Weights) common.ScoresOutput {
	return common.ScoresOutput{
		Task:        computeKind(KindTask, &in, w[KindTask]),
		Testing:     computeKind(KindTesting, &in, w[KindTesting]),
		BlastRadius: computeKind(KindBlastRadius, &in, w[KindBlastRadius]),
	}
}

func computeKind(kind string, in *Input, weights map[string]float64) common.ComplexityScore {
	defs := factorsOf(kind)
	out := common.ComplexityScore{Kind: kind, Factors: make([]common.ScoreFactor, 0, len(defs))}
	sum := 0.0
	for _, d := range defs {
		weight := weights[d.name]
		value, evidence := d.eval(in)
		value = round4(clamp01(value))
		sum += weight * value
		out.Factors = append(out.Factors, common.ScoreFactor{Name: d.name, Weight: weight, Value: value, Detail: evidence})
	}
	out.Score = clampScore(sum * 100)
	return out
}

func clampScore(v float64) int {
	return int(math.Min(100, math.Max(0, math.Round(v))))
}

// Contribution is a factor's share of the score before rounding: weight x value x 100.
func Contribution(f common.ScoreFactor) float64 { return f.Weight * f.Value * 100 }
