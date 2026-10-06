package models_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/datatypes"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

func fixture(t *testing.T, kind, name string) datatypes.JSON {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, "fixtures/data/schemas", kind, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestModels_AC4_InvalidStageOutputIsRejectedWithItsPointer(t *testing.T) {
	row := &models.StageResult{ID: "sr-1", RunID: "r-1", Stage: "S01", Status: "ok",
		Output: datatypes.JSON(`{"passed":"yes","score":"high"}`)}
	err := row.BeforeSave(nil)
	if err == nil {
		t.Fatal("a stage-S01 output with the wrong types was accepted")
	}
	var verr *jsonschema.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("error %T does not wrap *jsonschema.ValidationError: %v", err, err)
	}
	for _, ptr := range []string{"/passed", "/score"} {
		if !verr.Has(ptr) {
			t.Errorf("violations %v do not name %s", verr.Violations, ptr)
		}
		if !strings.Contains(err.Error(), ptr) {
			t.Errorf("error text %q does not name %s", err, ptr)
		}
	}
	if !strings.Contains(err.Error(), "qa_stage_results.output") || !strings.Contains(err.Error(), "stage-S01.json") {
		t.Errorf("error text %q does not name the column and the schema", err)
	}
}

func TestModels_AC4_ValidDocumentsPass(t *testing.T) {
	row := &models.StageResult{ID: "sr-1", RunID: "r-1", Stage: "S01", Status: "ok", Output: fixture(t, "valid", "stage-S01")}
	if err := row.BeforeSave(nil); err != nil {
		t.Errorf("valid stage-S01 output rejected: %v", err)
	}
	skill := &models.Skill{ID: "s-1", Manifest: fixture(t, "valid", "skill")}
	if err := skill.BeforeSave(nil); err != nil {
		t.Errorf("valid skill manifest rejected: %v", err)
	}
}

func TestModels_AC4_StageSelectsTheSchema(t *testing.T) {
	doc := fixture(t, "valid", "stage-S01")
	if err := (&models.StageResult{Stage: "S10", Output: doc}).BeforeSave(nil); err == nil {
		t.Error("a stage-S01 document was accepted as stage-S10 output")
	}
	err := (&models.StageResult{Stage: "S99", Output: doc}).BeforeSave(nil)
	if !errors.Is(err, jsonschema.ErrUnknownSchema) {
		t.Errorf("unknown stage: err = %v, want ErrUnknownSchema", err)
	}
}

func TestModels_AC4_RequiredColumnsRejectEmptyDocuments(t *testing.T) {
	for name, hook := range map[string]func() error{
		"qa_stage_results.output": func() error { return (&models.StageResult{Stage: "S01"}).BeforeSave(nil) },
		"qa_verdicts.payload":     func() error { return (&models.Verdict{}).BeforeSave(nil) },
		"qa_skills.manifest":      func() error { return (&models.Skill{}).BeforeSave(nil) },
	} {
		if err := hook(); !errors.Is(err, models.ErrJSONRequired) || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v, want ErrJSONRequired naming the column", name, err)
		}
	}
}

func TestModels_AC4_OptionalColumnsAcceptEmptyDocuments(t *testing.T) {
	if err := (&models.Project{}).BeforeSave(nil); err != nil {
		t.Errorf("a project without settings was rejected: %v", err)
	}
	if err := (&models.ScoutRun{Report: datatypes.JSON(`{"scm":"github"}`)}).BeforeSave(nil); err != nil {
		t.Errorf("valid scout report rejected: %v", err)
	}
}

func TestModels_ErrorsNeverEchoValues(t *testing.T) {
	secret := "tok-super-secret-value"
	row := &models.StageResult{Stage: "S01", Output: datatypes.JSON(`{"passed":"` + secret + `","score":1}`)}
	err := row.BeforeSave(nil)
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Errorf("validation error missing or echoes the document value: %v", err)
	}
}

func TestModels_APIKeyDefaultsItsRoles(t *testing.T) {
	k := &models.APIKey{}
	if err := k.BeforeCreate(nil); err != nil || string(k.Roles) != `["qa"]` {
		t.Errorf("roles = %s, err = %v, want [\"qa\"]", k.Roles, err)
	}
	k = &models.APIKey{Roles: datatypes.JSON(`["viewer"]`)}
	_ = k.BeforeCreate(nil)
	if string(k.Roles) != `["viewer"]` {
		t.Errorf("explicit roles overwritten: %s", k.Roles)
	}
}
