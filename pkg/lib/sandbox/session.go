package sandbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const cleanupTimeout = 30 * time.Second

// Session is one running sandbox (ports.Session). Operations are serialized;
// Close may be called from another goroutine to abort a running command.
type Session struct {
	b      backend
	spec   common.SandboxSpec
	opts   Options
	policy ports.Policy
	log    zerolog.Logger
	run    RunInfo
	id     string

	opMu     sync.Mutex
	base     string
	started  time.Time
	timeout  time.Duration
	finishMu sync.Mutex
	finished bool
}

var _ ports.Session = (*Session)(nil)

func newSession(ctx context.Context, b backend, spec common.SandboxSpec, opts Options, id string) *Session {
	run := RunFrom(ctx)
	ctx = log.WithReq(ctx, "", "", run.ProjectID, run.RunID, string(run.Stage))
	policy := opts.Policy
	if policy == nil {
		policy = ScopePolicy(spec.WriteScope, spec.EgressAllow)
	}
	return &Session{
		b:       b,
		spec:    spec,
		opts:    opts,
		policy:  policy,
		log:     log.FromCtx(ctx).With().Str("session_id", id).Logger(),
		run:     run,
		id:      id,
		started: time.Now(),
		timeout: time.Duration(spec.TimeoutMin) * opts.timeoutUnit(),
	}
}

func (s *Session) isFinished() bool {
	s.finishMu.Lock()
	defer s.finishMu.Unlock()
	return s.finished
}

// finish releases the backend and ledgers the wall time, once.
func (s *Session) finish(ctx context.Context) error {
	s.finishMu.Lock()
	if s.finished {
		s.finishMu.Unlock()
		return nil
	}
	s.finished = true
	s.finishMu.Unlock()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	err := s.b.close(ctx)
	wall := time.Since(s.started).Milliseconds()
	if s.opts.Ledger != nil {
		entry := common.LedgerEntry{
			ProjectID: s.run.ProjectID,
			RunID:     s.run.RunID,
			Kind:      "sandbox",
			Stage:     s.run.Stage,
			SkillKey:  s.run.SkillKey,
			TicketRef: s.run.TicketRef,
			WallMs:    wall,
		}
		if lerr := s.opts.Ledger.Append(ctx, entry); lerr != nil {
			s.log.Warn().Err(lerr).Int64("wall_ms", wall).Msg("sandbox_ledger_failed")
		}
	}
	s.log.Info().Int64("wall_ms", wall).Msg("sandbox_closed")
	return err
}

// Close implements ports.Session. Closing twice is not an error.
func (s *Session) Close(ctx context.Context) error { return s.finish(ctx) }

func (s *Session) deniedErr(op string, reasons []string) error {
	s.log.Warn().Str("op", op).Strs("reasons", reasons).Msg("sandbox_policy_denied")
	return &DeniedError{Op: op, Reasons: reasons}
}

// gate asks the policy before an operation. Any failure to decide denies.
func (s *Session) gate(ctx context.Context, op string, in common.PolicyInput) error {
	in.Run = common.PolicyRun{ProjectID: s.run.ProjectID, TicketRef: s.run.TicketRef, Stage: s.run.Stage}
	if s.run.SkillKey != "" {
		in.Run.SkillKeys = []string{s.run.SkillKey}
	}
	if s.spec.ReadOnly && (in.Kind == "write" || in.Kind == "delete") {
		return s.deniedErr(op, []string{"read_only_session: " + in.Path})
	}
	d, err := s.policy.Evaluate(ctx, in)
	if err != nil {
		return s.deniedErr(op, []string{"policy_error: " + err.Error()})
	}
	if !d.Allow {
		reasons := d.Reasons
		if len(reasons) == 0 {
			reasons = []string{"denied"}
		}
		return s.deniedErr(op, reasons)
	}
	return nil
}

