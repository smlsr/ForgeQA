package compile_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
)

// The spec pack is read-only reference data; the examples under it are the
// golden files and the templates to import.
const packRoot = "../../../../../FORGEQA"

func readFile(t *testing.T, parts ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func loadScenario(t *testing.T) compile.Scenario {
	t.Helper()
	var s compile.Scenario
	if err := json.Unmarshal(readFile(t, "testdata", "translation-refund-es-en.scenario.json"), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// mixerMeta builds a 38 s stereo recording with the mixer fake and returns the
// metadata of what it built.
func mixerMeta(t *testing.T, filename string, seconds int) common.WavMeta {
	t.Helper()
	const rate = 8000
	scenario := common.VoiceScenario{ID: "mix", Turns: []common.VoiceTurn{{Party: "caller", Lang: "es-MX", Text: "hola"}}}
	clip := common.AudioClip{Format: "wav-pcm16", SampleRate: rate, Channels: 1, Data: make([]byte, rate*2*seconds)}
	built, err := fakes.NewMixer().Build(context.Background(), scenario, []common.AudioClip{clip})
	if err != nil {
		t.Fatal(err)
	}
	return compile.MetaFromClip(filename, built)
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCompile_AC1_translationRefundMatchesGolden(t *testing.T) {
	scenario := loadScenario(t)
	wav := mixerMeta(t, "translation-refund-es-en.wav", 38)
	at := time.Date(2026, 9, 17, 15, 0, 0, 0, time.UTC)

	tpl, report := compile.Compile(scenario, wav, compile.DefaultRegistry(), compile.WithRun("01ARZ3NDEKTSV4RRFFQ69G5FAV", at))

	if !report.OK() {
		t.Fatalf("lint errors: %v", report.Errors)
	}
	if len(report.Unexpressible) != 0 {
		t.Fatalf("unexpressible: %+v", report.Unexpressible)
	}
	if wav.LengthSec != 38 || wav.Packets != 1900 {
		t.Fatalf("mixer meta = %+v, want 38 s and 1900 packets", wav)
	}
	if tpl.AudioLength != float64(wav.LengthSec) || tpl.AudioPackets != wav.Packets || tpl.AudioFilename != wav.Filename {
		t.Errorf("audio fields = %v %d %q, want the mixer's %+v", tpl.AudioLength, tpl.AudioPackets, tpl.AudioFilename, wav)
	}
	seen := map[string]bool{}
	for _, tc := range tpl.Tests {
		if seen[tc.Name] {
			t.Errorf("duplicate test name %q", tc.Name)
		}
		seen[tc.Name] = true
		if tc.ValueType == "" {
			t.Errorf("test %q has no valueType", tc.Name)
		}
	}

	var golden map[string]any
	if err := json.Unmarshal(readFile(t, packRoot, "examples", "twoway", "translation-refund-es-en.compiled.json"), &golden); err != nil {
		t.Fatal(err)
	}
	got := asMap(t, tpl)
	for _, m := range []map[string]any{golden, got} {
		delete(m["forge"].(map[string]any), "runId")
	}
	if !reflect.DeepEqual(got, golden) {
		gotJSON, _ := json.MarshalIndent(got, "", " ")
		wantJSON, _ := json.MarshalIndent(golden, "", " ")
		t.Fatalf("template differs from the golden file\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

func TestCompile_AC1_baselineRTPNeverExceedsThePacketCount(t *testing.T) {
	short := common.WavMeta{Filename: "short.wav", LengthSec: 5, Packets: 250}
	tpl, _ := compile.Compile(compile.Scenario{Name: "short"}, short, compile.DefaultRegistry())
	for _, tc := range tpl.Tests {
		if tc.Name == "RTP_RXCheck" && tc.Expected != "250" {
			t.Errorf("RTP_RXCheck expected = %q, want 250", tc.Expected)
		}
	}
	if len(tpl.Tests) != 5 {
		t.Errorf("tests = %d, want the five baseline tests", len(tpl.Tests))
	}
}

func TestCompile_AC1_noBaselineAndNoStatsRowLeaveOnlyExpectations(t *testing.T) {
	s := compile.Scenario{Name: "x", NoBaseline: true, Expectations: []compile.Expectation{
		{Source: "QA", Location: "intent_secondary", Operation: "=", Expected: "N/A"},
	}}
	tpl, _ := compile.Compile(s, common.WavMeta{}, compile.DefaultRegistry())
	if len(tpl.Tests) != 1 || tpl.Tests[0].ValueType != "string" {
		t.Fatalf("tests = %+v", tpl.Tests)
	}
	s.NoBaseline = false
	onlyTranscript := compile.DefaultRegistry()[:1]
	tpl, _ = compile.Compile(compile.Scenario{Name: "x"}, common.WavMeta{}, onlyTranscript)
	if len(tpl.Tests) != 0 {
		t.Fatalf("a registry without STATS must not get baseline tests, got %+v", tpl.Tests)
	}
}

func TestCompile_derivedNamesAreUnique(t *testing.T) {
	exp := compile.Expectation{Source: "TRANSCRIPT", Location: "elements[].text", Operation: "ContainsI", Expected: "a", ACIDs: []string{"AC-1"}}
	s := compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{exp, exp, exp}}
	tpl, report := compile.Compile(s, common.WavMeta{}, compile.DefaultRegistry())
	var names []string
	for _, tc := range tpl.Tests {
		names = append(names, tc.Name)
	}
	if want := []string{"AC1_transcript_text", "AC1_transcript_text_2", "AC1_transcript_text_3"}; !slices.Equal(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if report.Has(compile.CodeDuplicateTestName) {
		t.Errorf("derived names collided: %v", report.Errors)
	}
}

func TestCompile_anExpectationWithoutOperationIsLeftOutWithAnError(t *testing.T) {
	s := compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{{Source: "STATS", Location: "legs"}}}
	tpl, report := compile.Compile(s, common.WavMeta{}, compile.DefaultRegistry())
	if len(tpl.Tests) != 0 || !report.Has(compile.CodeOperationRequired) {
		t.Errorf("tests = %+v, report = %+v", tpl.Tests, report)
	}
}

func TestCompile_operationsAreWrittenInDSLCase(t *testing.T) {
	s := compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{
		{Location: "elements[].text", Operation: "containsi", Expected: "hello"},
	}}
	tpl, report := compile.Compile(s, common.WavMeta{}, compile.DefaultRegistry())
	if !report.OK() || tpl.Tests[0].Operation != "ContainsI" || tpl.Tests[0].Source != "TRANSCRIPT" {
		t.Errorf("test = %+v, errors = %v", tpl.Tests, report.Errors)
	}
}

func TestCompile_valueTypeComesFromTheFieldMapThenTheOperation(t *testing.T) {
	reg := compile.Registry{{Source: "EXTRA", ObjectSuffix: "_extra.json", FieldMap: map[string]string{"flag": "bool"}, WellKnownPaths: []string{"count", "label", "n"}}}
	s := compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{
		{Location: "flag", Operation: "=", Expected: "true"},
		{Location: "count", Operation: ">", Expected: "3"},
		{Location: "label", Operation: "=", Expected: "x"},
		{Location: "n", Operation: "=", Expected: "7"},
		{Source: "EXTRA", Location: "n", Operation: "NOTNULL"},
	}}
	tpl, report := compile.Compile(s, common.WavMeta{}, reg)
	var got []string
	for _, tc := range tpl.Tests {
		got = append(got, tc.ValueType)
	}
	if want := []string{"bool", "int", "string", "int", ""}; !slices.Equal(got, want) {
		t.Errorf("valueTypes = %v, want %v (errors %v)", got, want, report.Errors)
	}
	if !report.OK() {
		t.Errorf("errors: %v", report.Errors)
	}
}

func TestCompile_anAmbiguousLocationUsesTheFirstSourceAndWarns(t *testing.T) {
	reg := compile.DefaultRegistry().With(compile.Artifact{Source: "SECOND", ObjectSuffix: "_second.json", WellKnownPaths: []string{"legs"}})
	s := compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{{Location: "legs", Operation: "=", Expected: "2"}}}
	tpl, report := compile.Compile(s, common.WavMeta{}, reg)
	if tpl.Tests[0].Source != "STATS" || !report.Has(compile.CodeSourceAmbiguous) {
		t.Errorf("test = %+v, report = %+v", tpl.Tests[0], report)
	}
}

func TestCompile_AC3_newRegistryRowCompilesWithoutCodeChange(t *testing.T) {
	row := compile.Artifact{Source: "EMPATHY", ObjectSuffix: "_empathy.json", WellKnownPaths: []string{"analysis.empathy.score"}}
	cases := []struct {
		name string
		exp  compile.Expectation
	}{
		{"source inferred from the registry", compile.Expectation{Location: "analysis.empathy.score", Operation: ">=", Expected: "4", ACIDs: []string{"AC-3"}}},
		{"source named by the scenario", compile.Expectation{Source: "EMPATHY", Location: "analysis.empathy.score", Operation: ">=", Expected: "4", ACIDs: []string{"AC-3"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := compile.Scenario{Name: "empathy", NoBaseline: true, Expectations: []compile.Expectation{tc.exp}}

			_, before := compile.Compile(s, common.WavMeta{}, compile.DefaultRegistry())
			if len(before.Unexpressible) != 1 {
				t.Fatalf("without the row the expectation must be unexpressible, got %+v", before)
			}

			tpl, report := compile.Compile(s, common.WavMeta{}, compile.DefaultRegistry().With(row))
			if len(tpl.Tests) != 1 {
				t.Fatalf("tests = %+v, report = %+v", tpl.Tests, report)
			}
			got := tpl.Tests[0]
			if got.Source != "EMPATHY" || got.Location != "analysis.empathy.score" || got.Operation != ">=" || got.Expected != "4" || got.ValueType != "int" {
				t.Errorf("test = %+v", got)
			}
			if len(report.Unexpressible) != 0 || !report.OK() || report.Has(compile.CodeLocationUnknown) {
				t.Errorf("report = %+v", report)
			}
		})
	}
}

func TestCompile_AC3_aRegistryLoadedFromYAMLMakesTheSourceCompilable(t *testing.T) {
	reg, err := compile.LoadRegistry(strings.NewReader(`
artifacts:
  - source: EMPATHY
    objectSuffix: _empathy.json
    wellKnownPaths: [analysis.empathy.score]
    fieldMap: {analysis.empathy.score: int}
`))
	if err != nil {
		t.Fatal(err)
	}
	s := compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{{Location: "analysis.empathy.score", Operation: ">=", Expected: "4"}}}
	tpl, report := compile.Compile(s, common.WavMeta{}, reg)
	if len(tpl.Tests) != 1 || tpl.Tests[0].Source != "EMPATHY" || !report.OK() {
		t.Errorf("tests = %+v, report = %+v", tpl.Tests, report)
	}
	if _, err := compile.LoadRegistry(strings.NewReader("artifacts: [")); err == nil {
		t.Error("broken YAML must be an error")
	}
}

func TestCompile_AC4_unexpressibleExpectationIsReported(t *testing.T) {
	s := compile.Scenario{Name: "whisper", Expectations: []compile.Expectation{
		{Text: "agent whispers", ACIDs: []string{"AC-4"}},
		{Text: "caller sentiment", Source: "STATS", Location: "legs", Operation: "=", Expected: "2"},
	}}

	tpl, report := compile.Compile(s, common.WavMeta{}, compile.DefaultRegistry())

	if len(report.Unexpressible) != 1 {
		t.Fatalf("unexpressible = %+v, want one entry", report.Unexpressible)
	}
	u := report.Unexpressible[0]
	if u.Expectation != "agent whispers" || !slices.Equal(u.ACIDs, []string{"AC-4"}) {
		t.Errorf("entry = %+v", u)
	}
	for _, want := range []string{"Add output to E2E", `"agent whispers"`, "AC-4", "_agent_whispers.json", "AGENT_WHISPERS"} {
		if !strings.Contains(u.Request, want) {
			t.Errorf("request %q lacks %q", u.Request, want)
		}
	}
	if len(tpl.Tests) != 6 {
		t.Fatalf("tests = %d, want the five baseline tests and the one expressible expectation", len(tpl.Tests))
	}
	for _, tc := range tpl.Tests {
		if strings.Contains(strings.ToLower(tc.Name+tc.Expected+tc.Location), "whisper") {
			t.Errorf("the unexpressible expectation leaked into the template: %+v", tc)
		}
	}
}

func TestCompile_AC4_aNamedSourceMissingFromTheRegistryIsUnexpressible(t *testing.T) {
	s := compile.Scenario{Name: "n", NoBaseline: true, Expectations: []compile.Expectation{
		{Source: "SENTIMENT", Location: "turns[].score", Operation: ">=", Expected: "3", ACIDs: []string{"AC-9"}},
	}}
	_, report := compile.Compile(s, common.WavMeta{}, compile.DefaultRegistry())
	if len(report.Unexpressible) != 1 || !strings.Contains(report.Unexpressible[0].Reason, "SENTIMENT") ||
		!strings.Contains(report.Unexpressible[0].Request, "turns[].score") {
		t.Errorf("report = %+v", report)
	}
}

func TestCompile_marshalWritesTheTemplateTwowayReads(t *testing.T) {
	tpl, _ := compile.Compile(loadScenario(t), common.WavMeta{Filename: "a.wav", LengthSec: 38, Packets: 1900}, compile.DefaultRegistry())
	raw, err := compile.Marshal(tpl)
	if err != nil {
		t.Fatal(err)
	}
	var onTheWire struct {
		AudioLength int `json:"audioLength"`
		Tests       []struct {
			Expected string `json:"expected"`
		} `json:"tests"`
	}
	if err := json.Unmarshal(raw, &onTheWire); err != nil || onTheWire.AudioLength != 38 || len(onTheWire.Tests) != len(tpl.Tests) {
		t.Errorf("twoway's decoding of the file: %+v, err %v", onTheWire, err)
	}
	back, err := compile.ParseTemplate(raw)
	if err != nil || !reflect.DeepEqual(back, tpl) {
		t.Errorf("parse(marshal(t)) differs: %v", err)
	}
	if _, err := compile.ParseTemplate([]byte("{")); err == nil {
		t.Error("broken JSON must be an error")
	}
}
