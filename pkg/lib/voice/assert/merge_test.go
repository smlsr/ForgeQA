package assert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func mergeInput(t *testing.T) Input {
	t.Helper()
	return Input{
		Scenario: common.VoiceScenario{
			ID: "01SCN", Route: "12345", ACIDs: []string{"AC-1", "AC-2", "AC-3"},
			Turns: scriptMatchingSample(),
			AgentAssertions: []common.VoiceAgentAssertion{
				asserts(KindWER, "overall", 0.15),
				asserts(KindTiming, MetricTTSTTFA, 700),
				asserts(KindJudge, "translation", 4),
			},
		},
		Run: common.TwowayRunResult{
			TransactionID: "tx-1", ServerCID: "srv", ClientCID: "cli",
			NativeResults: []common.TestResult{
				{ID: "n1", Name: "greeting_contains_thanks", Status: common.TestStatusPass},
				{ID: "n2", Name: "agent_asr_words", Status: common.TestStatusPass},
				{ID: "n3", Name: "skipped_one", Status: common.TestStatusSkipped},
			},
		},
		Artifacts: Artifacts{
			Transcript: sample(t, "sample_transcript.json"),
			Stats:      statsJSON(t, map[string]float64{MetricTTSTTFA: 500}),
		},
		ACMap: map[string]string{
			"greeting_contains_thanks": "AC-1",
			"agent_asr_words":          "AC-9",
			"wer:overall":              "AC-1",
			"timing:tts_ttfa_ms":       "AC-2",
		},
	}
}

func TestAssert_AC5_mergeProducesPerACStatusGatesAndIDs(t *testing.T) {
	res, err := (&Evaluator{Models: mockJudge()}).Evaluate(context.Background(), mergeInput(t))
	if err != nil {
		t.Fatal(err)
	}
	if res.ScenarioID != "01SCN" || res.Route != "12345" || res.IDs != (RunIDs{TransactionID: "tx-1", ServerCID: "srv", ClientCID: "cli"}) {
		t.Errorf("identity = %+v %s %s", res.IDs, res.ScenarioID, res.Route)
	}
	if len(res.Native) != 3 || len(res.Agent) != 3 {
		t.Fatalf("native %d agent %d, want 3 and 3", len(res.Native), len(res.Agent))
	}
	status := map[string]common.AcStatus{}
	for _, a := range res.PerAC {
		status[a.ACID] = a.Status
	}
	want := map[string]common.AcStatus{"AC-1": common.AcStatusPass, "AC-2": common.AcStatusPass, "AC-3": common.AcStatusPass, "AC-9": common.AcStatusPass}
	for id, w := range want {
		if status[id] != w {
			t.Errorf("%s = %q, want %q", id, status[id], w)
		}
	}
	if got := []string{res.PerAC[0].ACID, res.PerAC[1].ACID, res.PerAC[2].ACID, res.PerAC[3].ACID}; strings.Join(got, ",") != "AC-1,AC-2,AC-3,AC-9" {
		t.Errorf("scenario ACs come first, then mapped extras: %v", got)
	}
	if !strings.Contains(strings.Join(res.PerAC[0].Evidence, "\n"), "native greeting_contains_thanks: pass") ||
		!strings.Contains(strings.Join(res.PerAC[0].Evidence, "\n"), "agent wer:overall: pass") {
		t.Errorf("AC-1 evidence = %v", res.PerAC[0].Evidence)
	}
	if !contains(res.Agent[2].ACIDs, "AC-1") || !contains(res.Agent[2].ACIDs, "AC-3") {
		t.Errorf("an unmapped assertion counts for every scenario AC: %v", res.Agent[2].ACIDs)
	}
	if len(res.Gates) != 2 || res.Gates[0].Name != "voice.werMax" || res.Gates[1].Name != "voice.judgeMin" {
		t.Fatalf("gates = %+v", res.Gates)
	}
	if g := res.Gates[0]; g.Limit != 0.15 || g.Observed != 0 || !g.Passed {
		t.Errorf("werMax gate = %+v", g)
	}
	if g := res.Gates[1]; g.Limit != 4 || g.Observed != 5 || !g.Passed {
		t.Errorf("judgeMin gate = %+v", g)
	}
	if !res.Passed || res.Classification != "" {
		t.Errorf("passed %v classification %q", res.Passed, res.Classification)
	}
	if _, err := json.Marshal(res); err != nil {
		t.Errorf("result must serialize: %v", err)
	}
}

