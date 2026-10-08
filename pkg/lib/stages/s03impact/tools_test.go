package s03impact

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runCheck(t *testing.T, tools []string, grammars string) (string, error) {
	t.Helper()
	bin := t.TempDir()
	for _, tool := range tools {
		writeFile(t, bin, tool, "#!/bin/sh\necho \""+tool+" 1.2.3\"\n")
		if err := os.Chmod(filepath.Join(bin, tool), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gf := filepath.Join(t.TempDir(), "GRAMMARS")
	writeFile(t, filepath.Dir(gf), "GRAMMARS", grammars)
	script, _ := filepath.Abs(filepath.Join(repoRoot, "images", "qa-worker", "code-tools", "check.sh"))
	cmd := exec.Command("/bin/sh", script)
	cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "GRAMMARS_FILE=" + gf}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const allGrammars = "tree-sitter-go v0.23.1\ntree-sitter-python v0.23.2\ntree-sitter-javascript v0.23.0\ntree-sitter-typescript v0.23.0\ntree-sitter-java v0.23.2\n"

func TestS03_AC6_codeToolsCheckPassesWhenEverythingIsThere(t *testing.T) {
	out, err := runCheck(t, []string{"oasdiff", "rg", "git"}, allGrammars)
	if err != nil {
		t.Fatalf("check failed: %v\n%s", err, out)
	}
	for _, want := range []string{"oasdiff: oasdiff 1.2.3", "ripgrep: rg 1.2.3", "tree-sitter-java: v0.23.2"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestS03_AC6_codeToolsCheckFailsOnAMissingToolOrGrammar(t *testing.T) {
	if out, err := runCheck(t, []string{"rg", "git"}, allGrammars); err == nil || !strings.Contains(out, "oasdiff: not available") {
		t.Errorf("a missing oasdiff must fail: %v\n%s", err, out)
	}
	if out, err := runCheck(t, []string{"oasdiff", "rg", "git"}, "tree-sitter-go v0.23.1\n"); err == nil || !strings.Contains(out, "tree-sitter-java: grammar missing") {
		t.Errorf("a missing grammar must fail: %v\n%s", err, out)
	}
}
