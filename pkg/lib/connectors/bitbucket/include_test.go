package bitbucket_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	includeDir  = "../../../../deploy/ci/bitbucket"
	includeFile = "bitbucket-pipelines-include.yml"
	runCommand  = "forge-qa ci --pr $BITBUCKET_PR_ID"
)

func runShellTest(t *testing.T, file string) (string, error) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	out, err := exec.Command(bash, filepath.Join(includeDir, "test-include.sh"), file).CombinedOutput()
	return string(out), err
}

func TestBitbucket_AC5_PipelinesIncludePassesItsShellTest(t *testing.T) {
	out, err := runShellTest(t, filepath.Join(includeDir, includeFile))
	if err != nil {
		t.Fatalf("test-include.sh failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "ok") {
		t.Errorf("output = %q", out)
	}
}

func TestBitbucket_AC5_PipelinesIncludeShellTestCatchesBrokenIncludes(t *testing.T) {
	good, err := os.ReadFile(filepath.Join(includeDir, includeFile))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"wrong command":       strings.Replace(string(good), runCommand, "forge-qa ci --pr 1", 1),
		"no pull-requests":    strings.Replace(string(good), "pull-requests:", "branches:", 1),
		"no key variable":     strings.ReplaceAll(string(good), "FORGE_QA_API_KEY", "SOMETHING_ELSE"),
		"credential in file":  string(good) + "\nvariables:\n  FORGE_QA_API_KEY: abcdef0123456789abcdef\n",
		"step not reused":     strings.Replace(string(good), "- step: *forge-qa", "- step: {name: x, script: [true]}", 1),
		"step not an anchor":  strings.Replace(string(good), "&forge-qa", "", 1),
		"command not in step": strings.Replace(string(good), "          - "+runCommand+"\n", "", 1),
	}
	for name, content := range cases {
		path := filepath.Join(t.TempDir(), includeFile)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := runShellTest(t, path); err == nil {
			t.Errorf("%s: the shell test passed a broken include:\n%s", name, out)
		}
	}
	if _, err := runShellTest(t, filepath.Join(t.TempDir(), "missing.yml")); err == nil {
		t.Error("a missing include must fail the shell test")
	}
}

func TestBitbucket_AC5_PipelinesIncludeIsAPullRequestStepThatRunsForgeQACI(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(includeDir, includeFile))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Definitions struct {
			Steps []struct {
				Step struct {
					Name   string   `yaml:"name"`
					Script []string `yaml:"script"`
				} `yaml:"step"`
			} `yaml:"steps"`
		} `yaml:"definitions"`
		Pipelines struct {
			PullRequests map[string][]struct {
				Step struct {
					Name   string   `yaml:"name"`
					Script []string `yaml:"script"`
				} `yaml:"step"`
			} `yaml:"pull-requests"`
		} `yaml:"pipelines"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("the include is not valid YAML: %v", err)
	}
	steps := doc.Pipelines.PullRequests["**"]
	if len(steps) != 1 || steps[0].Step.Name != "FORGE-QA" {
		t.Fatalf("pull-requests steps = %+v", steps)
	}
	script := steps[0].Step.Script
	if len(script) == 0 || script[len(script)-1] != runCommand {
		t.Errorf("script = %q, want it to end with %q", script, runCommand)
	}
	if !strings.Contains(strings.Join(script, "\n"), "FORGE_QA_API_KEY") {
		t.Errorf("the step never checks FORGE_QA_API_KEY: %q", script)
	}
	if len(doc.Definitions.Steps) != 1 {
		t.Errorf("definitions.steps = %+v", doc.Definitions.Steps)
	}
	if strings.Contains(string(raw), "FORGE_QA_API_KEY=") {
		t.Error("the include must not assign the API key")
	}
}