func TestAssert_AC5_mergeFailingNativeAndAgentMarkTheirACs(t *testing.T) {
	in := mergeInput(t)
	in.Run.NativeResults[1].Status = common.TestStatusFail
	in.Artifacts.Stats = statsJSON(t, map[string]float64{MetricTTSTTFA: 900})
	res, err := (&Evaluator{Models: mockJudge()}).Evaluate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]common.AcStatus{}
	for _, a := range res.PerAC {
		status[a.ACID] = a.Status
	}
	if status["AC-9"] != common.AcStatusFail || status["AC-2"] != common.AcStatusFail || status["AC-1"] != common.AcStatusPass {
		t.Errorf("per-AC = %v", status)
	}
	if status["AC-3"] != common.AcStatusPass {
		t.Errorf("AC-3 only has the unmapped judge assertion, which passed: %v", status)
	}
	if res.Classification != common.ClassProduct || res.Passed {
		t.Errorf("classification %q passed %v", res.Classification, res.Passed)
	}
}

func TestAssert_AC5_mergeUntestedAndRiskACs(t *testing.T) {
	in := mergeInput(t)
	in.Scenario.ACIDs = []string{"AC-1", "AC-7"}
	in.Scenario.AgentAssertions = []common.VoiceAgentAssertion{asserts(KindTiming, MetricE2ELat, 100)}
	in.ACMap = map[string]string{"timing:e2e_latency_ms": "AC-1"}
	in.Run.NativeResults = []common.TestResult{{Name: "boom", Status: common.TestStatusError}}
	res, err := (&Evaluator{}).Evaluate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if res.PerAC[0].Status != common.AcStatusRisk {
		t.Errorf("an assertion that could not run leaves its AC at risk, got %q", res.PerAC[0].Status)
	}
	if res.PerAC[1].ACID != "AC-7" || res.PerAC[1].Status != common.AcStatusRisk {
		t.Errorf("the erroring native test counts for every unmapped AC: %+v", res.PerAC[1])
	}
	empty := mergeInput(t)
	empty.Scenario.ACIDs = []string{"AC-1", "AC-5"}
	empty.Scenario.AgentAssertions = nil
	empty.Run.NativeResults = []common.TestResult{{Name: "only", Status: common.TestStatusPass}}
	empty.ACMap = map[string]string{"only": "AC-1"}
	res, err = (&Evaluator{}).Evaluate(context.Background(), empty)
	if err != nil {
		t.Fatal(err)
	}
	if res.PerAC[1].ACID != "AC-5" || res.PerAC[1].Status != common.AcStatusUntested {
		t.Errorf("an AC nothing proves is untested: %+v", res.PerAC[1])
	}
}

func TestAssert_AC5_classificationProductWhenArtifactsPresentAndAssertionFails(t *testing.T) {
	in := mergeInput(t)
	in.Artifacts.Stats = statsJSON(t, map[string]float64{MetricTTSTTFA: 900})
	res, _ := (&Evaluator{Models: mockJudge()}).Evaluate(context.Background(), in)
	if res.Classification != common.ClassProduct {
		t.Errorf("classification = %q, want product", res.Classification)
	}
}

