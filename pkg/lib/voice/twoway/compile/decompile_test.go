package compile_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
)

func TestDecompile_AC5_roundTripsEveryExampleTemplate(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(packRoot, "e2e-spec", "examples", "templates", "*.json"))
	if err != nil || len(files) < 8 {
		t.Fatalf("found %d example templates (err %v), want the 8 of the pack", len(files), err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			original, err := compile.ParseTemplate(raw)
			if err != nil {
				t.Fatal(err)
			}

			scenario, wav := compile.Decompile(original)
			again, report := compile.Compile(scenario, wav, compile.DefaultRegistry())

			if !report.OK() {
				t.Fatalf("lint errors after the round trip: %v", report.Errors)
			}
			if len(report.Unexpressible) != 0 {
				t.Fatalf("unexpressible after the round trip: %+v", report.Unexpressible)
			}
			if !sameTests(original.Tests, again.Tests) {
				t.Errorf("tests differ\n got: %+v\nwant: %+v", again.Tests, original.Tests)
			}
			if again.Name != original.Name || again.Description != original.Description ||
				again.AudioFilename != original.AudioFilename || again.AudioLength != original.AudioLength || again.AudioPackets != original.AudioPackets {
				t.Errorf("header differs: %+v vs %+v", again, original)
			}
			if lint := compile.Lint(original, compile.DefaultRegistry()); !lint.OK() {
				t.Errorf("the original template does not lint clean: %v", lint.Errors)
			}
		})
	}
}

func TestDecompile_keepsTheACMapAndParticipants(t *testing.T) {
	golden := readFile(t, packRoot, "examples", "twoway", "translation-refund-es-en.compiled.json")
	tpl, err := compile.ParseTemplate(golden)
	if err != nil {
		t.Fatal(err)
	}
	scenario, wav := compile.Decompile(tpl)

	if !scenario.NoBaseline || scenario.ID != "translation-refund-es-en" || scenario.TicketKey != "HOS-42" {
		t.Errorf("scenario header = %+v", scenario)
	}
	if want := []string{"AC-1", "AC-2", "AC-4"}; !slices.Equal(scenario.ACIDs, want) {
		t.Errorf("acIds = %v, want %v", scenario.ACIDs, want)
	}
	if scenario.Languages == nil || scenario.Languages.Caller != "es-MX" || scenario.Languages.Agent != "en-US" {
		t.Errorf("languages = %+v", scenario.Languages)
	}
	if wav.Filename != "translation-refund-es-en.wav" || wav.LengthSec != 38 || wav.Packets != 1900 {
		t.Errorf("wav = %+v", wav)
	}
	again, report := compile.Compile(scenario, wav, compile.DefaultRegistry(), compile.WithRun("01J8ZQ7Y9K2M3N4P5Q6R7S8T9V", mustTime(t, tpl.Forge.GeneratedAt)))
	if !report.OK() || !reflect.DeepEqual(again, tpl) {
		t.Errorf("round trip of the golden template differs (errors %v)\n got: %+v\nwant: %+v", report.Errors, again, tpl)
	}
}

func sameTests(a, b []compile.Test) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[compile.Test]int, len(a))
	for _, tc := range a {
		set[tc]++
	}
	for _, tc := range b {
		set[tc]--
	}
	for _, n := range set {
		if n != 0 {
			return false
		}
	}
	return true
}
