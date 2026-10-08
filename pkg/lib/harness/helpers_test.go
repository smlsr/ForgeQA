package harness

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type execCall struct {
	Argv []string
	Opts common.ExecOptions
}

// memSession is a ports.Session over a map. onExec stands for a recorded CLI:
// it may write files, as the agent would.
type memSession struct {
	mu     sync.Mutex
	files  map[string][]byte
	execs  []execCall
	onExec func(s *memSession, argv []string) common.ExecOutput
	deny   func(path string) bool
}

var _ ports.Session = (*memSession)(nil)

func newMemSession() *memSession { return &memSession{files: map[string][]byte{}} }

func (s *memSession) Exec(_ context.Context, argv []string, opts common.ExecOptions) (common.ExecOutput, error) {
	s.mu.Lock()
	s.execs = append(s.execs, execCall{Argv: argv, Opts: opts})
	fn := s.onExec
	s.mu.Unlock()
	if fn == nil {
		return common.ExecOutput{}, nil
	}
	return fn(s, argv), nil
}

func (s *memSession) WriteFile(_ context.Context, path string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deny != nil && s.deny(path) {
		return fmt.Errorf("%w: %s", ports.ErrPolicyDenied, path)
	}
	s.files[path] = append([]byte(nil), data...)
	return nil
}

func (s *memSession) ReadFile(_ context.Context, path string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ports.ErrNotFound, path)
	}
	return append([]byte(nil), b...), nil
}

func (s *memSession) Diff(context.Context) (common.DiffResult, error) {
	return common.DiffResult{}, nil
}

func (s *memSession) Collect(context.Context, []string) ([]common.SandboxArtifact, error) {
	return nil, nil
}

func (s *memSession) Close(context.Context) error { return nil }

func (s *memSession) put(path, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = []byte(content)
}

func (s *memSession) paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.files))
	for p := range s.files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func (s *memSession) lastExec() execCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.execs[len(s.execs)-1]
}

func skill(key, md string, mcp []string, sections ...common.MemorySection) SkillBundle {
	return SkillBundle{
		Manifest: common.SkillManifest{Key: key, MCPTools: mcp, MemorySections: sections},
		SkillMD:  md,
		Files:    map[string]string{"templates/case.tmpl": "template of " + key, "examples/ok_test.txt": "example of " + key},
	}
}

func baseInput(skills ...SkillBundle) TaskInput {
	return TaskInput{
		TicketMarkdown: "# HOS-77 retention\n\nAC-1 keeps 24h of stream entries.",
		Cases: []common.TestCase{{
			ID: "c1", ACIDs: []string{"AC-1"}, Kind: common.TestKindIntegration, Target: "XTRIM", SkillKey: "redis-inject",
			Steps: []string{"add entries"}, Expected: []string{"old entries trimmed"},
		}},
		Steps:        []common.Step{{ID: "s2", ACID: "AC-1", Order: 2, Action: "read stream", Expected: "only recent"}, {ID: "s1", ACID: "AC-1", Order: 1, Action: "add old entry", Expected: "stored"}},
		Skills:       skills,
		Conventions:  "Use table tests.",
		AllowedPaths: []string{"tests/redis/**"},
	}
}

func has(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