func TestAssert_AC5_classificationEnvironmentWhenArtifactsMissing(t *testing.T) {
	cases := map[string]func(*Input){
		"no transcript":          func(in *Input) { in.Artifacts.Transcript = nil },
		"unparsable transcript":  func(in *Input) { in.Artifacts.Transcript = []byte("{") },
		"driver reports missing": func(in *Input) { in.Run.Missing = []string{"STATS"} },
		"driver hint":            func(in *Input) { in.Run.ClassificationHint = "environment" },
	}
	for name, mutate := range cases {
		in := mergeInput(t)
		mutate(&in)
		in.Run.NativeResults[0].Status = common.TestStatusFail
		res, err := (&Evaluator{Models: mockJudge()}).Evaluate(context.Background(), in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if res.Classification != common.ClassEnvironment || res.Passed {
			t.Errorf("%s: classification %q passed %v, want environment", name, res.Classification, res.Passed)
		}
	}
	in := mergeInput(t)
	in.Artifacts.Transcript = nil
	res, _ := (&Evaluator{Models: mockJudge()}).Evaluate(context.Background(), in)
	for _, a := range res.Agent {
		wantErr := a.Kind != KindTiming
		if (a.Status == StatusError) != wantErr {
			t.Errorf("%s with no transcript: %s", a.Key(), a.Status)
		}
	}
	for _, g := range res.Gates {
		t.Errorf("no gate may be reported from assertions that could not run: %+v", g)
	}
}

func TestAssert_AC5_classificationOtherCases(t *testing.T) {
	in := mergeInput(t)
	res, _ := (&Evaluator{Models: nil}).Evaluate(context.Background(), in)
	if res.Classification != common.ClassInfra {
		t.Errorf("a judge that could not run is infra, got %q", res.Classification)
	}

	in = mergeInput(t)
	in.Scenario.AgentAssertions = []common.VoiceAgentAssertion{asserts(KindWER, "overall", 0.9)}
	in.Scenario.Turns[0].Text = "Five other words go here. If you would like to not be recorded for monitoring purposes, please press 1."
	res, _ = (&Evaluator{}).Evaluate(context.Background(), in)
	if len(res.Gates) != 1 || res.Gates[0].Passed || res.Agent[0].Status != StatusPass {
		t.Fatalf("a loose assertion threshold still trips the project gate: gates %+v assertion %s", res.Gates, res.Agent[0].Status)
	}
	if res.Classification != common.ClassProduct {
		t.Errorf("a failed gate is a product failure, got %q", res.Classification)
	}

	in = mergeInput(t)
	in.Scenario.AgentAssertions = []common.VoiceAgentAssertion{asserts(KindTiming, "", 1)}
	res, _ = (&Evaluator{}).Evaluate(context.Background(), in)
	if res.Classification != common.ClassTestDefect {
		t.Errorf("a malformed assertion is a test defect, got %q", res.Classification)
	}

	in = mergeInput(t)
	in.Scenario.AgentAssertions = []common.VoiceAgentAssertion{asserts(KindTiming, MetricE2ELat, 5), asserts(KindTiming, "", 1)}
	res, _ = (&Evaluator{}).Evaluate(context.Background(), in)
	if res.Classification != common.ClassEnvironment {
		t.Errorf("a missing metric outranks a test defect, got %q", res.Classification)
	}

	in = mergeInput(t)
	in.Run.NativeResults[0].Status = common.TestStatusError
	in.Scenario.AgentAssertions = nil
	res, _ = (&Evaluator{}).Evaluate(context.Background(), in)
	if res.Classification != common.ClassEnvironment {
		t.Errorf("a native test that errored is environment, got %q", res.Classification)
	}

	in = mergeInput(t)
	in.Run.NativeResults[0].Status = common.TestStatusFail
	in.Scenario.AgentAssertions = nil
	res, _ = (&Evaluator{}).Evaluate(context.Background(), in)
	if res.Classification != common.ClassProduct {
		t.Errorf("a failed native test is product, got %q", res.Classification)
	}
}

func TestAssert_AC5_evaluateStopsOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&Evaluator{}).Evaluate(ctx, mergeInput(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func asserterWith(t *testing.T, objects map[string][]byte) (*Asserter, common.TwowayRunResult) {
	t.Helper()
	store := fakes.NewObjectStore()
	for k, v := range objects {
		if _, err := store.Put(context.Background(), k, bytes.NewReader(v), int64(len(v)), "application/json"); err != nil {
			t.Fatal(err)
		}
	}
	run := common.TwowayRunResult{
		TransactionID: "tx-1",
		Artifacts: map[string]string{
			SourceTranscript: "out/tx-1.json", SourceStats: "out/tx-1_stats.json", SourceQA: "out/tx-1_qa.json",
		},
	}
	return &Asserter{Store: store, Models: mockJudge()}, run
}

func TestAssert_AC5_asserterReadsArtifactsFromTheStore(t *testing.T) {
	a, run := asserterWith(t, map[string][]byte{
		"out/tx-1.json":       sample(t, "sample_transcript.json"),
		"out/tx-1_stats.json": statsJSON(t, map[string]float64{MetricTTSTTFA: 900}),
		"out/tx-1_qa.json":    sample(t, "sample_qa.json"),
	})
	a.History = func(_ context.Context, id string) ([]PassSummary, error) {
		if id != "01SCN" {
			t.Errorf("history asked for %q", id)
		}
		return priors(0.0, 0.0, 0.0), nil
	}
	scenario := common.VoiceScenario{
		ID: "01SCN", Turns: scriptMatchingSample(),
		AgentAssertions: []common.VoiceAgentAssertion{asserts(KindWER, "overall", 0.05), asserts(KindTiming, MetricTTSTTFA, 700), asserts(KindTrend, "", 0)},
	}
	got, err := a.Assert(context.Background(), run, scenario)
	if err != nil {
		t.Fatal(err)
	}
	if got.Passed || got.WER != 0 || len(got.Results) != 3 {
		t.Fatalf("assertions = %+v", got)
	}
	wantStatus := []common.TestStatus{common.TestStatusPass, common.TestStatusFail, common.TestStatusPass}
	for i, w := range wantStatus {
		if got.Results[i].Status != w {
			t.Errorf("result %d (%s) = %s, want %s", i, got.Results[i].Name, got.Results[i].Status, w)
		}
	}
	full, err := a.Run(context.Background(), run, scenario)
	if err != nil || full.Classification != common.ClassProduct {
		t.Errorf("Run = %+v, %v", full.Classification, err)
	}
}

func TestAssert_AC5_asserterMissingObjectIsEnvironmentNotAnError(t *testing.T) {
	a, run := asserterWith(t, nil)
	scenario := common.VoiceScenario{ID: "01SCN", Turns: scriptMatchingSample(), AgentAssertions: []common.VoiceAgentAssertion{asserts(KindWER, "", 0)}}
	full, err := a.Run(context.Background(), run, scenario)
	if err != nil {
		t.Fatal(err)
	}
	if full.Classification != common.ClassEnvironment || full.Passed {
		t.Errorf("classification %q passed %v", full.Classification, full.Passed)
	}
	got, err := a.Assert(context.Background(), run, scenario)
	if err != nil || got.Passed || got.Results[0].Status != common.TestStatusError {
		t.Errorf("Assert = %+v, %v", got, err)
	}
}

func TestAssert_AC5_asserterErrors(t *testing.T) {
	a, run := asserterWith(t, nil)
	if _, err := a.Assert(context.Background(), common.TwowayRunResult{}, common.VoiceScenario{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no transaction id: err = %v, want ErrInvalid", err)
	}
	store := fakes.NewObjectStore()
	store.FailWith("Get", errors.New("bucket down"))
	a.Store = store
	if _, err := a.Assert(context.Background(), run, common.VoiceScenario{}); err == nil || !strings.Contains(err.Error(), "bucket down") {
		t.Errorf("a store failure other than not-found is returned: %v", err)
	}
	a.Store = nil
	a.History = func(context.Context, string) ([]PassSummary, error) { return nil, errors.New("history down") }
	if _, err := a.Assert(context.Background(), run, common.VoiceScenario{ID: "x"}); err == nil || !strings.Contains(err.Error(), "history down") {
		t.Errorf("a history failure is returned: %v", err)
	}
}

func TestAssert_AC5_asserterPassesTheVoiceAsserterConformanceSuite(t *testing.T) {
	portstest.VoiceAsserterSuite(t, func() ports.VoiceAsserter {
		a, _ := asserterWith(t, nil)
		return a
	})
}
