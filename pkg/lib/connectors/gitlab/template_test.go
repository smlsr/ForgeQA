package gitlab_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const templatePath = "../../../../deploy/ci/gitlab/gitlab-ci-template.yml"

// jobKeywords are the GitLab CI job keywords the template may use. A typo in a
// keyword is silently ignored by some tools and rejected by GitLab, so the lint
// refuses anything outside this list.
var jobKeywords = map[string]bool{
	"stage": true, "image": true, "timeout": true, "variables": true, "rules": true, "script": true,
	"artifacts": true, "before_script": true, "after_script": true, "tags": true, "allow_failure": true,
	"needs": true, "interruptible": true, "retry": true, "cache": true, "services": true, "coverage": true,
	"environment": true, "resource_group": true, "dependencies": true, "extends": true, "when": true,
}

// pipelineKeywords change a whole pipeline; an include-able template must leave
// them to the project.
var pipelineKeywords = []string{"stages", "workflow", "default", "include", "variables"}

func loadTemplate(t *testing.T) (map[string]any, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(templatePath))
	mustNil(t, err, "read template")
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("template is not valid YAML (duplicate keys count): %v", err)
	}
	return doc, string(raw)
}

func asMap(t *testing.T, v any, what string) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s is %T, want a mapping", what, v)
	}
	return m
}

func TestGitlab_AC5_CITemplateDefinesAnIncludableForgeQAJob(t *testing.T) {
	doc, _ := loadTemplate(t)
	for _, k := range pipelineKeywords {
		if _, found := doc[k]; found {
			t.Errorf("top-level %q would override the including pipeline", k)
		}
	}
	job := asMap(t, doc["forge-qa"], "job forge-qa")
	if len(doc) != 1 {
		t.Errorf("template defines %d top-level keys, want only the forge-qa job", len(doc))
	}
	for k := range job {
		if !jobKeywords[k] {
			t.Errorf("job keyword %q is not a known GitLab job keyword", k)
		}
	}
	if job["stage"] != "test" || job["image"] == nil || job["timeout"] == nil {
		t.Errorf("job needs stage test, an image and a timeout: %+v", job)
	}

	rules, ok := job["rules"].([]any)
	if !ok || len(rules) == 0 {
		t.Fatalf("rules = %v, want at least one", job["rules"])
	}
	for i, r := range rules {
		rm := asMap(t, r, "rule")
		if _, hasIf := rm["if"]; !hasIf {
			if _, hasWhen := rm["when"]; !hasWhen {
				t.Errorf("rule %d has neither if nor when", i)
			}
		}
	}

	art := asMap(t, job["artifacts"], "artifacts")
	paths, _ := art["paths"].([]any)
	if art["when"] != "always" || len(paths) != 1 || paths[0] != "forge-qa-verdict.json" || art["expire_in"] == nil {
		t.Errorf("artifacts = %+v, want forge-qa-verdict.json kept always and expiring", art)
	}
}

func TestGitlab_AC5_CITemplateScriptUsesTheThreeVariablesAndKeepsTheKeyOutOfSight(t *testing.T) {
	doc, raw := loadTemplate(t)
	job := asMap(t, doc["forge-qa"], "job")
	lines, ok := job["script"].([]any)
	if !ok || len(lines) == 0 {
		t.Fatalf("script = %v, want a list", job["script"])
	}
	var script []string
	for _, l := range lines {
		s, isStr := l.(string)
		if !isStr {
			t.Fatalf("script line %v is %T, want a string", l, l)
		}
		script = append(script, s)
	}
	body := strings.Join(script, "\n")

	for _, v := range []string{"FORGE_QA_URL", "FORGE_QA_PROJECT", "FORGE_QA_API_KEY"} {
		if !strings.Contains(body, "${"+v+":?") {
			t.Errorf("script does not fail fast when %s is unset", v)
		}
		if !strings.Contains(raw, "#   "+v) {
			t.Errorf("the header does not document %s", v)
		}
	}
	if !regexp.MustCompile(`(?m)^forge-qa ci\b`).MatchString(body) {
		t.Errorf("script does not run forge-qa ci:\n%s", body)
	}
	if strings.Contains(body, "--api-key") || regexp.MustCompile(`(?i)echo.*API_KEY`).MatchString(body) {
		t.Errorf("the API key must reach the CLI by environment only, never as an argument or echo:\n%s", body)
	}

	vars := asMap(t, job["variables"], "variables")
	for _, secret := range []string{"FORGE_QA_API_KEY", "FORGE_QA_URL", "FORGE_QA_PROJECT"} {
		if _, found := vars[secret]; found {
			t.Errorf("template sets %s; it belongs to the project's CI/CD variables", secret)
		}
	}
	if vars["GIT_STRATEGY"] != "none" {
		t.Errorf("GIT_STRATEGY = %v, want none: the job needs no checkout", vars["GIT_STRATEGY"])
	}
	if img, _ := job["image"].(string); img != "$FORGE_QA_IMAGE" || vars["FORGE_QA_IMAGE"] == nil {
		t.Errorf("image = %v with FORGE_QA_IMAGE = %v, want an overridable image variable", job["image"], vars["FORGE_QA_IMAGE"])
	}
	if strings.Contains(raw, "${FORGE_QA_IMAGE:-") {
		t.Errorf("GitLab does not expand ${VAR:-default} in image")
	}
}
