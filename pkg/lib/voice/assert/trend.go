package assert

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Note codes a trend can raise.
const (
	NoteWERDrift     = "wer_drift"
	NoteLatencyDrift = "latency_drift"
)

// P95 is the nearest-rank 95th percentile; 0 for no values.
func P95(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	return s[int(math.Ceil(0.95*float64(len(s))))-1]
}

func mean(values []float64) float64 {
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// Summarize is the PassSummary of the current call: its overall WER and the p95
// of its e2e_latency_ms values.
func Summarize(wer float64, obs Observations) PassSummary {
	return PassSummary{WER: wer, LatencyP95Ms: P95(obs.Metrics[MetricE2ELat])}
}

// EvalTrend compares current with the mean of the last TrendWindow prior passes
// (history is oldest first). A WER increase above WERDrift raises a wer_drift
// note, a p95 latency increase above LatencyDrift (a fraction) raises a
// latency_drift note. The target selects "wer", "latency" or, when empty, both;
// a threshold above 0 replaces the matching limit. Notes make the result a
// risk, never a failure. Improvements and an empty history raise nothing.
func EvalTrend(a common.VoiceAgentAssertion, history []PassSummary, current PassSummary, cfg Config) AssertionResult {
	cfg = cfg.withDefaults()
	res := AssertionResult{Kind: a.Kind, Target: a.Target, Status: StatusPass, Op: "<=", Threshold: a.Threshold}
	target := strings.TrimSpace(a.Target)
	if target != "" && target != targetWER && target != targetLatency {
		return errResult(a, common.ClassTestDefect, "trend: unknown target %q (wer, latency)", target)
	}
	if len(history) > cfg.TrendWindow {
		history = history[len(history)-cfg.TrendWindow:]
	}
	if len(history) == 0 {
		res.Evidence = []string{"trend: no prior passes of this scenario, nothing to compare"}
		return res
	}
	if target == "" || target == targetWER {
		limit := cfg.WERDrift
		if target == targetWER && a.Threshold > 0 {
			limit = a.Threshold
		}
		priors := make([]float64, len(history))
		for i, h := range history {
			priors[i] = h.WER
		}
		base := mean(priors)
		drift := current.WER - base
		res.Observed = drift
		res.Evidence = append(res.Evidence, fmt.Sprintf("wer: current %s, prior passes %s, baseline %s, drift %+.4f, limit %s",
			rounded(current.WER), list(priors), rounded(base), drift, rounded(limit)))
		if drift > limit {
			res.Status = StatusRisk
			res.Notes = append(res.Notes, Note{
				Code: NoteWERDrift,
				Message: fmt.Sprintf("WER %s is %s above the baseline %s of the last %d passes (limit %s)",
					rounded(current.WER), rounded(drift), rounded(base), len(priors), rounded(limit)),
				Values: map[string]float64{"current": current.WER, "baseline": base, "drift": drift, "limit": limit},
			})
		}
	}
	if target == "" || target == targetLatency {
		limit := cfg.LatencyDrift
		if target == targetLatency && a.Threshold > 0 {
			limit = a.Threshold
		}
		var priors []float64
		for _, h := range history {
			if h.LatencyP95Ms > 0 {
				priors = append(priors, h.LatencyP95Ms)
			}
		}
		if len(priors) > 0 && current.LatencyP95Ms > 0 {
			base := mean(priors)
			drift := (current.LatencyP95Ms - base) / base
			if target == targetLatency {
				res.Observed = drift
			}
			res.Evidence = append(res.Evidence, fmt.Sprintf("latency p95: current %s ms, prior passes %s, baseline %s ms, drift %+.1f%%, limit %.1f%%",
				num(current.LatencyP95Ms), list(priors), num(base), drift*100, limit*100))
			if drift > limit {
				res.Status = StatusRisk
				res.Notes = append(res.Notes, Note{
					Code: NoteLatencyDrift,
					Message: fmt.Sprintf("p95 latency %s ms is %.1f%% above the baseline %s ms of the last %d passes (limit %.1f%%)",
						num(current.LatencyP95Ms), drift*100, num(base), len(priors), limit*100),
					Values: map[string]float64{"current": current.LatencyP95Ms, "baseline": base, "drift": drift, "limit": limit},
				})
			}
		}
	}
	for _, n := range res.Notes {
		res.Evidence = append(res.Evidence, "RISK "+n.Code+": "+n.Message)
	}
	return res
}

func list(values []float64) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = num(v)
	}
	return "[" + strings.Join(parts, " ") + "]"
}