func cleanPath(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, 0) {
		return "", invalid("path %q is empty or contains NUL", p)
	}
	c := path.Clean(p)
	if c == "." {
		return "", invalid("path %q names the workspace itself", p)
	}
	return c, nil
}

func cleanCwd(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if strings.ContainsRune(p, 0) {
		return "", invalid("cwd contains NUL")
	}
	c := path.Clean(p)
	if path.IsAbs(c) || c == ".." || strings.HasPrefix(c, "../") {
		return "", invalid("cwd %q must be inside the workspace", p)
	}
	if c == "." {
		return "", nil
	}
	return c, nil
}

func (s *Session) runRaw(ctx context.Context, e rawExec) (rawResult, error) {
	env := map[string]string{}
	for k, v := range s.b.env() {
		env[k] = v
	}
	for k, v := range s.spec.Env {
		env[k] = v
	}
	for k, v := range e.Env {
		env[k] = v
	}
	e.Env = env
	return s.b.run(ctx, e)
}

// Exec implements ports.Session. The command runs with the session timeout,
// or ExecOptions.TimeoutSec when that is shorter. When it ends, every path it
// changed is checked against the policy; changes outside the write scope are
// reverted and the call returns the output together with ErrPolicyDenied.
func (s *Session) Exec(ctx context.Context, argv []string, opts common.ExecOptions) (common.ExecOutput, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.isFinished() {
		return common.ExecOutput{}, ports.ErrClosed
	}
	if len(argv) == 0 || argv[0] == "" {
		return common.ExecOutput{}, invalid("empty argv")
	}
	for _, a := range argv {
		if strings.ContainsRune(a, 0) {
			return common.ExecOutput{}, invalid("argv contains NUL")
		}
	}
	if err := checkEnv(opts.Env); err != nil {
		return common.ExecOutput{}, err
	}
	cwd, err := cleanCwd(opts.Cwd)
	if err != nil {
		return common.ExecOutput{}, err
	}
	if err := s.gate(ctx, "exec", common.PolicyInput{Kind: "exec", Command: argv[0], Argv: argv}); err != nil {
		return common.ExecOutput{}, err
	}

	limit := s.timeout
	if opts.TimeoutSec > 0 {
		if d := time.Duration(opts.TimeoutSec) * time.Second; d < limit {
			limit = d
		}
	}
	ectx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	began := time.Now()
	res, runErr := s.runRaw(ectx, rawExec{Argv: argv, Cwd: cwd, Env: opts.Env})
	out := common.ExecOutput{
		ExitCode:   res.ExitCode,
		Stdout:     string(res.Stdout),
		Stderr:     string(res.Stderr),
		DurationMs: time.Since(began).Milliseconds(),
	}
	if ectx.Err() != nil {
		_ = s.finish(ctx)
		out.ExitCode = -1
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		s.log.Warn().Dur("limit", limit).Msg("sandbox_exec_timeout")
		return out, fmt.Errorf("%w after %s", ErrTimeout, limit)
	}
	if runErr != nil {
		if s.isFinished() {
			return out, ports.ErrClosed
		}
		return out, fmt.Errorf("sandbox: exec: %w", runErr)
	}
	if err := s.enforceScope(ctx); err != nil {
		return out, err
	}
	return out, nil
}

