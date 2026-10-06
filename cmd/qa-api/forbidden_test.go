package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The tokens are assembled from halves so this file does not trip the gate it tests.
const (
	tokGin      = "gin" + "-gonic"
	tokAutoMig  = "Auto" + "Migrate"
	tokRedisCli = "redis." + "NewClient"
)

// runForbidden copies fixtures from testdata/forbidden into a scratch tree
// (name -> destination under the tree) and runs scripts/forbidden.sh on it.
func runForbidden(t *testing.T, files map[string]string) (output string, exitCode int) {
	t.Helper()
	requireTool(t, "bash")
	requireTool(t, "grep")
	root := repoRoot(t)
	tree := t.TempDir()
	for fixture, dest := range files {
		target := filepath.Join(tree, dest)
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(root, "cmd", "qa-api", "testdata", "forbidden", fixture)
		if err := os.WriteFile(target, []byte(readFile(t, src)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "forbidden.sh"), tree)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("run forbidden.sh: %v", err)
	}
	return string(out), ee.ExitCode()
}

func TestForbidden_AC3_ginImport(t *testing.T) {
	out, code := runForbidden(t, map[string]string{"gin_import.go.txt": "cmd/demo/main.go"})
	if code == 0 {
		t.Fatalf("exit = 0, want non-zero; output: %s", out)
	}
	if !strings.Contains(out, "cmd/demo/main.go") || !strings.Contains(out, tokGin) {
		t.Fatalf("output must name the file and token, got: %s", out)
	}
}

func TestForbidden_AC3_autoMigrate(t *testing.T) {
	out, code := runForbidden(t, map[string]string{"automigrate.go.txt": "cmd/demo/db.go"})
	if code == 0 {
		t.Fatalf("exit = 0, want non-zero; output: %s", out)
	}
	if !strings.Contains(out, "cmd/demo/db.go") || !strings.Contains(out, tokAutoMig) {
		t.Fatalf("output must name the file and token, got: %s", out)
	}
}

func TestForbidden_AC3_cleanTreePasses(t *testing.T) {
	out, code := runForbidden(t, map[string]string{"clean.go.txt": "cmd/demo/main.go"})
	if code != 0 {
		t.Fatalf("exit = %d, want 0; output: %s", code, out)
	}
}

func TestForbidden_AC3_redisClientOnlyInBus(t *testing.T) {
	out, code := runForbidden(t, map[string]string{"redis_in_bus.go.txt": "pkg/lib/bus/redis.go"})
	if code != 0 {
		t.Fatalf("redis client inside pkg/lib/bus must pass; exit = %d, output: %s", code, out)
	}
	out, code = runForbidden(t, map[string]string{"redis_elsewhere.go.txt": "pkg/lib/other/redis.go"})
	if code == 0 || !strings.Contains(out, tokRedisCli) {
		t.Fatalf("redis client outside pkg/lib/bus must fail; exit = %d, output: %s", code, out)
	}
}

func TestForbidden_AC3_repoIsClean(t *testing.T) {
	requireTool(t, "bash")
	out, err := exec.Command("bash", filepath.Join(repoRoot(t), "scripts", "forbidden.sh")).CombinedOutput()
	if err != nil {
		t.Fatalf("forbidden.sh on the repo failed: %v\n%s", err, out)
	}
}
