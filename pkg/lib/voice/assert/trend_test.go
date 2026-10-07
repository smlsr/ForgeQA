package assert

import (
	"context"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func priors(wers ...float64) []PassSummary {
	out := make([]PassSummary, len(wers))
	for i, w := range wers {
		out[i] = PassSummary{WER: w}
	}
	return out
}

func TestAssert_AC4_trendWERDriftNote(t *testing.T) {
	r := EvalTrend(asserts(KindTrend, "", 0), priors(0.04, 0.05, 0.04), PassSummary{WER: 0.12}, Config{})
	if r.Status != StatusRisk {
		t.Fatalf("status = %s, want risk", r.Status)
	}
	if len(r.Notes) != 1 || r.Notes[0].Code != "wer_drift" {
		t.Fatalf("notes = %+v, want one wer_drift", r.Notes)
	}
	v := r.Notes[0].Values
	near(t, "current", v["current"], 0.12)
	near(t, "baseline", v["baseline"], (0.04+0.05+0.04)/3)
	near(t, "drift", v["drift"], 0.12-(0.04+0.05+0.04)/3)
	near(t, "limit", v["limit"], 0.05)
	text := strings.Join(r.Evidence, "\n")
	for _, want := range []string{"RISK wer_drift", "current 0.1200", "[0.04 0.05 0.04]"} {
		if !strings.Contains(text, want) {
			t.Errorf("evidence lacks %q:\n%s", want, text)
		}
	}
}

func TestAssert_AC4_withinLimitsNoNote(t *testing.T) {
	r := EvalTrend(asserts(KindTrend, "", 0), priors(0.04, 0.05, 0.04), PassSummary{WER: 0.06}, Config{})
	if r.Status != StatusPass || len(r.Notes) != 0 {
		t.Errorf("0.06 is within 0.05 of the 0.0433 baseline: %s %+v", r.Status, r.Notes)
	}
	better := EvalTrend(asserts(KindTrend, "", 0), priors(0.2, 0.2, 0.2), PassSummary{WER: 0.01}, Config{})
	if better.Status != StatusPass || len(better.Notes) != 0 {
		t.Errorf("an improvement is never a note: %+v", better)
	}
	empty := EvalTrend(asserts(KindTrend, "", 0), nil, PassSummary{WER: 0.9}, Config{})
	if empty.Status != StatusPass || len(empty.Notes) != 0 {
		t.Errorf("no history, nothing to compare: %+v", empty)
	}
}

func TestAssert_AC5_trendWindowKeepsTheLastNPasses(t *testing.T) {
	history := priors(0.9, 0.9, 0.04, 0.05, 0.04)
	r := EvalTrend(asserts(KindTrend, "wer", 0), history, PassSummary{WER: 0.5}, Config{})
	near(t, "baseline of the last 3", r.Notes[0].Values["baseline"], (0.04+0.05+0.04)/3)
	r = EvalTrend(asserts(KindTrend, "wer", 0), history, PassSummary{WER: 0.5}, Config{TrendWindow: 5})
	near(t, "baseline of all 5", r.Notes[0].Values["baseline"], (0.9+0.9+0.04+0.05+0.04)/5)
}

func TestAssert_AC5_trendLimitsAndTargets(t *testing.T) {
	hist := []PassSummary{{WER: 0.04, LatencyP95Ms: 1000}, {WER: 0.04, LatencyP95Ms: 1000}, {WER: 0.04, LatencyP95Ms: 1000}}
	cur := PassSummary{WER: 0.04, LatencyP95Ms: 1250}
	r := EvalTrend(asserts(KindTrend, "", 0), hist, cur, Config{})
	if r.Status != StatusRisk || len(r.Notes) != 1 || r.Notes[0].Code != "latency_drift" {
		t.Fatalf("25%% above the baseline: %s %+v", r.Status, r.Notes)
	}
	near(t, "latency drift", r.Notes[0].Values["drift"], 0.25)
	if r := EvalTrend(asserts(KindTrend, "", 0), hist, PassSummary{WER: 0.04, LatencyP95Ms: 1200}, Config{}); r.Status != StatusPass {
		t.Errorf("exactly 20%% is within the limit: %+v", r.Notes)
	}
	if r := EvalTrend(asserts(KindTrend, "latency", 0.5), hist, cur, Config{}); r.Status != StatusPass {
		t.Errorf("a threshold of 0.5 replaces the latency limit: %+v", r.Notes)
	}
	if r := EvalTrend(asserts(KindTrend, "wer", 0), hist, PassSummary{WER: 0.5, LatencyP95Ms: 5000}, Config{}); len(r.Notes) != 1 || r.Notes[0].Code != "wer_drift" {
		t.Errorf("target wer must ignore latency: %+v", r.Notes)
	}
	if r := EvalTrend(asserts(KindTrend, "wer", 0.5), hist, PassSummary{WER: 0.5}, Config{}); r.Status != StatusPass {
		t.Errorf("a threshold of 0.5 replaces the WER limit: %+v", r.Notes)
	}
	both := EvalTrend(asserts(KindTrend, "", 0), hist, PassSummary{WER: 0.5, LatencyP95Ms: 5000}, Config{})
	if len(both.Notes) != 2 {
		t.Errorf("both drifts are reported: %+v", both.Notes)
	}
	if r := EvalTrend(asserts(KindTrend, "colour", 0), hist, cur, Config{}); r.Status != StatusError {
		t.Errorf("unknown target: %+v", r)
	}
	noLatency := EvalTrend(asserts(KindTrend, "", 0), priors(0.04), PassSummary{WER: 0.04, LatencyP95Ms: 9999}, Config{})
	if noLatency.Status != StatusPass {
		t.Errorf("without prior latency there is nothing to compare: %+v", noLatency.Notes)
	}
}

func TestAssert_AC5_p95AndSummary(t *testing.T) {
	if P95(nil) != 0 || P95([]float64{7}) != 7 {
		t.Error("P95 of nothing is 0 and of one value is that value")
	}
	vals := make([]float64, 20)
	for i := range vals {
		vals[i] = float64(i + 1)
	}
	if got := P95(vals); got != 19 {
		t.Errorf("P95(1..20) = %v, want 19 (nearest rank)", got)
	}
	obs := Observations{Metrics: map[string][]float64{MetricE2ELat: {900, 1300}}}
	if s := Summarize(0.07, obs); s.WER != 0.07 || s.LatencyP95Ms != 1300 {
		t.Errorf("Summarize = %+v", s)
	}
}

func TestAssert_AC4_trendThroughEvaluate(t *testing.T) {
	art := Artifacts{
		Transcript: sample(t, "sample_transcript.json"),
		Stats:      statsJSON(t, map[string]float64{MetricE2ELat: 2000}),
	}
	script := scriptMatchingSample()
	script[2].Text = "Fine thanks goodbye"
	res, err := (&Evaluator{}).Evaluate(context.Background(), Input{
		Scenario: common.VoiceScenario{ID: "01SCN", ACIDs: []string{"AC-4"}, Turns: script,
			AgentAssertions: []common.VoiceAgentAssertion{asserts(KindWER, "overall", 0.5), asserts(KindTrend, "", 0)}},
		Run:       common.TwowayRunResult{TransactionID: "tx"},
		Artifacts: art,
		History:   []PassSummary{{WER: 0.0, LatencyP95Ms: 1000}, {WER: 0.0, LatencyP95Ms: 1000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	trend := res.Agent[1]
	if trend.Status != StatusRisk || len(trend.Notes) != 2 {
		t.Fatalf("the current WER and p95 latency both drifted: %+v", trend)
	}
	if res.Classification != "" || !res.Passed {
		t.Errorf("a trend note is a RISK note, not a failure: classification %q passed %v", res.Classification, res.Passed)
	}
	if res.PerAC[0].Status != common.AcStatusRisk {
		t.Errorf("per-AC status = %s, want risk", res.PerAC[0].Status)
	}
}
