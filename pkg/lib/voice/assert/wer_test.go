package assert

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func evaluateSample(t *testing.T, turns []common.VoiceTurn, assertions ...common.VoiceAgentAssertion) VoiceRunResult {
	t.Helper()
	res, err := (&Evaluator{}).Evaluate(context.Background(), Input{
		Scenario:  common.VoiceScenario{ID: "01SCN", Route: "12345", ACIDs: []string{"AC-1"}, Turns: turns, AgentAssertions: assertions},
		Run:       common.TwowayRunResult{TransactionID: "tx-1"},
		Artifacts: Artifacts{Transcript: sample(t, "sample_transcript.json")},
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	return res
}

func TestAssert_AC1_werOnSampleTranscript(t *testing.T) {
	obs, err := Normalize(Artifacts{Transcript: sample(t, "sample_transcript.json")})
	if err != nil {
		t.Fatal(err)
	}
	rep := ComputeWER(scriptMatchingSample(), obs.Turns)
	if len(rep.Turns) != 3 {
		t.Fatalf("turn groups = %d, want 3", len(rep.Turns))
	}
	for _, turn := range rep.Turns {
		if turn.WER > 0.05 {
			t.Errorf("turn %d WER = %v, want <= 0.05", turn.Index, turn.WER)
		}
	}
	if rep.Overall > 0.05 {
		t.Errorf("overall WER = %v, want <= 0.05", rep.Overall)
	}
	near(t, "overall", rep.Overall, 0)

	res := evaluateSample(t, scriptMatchingSample(), asserts(KindWER, "overall", 0.05), asserts(KindWER, "turns", 0.05))
	if !res.Passed || res.Classification != "" {
		t.Errorf("wer assertions did not pass: %+v", res)
	}
	for _, a := range res.Agent {
		if a.Status != StatusPass {
			t.Errorf("%s = %s, want pass", a.Key(), a.Status)
		}
	}
}

func TestAssert_AC1_twoSubstitutionsRaiseTurnWER(t *testing.T) {
	script := scriptMatchingSample()
	script[0].Text = strings.NewReplacer("calling", "called", "recorded", "taped").Replace(script[0].Text)
	obs, err := Normalize(Artifacts{Transcript: sample(t, "sample_transcript.json")})
	if err != nil {
		t.Fatal(err)
	}
	rep := ComputeWER(script, obs.Turns)
	near(t, "turn 0 WER", rep.Turns[0].WER, 2.0/19.0)
	near(t, "turn 1 WER", rep.Turns[1].WER, 0)
	near(t, "turn 2 WER", rep.Turns[2].WER, 0)
	near(t, "overall WER", rep.Overall, 2.0/26.0)
	near(t, "agent WER", rep.ByParty[PartyAgent], 2.0/20.0)
	near(t, "caller WER", rep.ByParty[PartyCaller], 0)

	res := evaluateSample(t, script, asserts(KindWER, "turn:0", 0.05), asserts(KindWER, "overall", 0.15))
	if got := res.Agent[0]; got.Status != StatusFail {
		t.Errorf("turn:0 at 0.05 = %s, want fail (observed %v)", got.Status, got.Observed)
	}
	near(t, "turn:0 observed", res.Agent[0].Observed, 2.0/19.0)
	if got := res.Agent[1]; got.Status != StatusPass {
		t.Errorf("overall at 0.15 = %s, want pass", got.Status)
	}
	if res.Classification != common.ClassProduct {
		t.Errorf("classification = %q, want product", res.Classification)
	}
}

func TestAssert_AC5_tokensNormalizeText(t *testing.T) {
	cases := map[string][]string{
		"Thank you, for calling us.":       {"thank", "you", "for", "calling", "us"},
		"I'll send it  right\tnow!":        {"ill", "send", "it", "right", "now"},
		"Press 1; then #2 (please)":        {"press", "1", "then", "2", "please"},
		"Por favor, pulse 1.":              {"por", "favor", "pulse", "1"},
		"3.5% — okay":                      {"3", "5", "okay"},
		"   ":                              {},
		"Ahorita te mando mensaje.\nTeams": {"ahorita", "te", "mando", "mensaje", "teams"},
	}
	for in, want := range cases {
		if got := Tokens(in); !reflect.DeepEqual(got, want) {
			t.Errorf("Tokens(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestAssert_AC5_distanceIsLevenshteinOverWords(t *testing.T) {
	cases := []struct {
		ref, hyp string
		want     int
	}{
		{"a b c", "a b c", 0},
		{"a b c", "a x c", 1},
		{"a b c", "a c", 1},
		{"a b c", "a b c d", 1},
		{"a b c", "", 3},
		{"", "a b", 2},
		{"kitten sat", "sitting sat on", 2},
	}
	for _, c := range cases {
		if got := Distance(Tokens(c.ref), Tokens(c.hyp)); got != c.want {
			t.Errorf("Distance(%q, %q) = %d, want %d", c.ref, c.hyp, got, c.want)
		}
	}
}

func TestAssert_AC5_werAlignsRunsPerParty(t *testing.T) {
	obs := []Observation{
		{Party: PartyAgent, Text: "welcome to the store"},
		{Party: PartyAgent, Text: "how can I help"},
		{Party: PartyCaller, Text: "I want a refund"},
	}
	script := []common.VoiceTurn{
		{Party: "agent", Text: "welcome to the store"},
		{Party: "agent", Text: "how can I help"},
		{Party: "caller", Text: "I want a refund"},
		{Party: "caller", Text: "thank you"},
	}
	rep := ComputeWER(script, obs)
	if len(rep.Turns) != 2 {
		t.Fatalf("turn groups = %d, want 2 (consecutive same-party turns merge)", len(rep.Turns))
	}
	near(t, "agent group", rep.Turns[0].WER, 0)
	near(t, "caller group", rep.Turns[1].WER, 2.0/6.0)

	rep = ComputeWER([]common.VoiceTurn{
		{Party: "agent", Text: "welcome"},
		{Party: "caller", Text: "hello there"},
		{Party: "agent", Text: "goodbye now"},
	}, []Observation{
		{Party: PartyAgent, Text: "greeting nobody scripted"},
		{Party: PartyCaller, Text: "hello there"},
	})
	if !rep.Turns[2].Missing || rep.Turns[2].WER != 1 {
		t.Errorf("a turn never heard must score WER 1 and be marked missing: %+v", rep.Turns[2])
	}
	if rep.Turns[0].Missing || rep.Turns[0].Hypothesis != "greeting nobody scripted" {
		t.Errorf("first agent run pairs with the first scripted agent turn: %+v", rep.Turns[0])
	}
	if rep.UnscriptedRuns != 0 {
		t.Errorf("UnscriptedRuns = %d, want 0", rep.UnscriptedRuns)
	}

	rep = ComputeWER([]common.VoiceTurn{{Party: "caller", Text: "hi"}}, []Observation{
		{Party: PartyAgent, Text: "route greeting"}, {Party: PartyCaller, Text: "hi"}, {Party: PartyAgent, Text: "bye"},
	})
	if rep.UnscriptedRuns != 2 || rep.Overall != 0 {
		t.Errorf("unscripted runs = %d overall = %v, want 2 and 0", rep.UnscriptedRuns, rep.Overall)
	}
}

func TestAssert_AC5_werSkipsTurnsWithoutSpeech(t *testing.T) {
	rep := ComputeWER([]common.VoiceTurn{
		{Party: "caller", DTMF: "1"},
		{Party: "caller", Text: "hello"},
	}, []Observation{{Party: PartyCaller, Text: "hello"}})
	if len(rep.Turns) != 1 || rep.Overall != 0 {
		t.Errorf("report = %+v", rep)
	}
}

func TestAssert_AC5_werTargetsAndErrors(t *testing.T) {
	script := scriptMatchingSample()
	script[1].Text = "Ahorita te mando un mensaje por Teams."
	res := evaluateSample(t, script,
		asserts(KindWER, "caller", 0.1),
		asserts(KindWER, "agent", 0.1),
		asserts(KindWER, "", 0),
		asserts(KindWER, "turn:7", 0.1),
		asserts(KindWER, "nonsense", 0.1),
	)
	want := []Status{StatusFail, StatusPass, StatusPass, StatusError, StatusError}
	for i, w := range want {
		if res.Agent[i].Status != w {
			t.Errorf("assertion %d (%s) = %s, want %s: %v", i, res.Agent[i].Key(), res.Agent[i].Status, w, res.Agent[i].Evidence)
		}
	}
	near(t, "caller observed", res.Agent[0].Observed, 1.0/7.0)
	if res.Agent[2].Threshold != 0.15 {
		t.Errorf("threshold 0 must use the gate default 0.15, got %v", res.Agent[2].Threshold)
	}
	none := evaluateSample(t, nil, asserts(KindWER, "overall", 0.1))
	if none.Agent[0].Status != StatusError || none.Agent[0].Cause != common.ClassTestDefect {
		t.Errorf("an assertion over no scripted text must be a test_defect error: %+v", none.Agent[0])
	}
}
