package verifiers

import (
	"encoding/json"
	"os"
	"testing"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const skillDir = "../../../skills/custom-verifier"

func TestVerifiers_AC5_skillManifestIsValid(t *testing.T) {
	raw, err := os.ReadFile(skillDir + "/skill.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := jsonschema.Validate("skill", body); err != nil {
		t.Fatalf("skills/custom-verifier/skill.yaml fails schemas/skill.json: %v", err)
	}
	if doc["key"] != "custom-verifier" {
		t.Errorf("key = %v, want the folder name", doc["key"])
	}
	for _, f := range []string{"SKILL.md", "CHANGELOG.md", "templates/verifier.json.tmpl", "templates/check.py.tmpl"} {
		if _, err := os.Stat(skillDir + "/" + f); err != nil {
			t.Errorf("skill folder is missing %s", f)
		}
	}
}

func TestVerifiers_AC5_exampleManifestLoads(t *testing.T) {
	m, err := Load(skillDir + "/examples/sip-header-diff")
	if err != nil {
		t.Fatalf("Load(example) = %v", err)
	}
	if m.Name != "sip-header-diff" || m.Language != LangPython || len(m.Outputs) != 2 {
		t.Errorf("manifest = %+v", m)
	}
}
