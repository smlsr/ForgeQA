package gitlab_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const templatePath = "../../../../deploy/ci/gitlab/gitlab-ci-template.yml"

var jobKeywords = map[string]bool{
	"after_script": true, "allow_failure": true, "artifacts": true, "before_script": true, "cache": true,
	"coverage": true, "dependencies": true, "environment": true, "extends": true, "id_tokens": true,
	"image": true, "inherit": true, "interruptible": true, "needs": true, "parallel": true, "retry": true,
	"resource_group": true, "rules": true, "script": true, "secrets": true, "services": true, "stage": true,
	"tags": true, "timeout": true, "variables": true, "when": true,
}

func loadTemplate(t *testing.T) (map[string]any, string) {
	t.Helper()
	raw, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("the template is not valid YAML: %v", err)
	}
	return doc, string(raw)
}

func stringList(t *testing.T, v any) []string {
	t.Helper()
	items, ok := v.([]any)
	if !ok {
		t.Fatalf("%v is not a list", v)
	}
	out := make([]string, len(items))
	for i, it := range items {
		s, ok := it.(string)
		if !ok {
			t.Fatalf("list item %v is not a string", it)
		}
		out[i] = s
	}
	return out
}

func TestGitlab_AC5_CITemplateLint(t *testing.T) {
	doc, raw := loadTemplate(t)
	if len(doc) != 1 {
		t.Errorf("an included template defines only its job, got keys %v", keysOf(doc))
	}
	job, ok := doc["forge-qa"].(map[string]any)
	if !ok {
		t.Fatalf("job forge-qa is missing: %v", keysOf(doc))
	}
	for k := range job {
		if !jobKeywords[k] {
			t.Errorf("job keyword %q is not a GitLab CI keyword", k)
		}
	}
	if job["stage"] != "test" {
		t.Errorf("stage = %v, want test", job["stage"])
	}
	if img, _ := job["image"].(string); img == "" {
		t.Error("the job has no image")
	}
	rules := job["rules"].([]any)
	if len(rules) == 0 || rules[0].(map[string]any)["if"] == nil {
		t.Errorf("rules = %v, want an if on merge_request_event", rules)
	}
	if !strings.Contains(rules[0].(map[string]any)["if"].(string), "merge_request_event") {
		t.Errorf("the job must run for merge request pipelines: %v", rules[0])
	}
	script := stringList(t, job["script"])
	if len(script) == 0 {
		t.Fatal("empty script")
	}
	body := strings.Join(script, "\n")
	for _, v := range []string{"FORGE_QA_URL", "FORGE_QA_API_KEY", "FORGE_QA_PROJECT"} {
		if !strings.Contains(body, "${"+v+":?") {
			t.Errorf("the script does not require %s", v)
		}
		if !strings.Contains(raw, v) {
			t.Errorf("the template does not mention %s", v)
		}
	}
	if !strings.Contains(body, "forge-qa run") || !strings.Contains(body, "--wait") {
		t.Errorf("the script does not run the CLI in CI mode:\n%s", body)
	}
	if af, _ := job["allow_failure"].(map[string]any); af == nil || af["exit_codes"] != 3 {
		t.Errorf("allow_failure = %v, want exit_codes 3 (risk)", job["allow_failure"])
	}
	if !regexp.MustCompile(`(?m)^\s*artifacts:`).MatchString(raw) {
		t.Error("the verdict file is not kept as an artifact")
	}
	for _, leak := range []string{"glpat-", "Bearer ", "password", "BEGIN PRIVATE KEY"} {
		if strings.Contains(raw, leak) {
			t.Errorf("the template contains %q", leak)
		}
	}
	for _, v := range []string{"FORGE_QA_IMAGE", "GIT_STRATEGY"} {
		if _, ok := job["variables"].(map[string]any)[v]; !ok {
			t.Errorf("variables.%s is not defined", v)
		}
	}
}

func keysOf(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func writeScript(t *testing.T) string {
	t.Helper()
	doc, _ := loadTemplate(t)
	body := strings.Join(stringList(t, doc["forge-qa"].(map[string]any)["script"]), "\n")
	path := filepath.Join(t.TempDir(), "job.sh")
	if err := os.WriteFile(path, []byte(body+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGitlab_AC5_CITemplateScriptIsValidShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	if out, err := exec.Command(sh, "-n", writeScript(t)).CombinedOutput(); err != nil {
		t.Fatalf("sh -n: %v\n%s", err, out)
	}
}

func TestGitlab_AC5_CITemplateScriptPassesTheCLIExitCode(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	script := writeScript(t)
	bin := t.TempDir()
	cli := "#!/bin/sh\necho \"$@\" > \"$ARGS_FILE\"\necho '{\"verdict\":\"x\"}'\nexit \"$FAKE_EXIT\"\n"
	if err := os.WriteFile(filepath.Join(bin, "forge-qa"), []byte(cli), 0o700); err != nil {
		t.Fatal(err)
	}
	base := []string{
		"PATH=" + bin + ":" + os.Getenv("PATH"),
		"FORGE_QA_URL=https://qa.example.test", "FORGE_QA_API_KEY=k", "FORGE_QA_PROJECT=P1",
		"CI_COMMIT_SHA=abc123", "CI_MERGE_REQUEST_SOURCE_BRANCH_NAME=feature/FQA-12-login", "CI_MERGE_REQUEST_TITLE=Add login",
	}
	verdictWritten := false
	run := func(exit string, env ...string) (string, int, string) {
		dir := t.TempDir()
		args := filepath.Join(dir, "args")
		cmd := exec.Command(sh, script)
		cmd.Dir = dir
		cmd.Env = append(append([]string{"FAKE_EXIT=" + exit, "ARGS_FILE=" + args}, base...), env...)
		out, err := cmd.CombinedOutput()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(args)
		if _, err := os.Stat(filepath.Join(dir, "forge-qa-verdict.json")); err == nil {
			verdictWritten = true
		}
		return strings.TrimSpace(string(got)), code, string(out)
	}

	for _, exit := range []string{"0", "2", "3", "4"} {
		args, code, out := run(exit)
		if code != atoi(exit) {
			t.Errorf("CLI exit %s -> job exit %d\n%s", exit, code, out)
		}
		if !verdictWritten {
			t.Errorf("exit %s: no verdict file written", exit)
		}
		verdictWritten = false
		if args != "run FQA-12 --ref abc123 --wait --output json" {
			t.Errorf("CLI args = %q", args)
		}
	}
	if args, _, _ := run("0", "FORGE_QA_TICKET=OPS-9"); !strings.HasPrefix(args, "run OPS-9 ") {
		t.Errorf("FORGE_QA_TICKET ignored: %q", args)
	}
	if _, code, out := run("0", "CI_MERGE_REQUEST_SOURCE_BRANCH_NAME=main", "CI_MERGE_REQUEST_TITLE=no key"); code != 1 || !strings.Contains(out, "no ticket key") {
		t.Errorf("without a key: exit %d\n%s", code, out)
	}
	if _, code, out := run("0", "FORGE_QA_URL="); code == 0 || !strings.Contains(out, "FORGE_QA_URL") {
		t.Errorf("without FORGE_QA_URL: exit %d\n%s", code, out)
	}
}

func atoi(s string) int { return int(s[0] - '0') }
