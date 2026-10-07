package skills

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/skills/images"
)

// RunScope says which project and run a skill call is for, and which test
// kinds apply to the run. Execute refuses a skill that proves none of them.
type RunScope struct {
	ProjectID string
	RunID     string
	TicketRef string
	// ApplicableKinds are the kinds the run's applicability decision kept.
	ApplicableKinds []common.TestKind
}

type scopeKey struct{}

// WithScope returns ctx carrying scope.
func WithScope(ctx context.Context, s RunScope) context.Context {
	return context.WithValue(ctx, scopeKey{}, s)
}

// ScopeFrom returns the scope in ctx. An empty ProjectID, RunID or TicketRef
// is filled from sandbox.RunFrom(ctx).
func ScopeFrom(ctx context.Context) RunScope {
	s, _ := ctx.Value(scopeKey{}).(RunScope)
	run := sandbox.RunFrom(ctx)
	if s.ProjectID == "" {
		s.ProjectID = run.ProjectID
	}
	if s.RunID == "" {
		s.RunID = run.RunID
	}
	if s.TicketRef == "" {
		s.TicketRef = run.TicketRef
	}
	return s
}

// NoteSink receives integrity notes: facts about a run a reviewer should see.
type NoteSink interface {
	Note(ctx context.Context, scope RunScope, kind, text string)
}

// NoteFunc adapts a function to NoteSink.
type NoteFunc func(ctx context.Context, scope RunScope, kind, text string)

// Note implements NoteSink.
func (f NoteFunc) Note(ctx context.Context, scope RunScope, kind, text string) {
	f(ctx, scope, kind, text)
}

// Integrity note kinds.
const (
	// NoteSkillRefused is logged when Execute refuses a skill (Q8).
	NoteSkillRefused = "skill_refused"
)

// RuntimeOptions configure a Runtime.
type RuntimeOptions struct {
	// Sandbox starts the sessions the runtime owns: self-tests, and Execute
	// when it is called without a session.
	Sandbox ports.Sandbox
	// Images turns a manifest's image into the reference the sandbox runs.
	// Nil uses the manifest's image as written.
	Images *images.Resolver
	// Notes receives integrity notes. Nil logs them.
	Notes NoteSink
	// RepoRoot is the folder selfTest.fixture is relative to. Empty is the working directory.
	RepoRoot string
	// SandboxEnv is added to the environment of sessions the runtime starts.
	SandboxEnv map[string]string
	// Logger receives runtime events. The zero value discards them.
	Logger zerolog.Logger
}

// Runtime authors with, executes and self-tests skills.
type Runtime struct {
	reg  *Registry
	opts RuntimeOptions

	mu   sync.Mutex
	sems map[string]chan struct{}
}

// NewRuntime returns a Runtime over reg.
func NewRuntime(reg *Registry, opts RuntimeOptions) *Runtime {
	return &Runtime{reg: reg, opts: opts, sems: map[string]chan struct{}{}}
}

// resolve finds the skill a call may use: the bundled one, or one the scope's
// project owns.
func (rt *Runtime) resolve(ctx context.Context, key string) (*Skill, error) {
	if s, ok := rt.reg.Get(key); ok {
		return s, nil
	}
	if p := ScopeFrom(ctx).ProjectID; p != "" {
		own, err := rt.reg.store.ProjectCatalog(ctx, p)
		if err != nil {
			return nil, err
		}
		for _, row := range own {
			if row.Key == key {
				return rt.reg.skillFromRow(row)
			}
		}
	}
	return nil, fmt.Errorf("%w: skill %s", ports.ErrNotFound, key)
}

func (rt *Runtime) refuse(ctx context.Context, scope RunScope, key, reason string) error {
	text := fmt.Sprintf("skill %s refused: %s", key, reason)
	if rt.opts.Notes != nil {
		rt.opts.Notes.Note(ctx, scope, NoteSkillRefused, text)
	}
	rt.opts.Logger.Warn().Str("event", NoteSkillRefused).Str("skill_key", key).Str("project_id", scope.ProjectID).
		Str("run_id", scope.RunID).Str("reason", reason).Msg("integrity_note")
	return &NotApplicableError{Skill: key, Reason: reason}
}

func (rt *Runtime) acquire(ctx context.Context, key string, parallelism int) (release func(), err error) {
	if parallelism < 1 {
		parallelism = 1
	}
	rt.mu.Lock()
	sem, ok := rt.sems[key]
	if !ok || cap(sem) != parallelism {
		sem = make(chan struct{}, parallelism)
		rt.sems[key] = sem
	}
	rt.mu.Unlock()
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (rt *Runtime) imageFor(m common.SkillManifest) (string, error) {
	if m.Execution.Image == "" || rt.opts.Images == nil {
		return m.Execution.Image, nil
	}
	return rt.opts.Images.Resolve(m.Execution.Image)
}

func (rt *Runtime) startSession(ctx context.Context, m common.SkillManifest, scope RunScope, spec common.SandboxSpec) (ports.Session, error) {
	if rt.opts.Sandbox == nil {
		return nil, invalid("no sandbox configured and no session passed")
	}
	img, err := rt.imageFor(m)
	if err != nil {
		return nil, err
	}
	spec.Image = img
	if spec.TimeoutMin == 0 {
		spec.TimeoutMin = m.Execution.TimeoutMinutes
	}
	env := map[string]string{}
	for k, v := range rt.opts.SandboxEnv {
		env[k] = v
	}
	for k, v := range spec.Env {
		env[k] = v
	}
	if len(env) > 0 {
		spec.Env = env
	}
	ctx = sandbox.WithRun(ctx, sandbox.RunInfo{ProjectID: scope.ProjectID, RunID: scope.RunID, TicketRef: scope.TicketRef, SkillKey: m.Key})
	return rt.opts.Sandbox.Start(ctx, spec)
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "..." + s[len(s)-n:]
}

func ms(d time.Duration) int64 { return d.Milliseconds() }

func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' })
}
