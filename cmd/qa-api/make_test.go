package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var makeTarget = regexp.MustCompile(`(?m)^([a-zA-Z0-9][a-zA-Z0-9_.-]*):`)

func TestMake_AC6_helpListsEveryTarget(t *testing.T) {
	requireTool(t, "make")
	root := repoRoot(t)

	out, err := exec.Command("make", "-s", "-C", root, "help").CombinedOutput()
	if err != nil {
		t.Fatalf("make help: %v\n%s", err, out)
	}
	help := string(out)

	targets := map[string]bool{}
	for _, m := range makeTarget.FindAllStringSubmatch(readFile(t, filepath.Join(root, "Makefile")), -1) {
		if !strings.HasPrefix(m[1], ".") {
			targets[m[1]] = true
		}
	}
	for _, want := range []string{
		"build", "test", "lint", "check", "ci", "compose-up", "compose-down",
		"schema", "seed", "e2e", "gen-api", "forbidden", "help",
	} {
		if !targets[want] {
			t.Errorf("Makefile has no target %q", want)
		}
	}
	for target := range targets {
		line := ""
		for _, l := range strings.Split(help, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), target+" ") {
				line = l
				break
			}
		}
		if line == "" {
			t.Errorf("make help does not list %q", target)
			continue
		}
		if len(strings.Fields(line)) < 2 {
			t.Errorf("make help lists %q without a description: %q", target, line)
		}
	}
}

func TestMake_AC6_buildStampsVersionFile(t *testing.T) {
	requireTool(t, "make")
	requireTool(t, "go")
	root := repoRoot(t)
	want := strings.TrimSpace(readFile(t, filepath.Join(root, "VERSION")))

	build := exec.Command("make", "-s", "-C", root, "build")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("make build: %v\n%s", err, out)
	}
	built := filepath.Join(root, "bin", "qa-api")
	if _, err := os.Stat(built); err != nil {
		t.Fatalf("make build did not produce ./bin/qa-api: %v", err)
	}
	out, err := exec.Command(built, "--version").Output()
	if err != nil {
		t.Fatalf("--version: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != want {
		t.Fatalf("--version = %q, want VERSION file content %q", got, want)
	}
}

func TestMake_AC5_checkRunsEveryGateAndMkFragments(t *testing.T) {
	requireTool(t, "make")
	root := repoRoot(t)
	tree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tree, "mk"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Makefile", "VERSION", "go.mod", "versions.yaml"} {
		if err := os.WriteFile(filepath.Join(tree, name), []byte(readFile(t, filepath.Join(root, name))), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	frag := "CHECK_TARGETS += probe-gate\n\n.PHONY: probe-gate\nprobe-gate: ## Test-only gate\n\t@echo probe-gate-ran\n"
	if err := os.WriteFile(filepath.Join(tree, "mk", "probe.mk"), []byte(frag), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("make", "-n", "-C", tree, "check").CombinedOutput()
	if err != nil {
		t.Fatalf("make -n check: %v\n%s", err, out)
	}
	plan := string(out)
	for _, gate := range []string{"gofmt -l", "go vet", "golangci-lint run", "go test", "scripts/forbidden.sh", "probe-gate-ran"} {
		if !strings.Contains(plan, gate) {
			t.Errorf("make check does not run %q; plan:\n%s", gate, plan)
		}
	}
}
