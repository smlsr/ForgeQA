package portstest

import (
	"encoding/json"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TwowayCompilerSuite runs the TwowayCompiler conformance cases.
func TwowayCompilerSuite(t T, newCompiler func() ports.TwowayCompiler) {
	t.Helper()
	meta := common.WavMeta{Filename: "greeting.wav", LengthSec: 12.5, Packets: 625}
	registry := []common.ArtifactSource{{Name: "TRANSCRIPT", WellKnownPaths: []string{"transcript"}}}
	scenario := func(exps ...common.VoiceExpectation) common.VoiceScenario {
		return common.VoiceScenario{ID: "01SCN", Name: "greeting", Expectations: exps}
	}
	exp := func(src string) common.VoiceExpectation {
		return common.VoiceExpectation{Source: src, Location: "transcript", Op: "ContainsI", Expected: json.RawMessage(`"hello"`), ACID: "AC-1"}
	}
	run(t, "the_template_carries_the_wav_metadata_and_the_scenario_id", func(t T) {
		tpl, _, err := newCompiler().Compile(ctx(), scenario(exp("TRANSCRIPT")), meta, registry)
		fatalIf(t, err, "Compile")
		if tpl.AudioFilename != "greeting.wav" || tpl.AudioLength != 12.5 || tpl.AudioPackets != 625 || tpl.Forge == nil || tpl.Forge.ScenarioID != "01SCN" {
			t.Errorf("template = %+v", tpl)
		}
		if len(tpl.Tests) != 1 || tpl.Tests[0].Source != "TRANSCRIPT" {
			t.Errorf("tests = %+v", tpl.Tests)
		}
	})
	run(t, "an_expectation_no_source_can_carry_is_reported_as_unexpressible", func(t T) {
		_, lint, err := newCompiler().Compile(ctx(), scenario(exp("EMPATHY")), meta, registry)
		fatalIf(t, err, "Compile")
		if len(lint.Unexpressible) == 0 {
			t.Errorf("lint = %+v, want the EMPATHY expectation reported unexpressible", lint)
		}
	})
	run(t, "a_clean_scenario_has_no_lint_errors", func(t T) {
		_, lint, err := newCompiler().Compile(ctx(), scenario(exp("TRANSCRIPT")), meta, registry)
		fatalIf(t, err, "Compile")
		if len(lint.Errors) != 0 {
			t.Errorf("lint errors = %v", lint.Errors)
		}
	})
}
