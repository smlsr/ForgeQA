package assert

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func evaluateWith(t *testing.T, models ports.Models, cfg Config, art Artifacts, a ...common.VoiceAgentAssertion) VoiceRunResult {
	t.Helper()
	res, err := (&Evaluator{Models: models, Config: cfg}).Evaluate(context.Background(), Input{
		Scenario:  common.VoiceScenario{ID: "01SCN", ACIDs: []string{"AC-2", "AC-3"}, AgentAssertions: a},
		Run:       common.TwowayRunResult{TransactionID: "tx"},
		Artifacts: art,
		RunID:     "run-9",
		Stage:     common.StageS09,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	return res
}

func adequateTranscript(t *testing.T) Artifacts {
	return Artifacts{Transcript: sample(t, "sample_transcript.json")}
}

func mistranslatedTranscript(t *testing.T) Artifacts {
	return Artifacts{Transcript: transcriptJSON(t, "",
		[3]string{"agent", "Thank you for calling us.", mistranslationMarker},
		[3]string{"caller", "Ahorita te mando mensaje por Teams.", "I'll send you a message on Teams right now."},
	)}
}

func TestAssert_AC2_judgePassesAdequateFailsMistranslation(t *testing.T) {
	judge := mockJudge()
	good := evaluateWith(t, judge, Config{}, adequateTranscript(t), asserts(KindJudge, "translation", 4)).Agent[0]
	if good.Status != StatusPass || good.Observed != 5 {
		t.Errorf("adequate pairs: %s observed %v, want pass 5", good.Status, good.Observed)
	}
	bad := evaluateWith(t, judge, Config{}, mistranslatedTranscript(t), asserts(KindJudge, "translation", 4)).Agent[0]
	if bad.Status != StatusFail || bad.Observed != 2 {
		t.Errorf("mistranslation: %s observed %v, want fail 2", bad.Status, bad.Observed)
	}
	if !strings.Contains(bad.Reasoning, "did not say") || !strings.Contains(strings.Join(bad.Evidence, "\n"), bad.Reasoning) {
		t.Errorf("the rubric reasoning must be attached: reasoning=%q evidence=%v", bad.Reasoning, bad.Evidence)
	}
}

func TestAssert_AC2_judgeUsesGateDefaultAndCapsTheCall(t *testing.T) {
	judge := mockJudge()
	r := evaluateWith(t, judge, Config{JudgeMin: 3, JudgeMaxPairs: 2, JudgeMaxTokens: 123, JudgeModel: "qa-judge-lite"},
		adequateTranscript(t), asserts(KindJudge, "", 0)).Agent[0]
	if r.Threshold != 3 || r.Op != ">=" {
		t.Errorf("threshold 0 must use judgeMin: %v %s", r.Threshold, r.Op)
	}
	if len(judge.requests) != 1 {
		t.Fatalf("one completion per judge assertion, got %d", len(judge.requests))
	}
	req := judge.requests[0]
	if req.Logical != "qa-judge-lite" || req.MaxTokens != 123 || req.JSONSchema == nil || req.RunID != "run-9" || req.Stage != common.StageS09 {
		t.Errorf("request = %+v", req)
	}
	if n := strings.Count(req.Messages[0].Content, `"translation"`); n != 2 {
		t.Errorf("pairs sent = %d, want the cap of 2", n)
	}
}

func TestAssert_AC5_judgeErrorsAreResultsNotPanics(t *testing.T) {
	art := adequateTranscript(t)
	j := asserts(KindJudge, "translation", 4)
	if r := evaluateWith(t, nil, Config{}, art, j).Agent[0]; r.Status != StatusError || r.Cause != common.ClassInfra {
		t.Errorf("no model router: %+v", r)
	}
	budget := &scriptedModels{answer: func(common.ModelRequest) (common.ModelResponse, error) {
		return common.ModelResponse{}, fmt.Errorf("spend: %w", ports.ErrBudgetExceeded)
	}}
	r := evaluateWith(t, budget, Config{}, art, j)
	if r.Agent[0].Status != StatusError || r.Classification != common.ClassInfra {
		t.Errorf("model failure: %+v classification %q", r.Agent[0], r.Classification)
	}
	if !strings.Contains(r.Agent[0].Evidence[0], "budget") {
		t.Errorf("the cause must be in the evidence: %v", r.Agent[0].Evidence)
	}
	unscripted := fakes.NewModels()
	if r := evaluateWith(t, unscripted, Config{}, art, j).Agent[0]; r.Status != StatusError {
		t.Errorf("an answer without a score is an error: %+v", r)
	}
	for _, score := range []string{"0", "6", `"high"`} {
		bad := &scriptedModels{answer: func(common.ModelRequest) (common.ModelResponse, error) {
			return common.ModelResponse{Text: `{"score":` + score + `,"reasoning":"x"}`}, nil
		}}
		if r := evaluateWith(t, bad, Config{}, art, j).Agent[0]; r.Status != StatusError {
			t.Errorf("score %s must be rejected: %+v", score, r)
		}
	}
	textOnly := &scriptedModels{answer: func(common.ModelRequest) (common.ModelResponse, error) {
		return common.ModelResponse{Text: `{"score":4,"reasoning":"ok"}`}, nil
	}}
	if r := evaluateWith(t, textOnly, Config{}, art, j).Agent[0]; r.Status != StatusPass {
		t.Errorf("a text-only JSON answer is accepted: %+v", r)
	}
	noPairs := Artifacts{Transcript: transcriptJSON(t, "", [3]string{"agent", "hello", ""})}
	if r := evaluateWith(t, mockJudge(), Config{}, noPairs, j).Agent[0]; r.Status != StatusError || r.Cause != common.ClassEnvironment {
		t.Errorf("a transcript without translations is an environment error: %+v", r)
	}
	if r := evaluateWith(t, mockJudge(), Config{}, art, asserts(KindJudge, "tone", 4)).Agent[0]; r.Status != StatusError {
		t.Errorf("unknown target: %+v", r)
	}
}

func TestAssert_AC3_timingFailsAt900PassesWithinThreshold(t *testing.T) {
	art := Artifacts{
		Transcript: sample(t, "sample_transcript.json"),
		Stats:      statsJSON(t, map[string]float64{MetricTTSTTFA: 900, MetricE2ELat: 1500}),
		QA:         sample(t, "sample_qa.json"),
	}
	res := evaluateWith(t, nil, Config{}, art,
		asserts(KindTiming, MetricTTSTTFA, 700),
		asserts(KindTiming, MetricE2ELat, 2000),
		asserts(KindTiming, MetricDeadAir, 10),
	)
	ttfa := res.Agent[0]
	if ttfa.Status != StatusFail || ttfa.Observed != 900 || ttfa.Threshold != 700 || ttfa.Op != "<=" {
		t.Errorf("tts_ttfa_ms: %+v, want fail observed 900 threshold 700", ttfa)
	}
	if !strings.Contains(ttfa.Evidence[0], "observed 900") {
		t.Errorf("the evidence must state observed 900: %v", ttfa.Evidence)
	}
	if got := res.Agent[1]; got.Status != StatusPass || got.Observed != 1500 {
		t.Errorf("e2e_latency_ms within threshold: %+v", got)
	}
	if got := res.Agent[2]; got.Status != StatusPass || got.Observed != 8 {
		t.Errorf("dead_air_time from QA: %+v", got)
	}
	edge := evaluateWith(t, nil, Config{}, art, asserts(KindTiming, MetricTTSTTFA, 900)).Agent[0]
	if edge.Status != StatusPass {
		t.Errorf("a value equal to the threshold passes: %+v", edge)
	}
}

func TestAssert_AC5_timingErrors(t *testing.T) {
	art := Artifacts{Transcript: sample(t, "sample_transcript.json"), Stats: statsJSON(t, map[string]float64{MetricTTSTTFA: 900})}
	res := evaluateWith(t, nil, Config{}, art,
		asserts(KindTiming, MetricE2ELat, 2000),
		asserts(KindTiming, "", 2000),
		asserts(KindTiming, MetricTTSTTFA, 0),
		asserts("mystery", "x", 1),
	)
	wantCause := []common.Classification{common.ClassEnvironment, common.ClassTestDefect, common.ClassTestDefect, common.ClassTestDefect}
	for i, a := range res.Agent {
		if a.Status != StatusError || a.Cause != wantCause[i] {
			t.Errorf("assertion %d: %s cause %q, want error %q", i, a.Status, a.Cause, wantCause[i])
		}
	}
}
