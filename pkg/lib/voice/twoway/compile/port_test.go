package compile_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestCompiler_passesThePortConformanceSuite(t *testing.T) {
	portstest.TwowayCompilerSuite(t, func() ports.TwowayCompiler { return compile.NewCompiler() })
}

func TestCompiler_mapsAVoiceScenarioToThePortTypes(t *testing.T) {
	scenario := common.VoiceScenario{
		ID: "01SCN", Name: "greeting", Route: "12345",
		Languages: &common.VoiceLanguages{Caller: "en-US", Agent: "es-ES"},
		Expectations: []common.VoiceExpectation{
			{Source: "STATS", Location: "legs", Op: "=", Expected: json.RawMessage(`2`), ACID: "AC-1"},
			{Source: "TRANSCRIPT", Location: "elements[].text", Op: "ContainsI", Expected: json.RawMessage(`"hello"`), ACID: "AC-2"},
			{Source: "STATS", Location: "legs", Op: "!=", Expected: json.RawMessage(`3`), ACID: "AC-3", Tolerance: 1},
			{Source: "EMPATHY", Location: "analysis.empathy.score", Op: ">=", Expected: json.RawMessage(`4`), ACID: "AC-4"},
		},
	}
	meta := common.WavMeta{Filename: "greeting.wav", LengthSec: 12.5, Packets: 625}

	tpl, lint, err := compile.NewCompiler(compile.WithRoute("qa_scoring", "translation_scoring")).
		Compile(context.Background(), scenario, meta, compile.DefaultRegistry().Sources())
	if err != nil {
		t.Fatal(err)
	}

	if tpl.AudioLength != 12.5 || tpl.AudioPackets != 625 || tpl.AudioFilename != "greeting.wav" || tpl.Forge.ScenarioID != "01SCN" {
		t.Errorf("template = %+v", tpl)
	}
	if got := tpl.Forge.ACMap["AC1_stats_legs"]; got != "AC-1" {
		t.Errorf("acMap = %v", tpl.Forge.ACMap)
	}
	var found bool
	for _, tc := range tpl.Tests {
		if tc.Name == "AC2_transcript_text" {
			found = true
			if string(tc.Expected) != `"hello"` || tc.Operation != "ContainsI" {
				t.Errorf("test = %+v", tc)
			}
		}
	}
	if !found {
		t.Errorf("tests = %+v", tpl.Tests)
	}
	if len(lint.Errors) != 1 || !strings.HasPrefix(lint.Errors[0], "no_numeric_not_equal: ") {
		t.Errorf("errors = %v, want the numeric != error", lint.Errors)
	}
	if len(lint.Unexpressible) != 1 || !strings.Contains(lint.Unexpressible[0], "Add output to E2E") {
		t.Errorf("unexpressible = %v", lint.Unexpressible)
	}
	var codes []string
	for _, w := range lint.Warnings {
		codes = append(codes, strings.SplitN(w, ":", 2)[0])
	}
	if want := []string{"audio_length_fractional", "tolerance_ignored"}; !slices.Equal(codes, want) {
		t.Errorf("warning codes = %v, want %v", codes, want)
	}
}

func TestCompiler_aCancelledContextIsAnError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := compile.NewCompiler().Compile(ctx, common.VoiceScenario{ID: "x"}, common.WavMeta{}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
