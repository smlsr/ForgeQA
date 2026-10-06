package common

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestSchemas_registryIsConsistent(t *testing.T) {
	specs := Schemas()
	files := make([]string, len(specs))
	seen := map[string]bool{}
	for i, s := range specs {
		files[i] = s.File
		if seen[s.File] {
			t.Errorf("duplicate schema file %s", s.File)
		}
		seen[s.File] = true
		if !strings.HasSuffix(s.File, ".json") || s.Title == "" || s.Description == "" {
			t.Errorf("incomplete spec %+v", s)
		}
		if s.Type.Kind() != reflect.Struct {
			t.Errorf("%s: schema type %s is not a struct", s.File, s.Type)
		}
	}
	if !sort.StringsAreSorted(files) {
		t.Errorf("Schemas() must be in file-name order: %v", files)
	}
}

// SCHEMA-ADDENDUM-2 names these files; the registry must not lose one.
func TestSchemas_addendum2FilesPresent(t *testing.T) {
	want := []string{
		"ticket", "project-config", "skill", "strategy", "test-step-set", "code-brief", "scout-report",
		"voice-scenario", "twoway-template", "verifier-manifest", "verdict", "bundle", "ledger",
		"applicability", "strategy-selection", "clarification", "dataset", "run-request",
		"stage-S00", "stage-S01", "stage-S02", "stage-S03", "stage-S04", "stage-S05", "stage-S06",
		"stage-S07", "stage-S08", "stage-S09", "stage-S10", "stage-S11",
	}
	have := map[string]bool{}
	for _, s := range Schemas() {
		have[strings.TrimSuffix(s.File, ".json")] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("schemas/%s.json is not registered", w)
		}
	}
	if !have["stage-S03b"] {
		t.Error("stage-S03b.json is not registered: every stage output has a schema")
	}
	for _, id := range StageID("").Values() {
		if !have["stage-"+string(id)] {
			t.Errorf("no schema for stage %s", id)
		}
	}
}
