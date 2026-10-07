package assert

import (
	"context"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func TestAssert_AC5_chrFExactness(t *testing.T) {
	cases := []struct {
		name     string
		ref, hyp string
		want     float64
	}{
		{"identical", "Gracias por llamarnos.", "Gracias por llamarnos.", 1},
		{"whitespace is ignored", "a b c", "abc", 1},
		{"both empty", "", "", 1},
		{"one empty", "abc", "", 0},
		{"nothing shared", "abc", "xyz", 0},
		// orders 1..3 exist: P=R=(2/3+1/2+0)/3, so F = 7/18.
		{"one substituted letter", "abc", "abd", 7.0 / 18.0},
		// orders 1 and 2 exist: P=1, R=(1/2+1/3)/2=5/12, so F2 = 5*1*(5/12)/(4+5/12) = 25/53.
		{"hypothesis is half the reference", "abcd", "ab", 25.0 / 53.0},
		// 3/4 characters, 2/3 bigrams, 1/2 trigrams and 0/1 four-grams match.
		{"case is kept", "Hola", "hola", (3.0/4 + 2.0/3 + 1.0/2 + 0) / 4},
	}
	for _, c := range cases {
		near(t, c.name, ChrF(c.ref, c.hyp), c.want)
	}
}

func TestAssert_AC5_chrFAssertion(t *testing.T) {
	transcript := transcriptJSON(t, "",
		[3]string{"agent", "Thank you for calling us.", "Gracias por llamarnos."},
		[3]string{"caller", "Ahorita te mando mensaje por Teams.", "Te envío un mensaje por Teams ahora mismo."},
	)
	run := func(expected map[int]string, a common.VoiceAgentAssertion) AssertionResult {
		t.Helper()
		res, err := (&Evaluator{}).Evaluate(context.Background(), Input{
			Scenario:             common.VoiceScenario{ACIDs: []string{"AC-2"}, AgentAssertions: []common.VoiceAgentAssertion{a}},
			Run:                  common.TwowayRunResult{TransactionID: "tx"},
			Artifacts:            Artifacts{Transcript: transcript},
			ExpectedTranslations: expected,
		})
		if err != nil {
			t.Fatal(err)
		}
		return res.Agent[0]
	}
	exact := map[int]string{0: "Gracias por llamarnos.", 1: "Te envío un mensaje por Teams ahora mismo."}
	if r := run(exact, asserts(KindChrF, "translation", 0.9)); r.Status != StatusPass {
		t.Errorf("exact translations = %s %v", r.Status, r.Evidence)
	} else {
		near(t, "observed", r.Observed, 1)
	}
	off := map[int]string{0: "Gracias por llamarnos.", 1: "Voy a mandarte un mensaje por Teams."}
	r := run(off, asserts(KindChrF, "", 0.9))
	if r.Status != StatusFail || r.Op != ">=" {
		t.Errorf("a different translation must fail a 0.9 bar: %s observed %v", r.Status, r.Observed)
	}
	want := (1 + ChrF("Voy a mandarte un mensaje por Teams.", "Te envío un mensaje por Teams ahora mismo.")) / 2
	near(t, "mean of the two elements", r.Observed, want)
	if r := run(off, asserts(KindChrF, "", 0)); r.Threshold != 0.5 {
		t.Errorf("threshold 0 must use the default chrF mark 0.5, got %v", r.Threshold)
	}
	if r := run(map[int]string{9: "x"}, asserts(KindChrF, "", 0.5)); r.Status != StatusFail || r.Observed != 0 {
		t.Errorf("an expected element that is not in the transcript scores 0: %+v", r)
	}
	if r := run(nil, asserts(KindChrF, "", 0.5)); r.Status != StatusError || r.Cause != common.ClassTestDefect {
		t.Errorf("no expected translations is a test_defect error: %+v", r)
	}
	if r := run(exact, asserts(KindChrF, "words", 0.5)); r.Status != StatusError {
		t.Errorf("unknown target must be an error: %+v", r)
	}
}