// WriteFile implements ports.Session.
func (s *Session) WriteFile(ctx context.Context, p string, data []byte) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.isFinished() {
		return ports.ErrClosed
	}
	rel, err := cleanPath(p)
	if err != nil {
		return err
	}
	real, err := s.realpath(ctx, rel)
	if err != nil {
		return err
	}
	if err := s.gate(ctx, "write", common.PolicyInput{Kind: "write", Path: rel, RealPath: real}); err != nil {
		return err
	}
	res, err := s.runRaw(ctx, rawExec{
		Argv:  []string{"sh", "-c", `mkdir -p -- "$(dirname -- "$1")" && cat > "$1"`, "sh", real},
		Stdin: data,
	})
	if err != nil {
		return s.opErr("write", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("sandbox: write %s: exit %d: %s", rel, res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	return nil
}

// ReadFile implements ports.Session. A path that resolves outside the
// workspace is denied.
func (s *Session) ReadFile(ctx context.Context, p string) ([]byte, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.isFinished() {
		return nil, ports.ErrClosed
	}
	rel, err := cleanPath(p)
	if err != nil {
		return nil, err
	}
	real, err := s.realpath(ctx, rel)
	if err != nil {
		return nil, err
	}
	if real == ".." || strings.HasPrefix(real, "../") || path.IsAbs(real) {
		return nil, s.deniedErr("read", []string{"outside_workspace: " + rel})
	}
	res, err := s.runRaw(ctx, rawExec{Argv: []string{"sh", "-c", `test -f "$1" || exit 44; cat -- "$1"`, "sh", real}})
	if err != nil {
		return nil, s.opErr("read", err)
	}
	switch res.ExitCode {
	case 0:
		return res.Stdout, nil
	case 44:
		return nil, fmt.Errorf("%w: %s", ports.ErrNotFound, rel)
	}
	return nil, fmt.Errorf("sandbox: read %s: exit %d: %s", rel, res.ExitCode, strings.TrimSpace(string(res.Stderr)))
}

func (s *Session) opErr(op string, err error) error {
	if s.isFinished() {
		return ports.ErrClosed
	}
	return fmt.Errorf("sandbox: %s: %w", op, err)
}

func (s *Session) realpath(ctx context.Context, rel string) (string, error) {
	rs, err := s.b.realpaths(ctx, []string{rel})
	if err != nil || len(rs) != 1 {
		return "", fmt.Errorf("sandbox: resolve %s: %v", rel, err)
	}
	return rs[0], nil
}

// Collect implements ports.Session: every regular file in the workspace,
// outside .git, whose path matches a glob.
func (s *Session) Collect(ctx context.Context, globs []string) ([]common.SandboxArtifact, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.isFinished() {
		return nil, ports.ErrClosed
	}
	if len(globs) == 0 {
		return nil, nil
	}
	res, err := s.runRaw(ctx, rawExec{Argv: []string{"find", ".", "-path", "./.git", "-prune", "-o", "-type", "f", "-print0"}})
	if err != nil {
		return nil, s.opErr("collect", err)
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("sandbox: collect: find exit %d: %s", res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	var matched []string
	for _, f := range bytes.Split(res.Stdout, []byte{0}) {
		p := strings.TrimPrefix(string(f), "./")
		if p != "" && matchAny(globs, p) {
			matched = append(matched, p)
		}
	}
	sort.Strings(matched)
	out := make([]common.SandboxArtifact, 0, len(matched))
	for _, p := range matched {
		r, err := s.runRaw(ctx, rawExec{Argv: []string{"cat", "--", p}})
		if err != nil {
			return nil, s.opErr("collect", err)
		}
		if r.ExitCode != 0 {
			return nil, fmt.Errorf("sandbox: collect %s: exit %d", p, r.ExitCode)
		}
		if len(r.Stdout) > s.opts.maxArtifact() {
			return nil, invalid("artifact %s is larger than %d bytes", p, s.opts.maxArtifact())
		}
		sum := sha256.Sum256(r.Stdout)
		out = append(out, common.SandboxArtifact{Path: p, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(r.Stdout)), Data: r.Stdout})
	}
	return out, nil
}

// EgressLog returns what the egress proxy logged for this session, or "" when
// the implementation has no proxy (host mode).
func (s *Session) EgressLog(ctx context.Context) (string, error) {
	if l, ok := s.b.(interface {
		egressLog(context.Context) (string, error)
	}); ok {
		return l.egressLog(ctx)
	}
	return "", nil
}

var errNoBaseline = errors.New("sandbox: workspace has no baseline commit")
