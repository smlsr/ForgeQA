package skills

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	builtinDir = "../../../skills"
	specDir    = "../../../FORGEQA/spec/skills"
	repoRoot   = "../../.."
	projectA   = "p-alpha"
	projectB   = "p-beta"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("LOG_LEVEL", "fatal")
	os.Exit(m.Run())
}

// skillSpec describes a scratch skill folder.
type skillSpec struct {
	key      string
	version  string
	maturity string
	proves   string
	runner   string
	command  string
	required string
	optional string
	parallel int
	guide    string
	extra    string
}

const goodGuide = `# Skill: %s

Use when a test of this kind is needed.

## Setup
Start the service.

## Pattern
Inject, then poll.

## What to assert
Counts match.

## Anti-patterns
Sleeping without polling.

## Example
See examples/.
`

func (s skillSpec) yaml() string {
	if s.version == "" {
		s.version = "1.0.0"
	}
	if s.maturity == "" {
		s.maturity = "approved"
	}
	if s.proves == "" {
		s.proves = "unit"
	}
	if s.runner == "" {
		s.runner = "gotest"
	}
	if s.command == "" {
		s.command = "go test ./..."
	}
	if s.required == "" {
		s.required = "junit"
	}
	opt := ""
	if s.optional != "" {
		opt = "\n  optional: [" + s.optional + "]"
	}
	par := ""
	if s.parallel > 0 {
		par = fmt.Sprintf("\n  parallelism: %d", s.parallel)
	}
	return fmt.Sprintf(`key: %s
version: %s
maturity: %s
title: Scratch %s
summary: A scratch skill.
proves: [%s]
languages: [go]
applicability:
  costClass: low
outputPaths:
  go: ["**/*_scratch_test.go"]
execution:
  runner: %s
  image: ghcr.io/forge-qa/skill-go:1
  command: %q
  timeoutMinutes: 5%s
evidenceRules:
  required: [%s]%s
%s`, s.key, s.version, s.maturity, s.key, s.proves, s.runner, s.command, par, s.required, opt, s.extra)
}

// writeSkill writes a scratch skill under root/<key>.
func writeSkill(t testing.TB, root string, s skillSpec) string {
	t.Helper()
	dir := filepath.Join(root, s.key)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	guide := s.guide
	if guide == "" {
		guide = fmt.Sprintf(goodGuide, s.key)
	}
	for name, body := range map[string]string{FileSkillYAML: s.yaml(), FileSkillMD: guide} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeFile(t testing.TB, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// loaded returns a registry over a MemStore with the scratch skills loaded and synced.
func loaded(t testing.TB, specs ...skillSpec) (*Registry, *MemStore, string) {
	t.Helper()
	root := t.TempDir()
	for _, s := range specs {
		writeSkill(t, root, s)
	}
	store := NewMemStore()
	reg := NewRegistry(RegistryOptions{Store: store, ImportedDir: t.TempDir(), AllowFileGit: true})
	if err := reg.Boot(context.Background(), root); err != nil {
		t.Fatalf("Boot: %v", err)
	}
	return reg, store, root
}

func enable(t testing.TB, reg *Registry, project string, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if err := reg.Enable(context.Background(), project, k, true); err != nil {
			t.Fatalf("Enable %s: %v", k, err)
		}
	}
}

func scopeCtx(project string, kinds ...common.TestKind) context.Context {
	return WithScope(context.Background(), RunScope{ProjectID: project, RunID: "run-1", TicketRef: "HOS-1", ApplicableKinds: kinds})
}

func manifest(t testing.TB, reg *Registry, key string) common.SkillManifest {
	t.Helper()
	s, ok := reg.Get(key)
	if !ok {
		t.Fatalf("skill %s is not loaded", key)
	}
	return s.Manifest
}

const junitPass = `<?xml version="1.0"?><testsuites><testsuite name="pkg"><testcase classname="pkg" name="TestA_AC1_ok" time="0.5"/><testcase classname="pkg" name="TestA_AC2_skip"><skipped/></testcase></testsuite></testsuites>`
const junitFail = `<testsuites><testsuite name="pkg"><testcase classname="pkg" name="TestA_AC1_bad"><failure message="boom"/></testcase></testsuite></testsuites>`

// recorder is a NoteSink that keeps what it hears.
type recorder struct {
	mu    sync.Mutex
	notes []string
}

func (r *recorder) Note(_ context.Context, s RunScope, kind, text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notes = append(r.notes, kind+": "+text+" ["+s.ProjectID+"]")
}

func (r *recorder) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.notes...)
}

func execLines(f *fakes.Sandbox) []string {
	var out []string
	for _, c := range f.CallsTo("Exec") {
		out = append(out, strings.Join(c.Args, " "))
	}
	return out
}

func newClock() *clock.Fake { return clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) }
