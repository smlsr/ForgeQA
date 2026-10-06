package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// hostSandbox runs commands in a temporary directory on the machine itself.
// It is for development (QA_SANDBOX_KIND=host) and refuses when QA_ENV=prod.
// It has no isolation: no resource limits, no egress proxy, no mounts. The
// environment is still scrubbed: only PATH and what the Spec passes in.
type hostSandbox struct{ opts Options }

var _ ports.Sandbox = (*hostSandbox)(nil)

// NewHost returns the host-mode sandbox. It fails when QA_ENV is prod.
func NewHost(opts Options) (ports.Sandbox, error) {
	if opts.inProd() {
		return nil, ErrHostModeInProd
	}
	return &hostSandbox{opts: opts}, nil
}

// Start implements ports.Sandbox.
func (h *hostSandbox) Start(ctx context.Context, spec common.SandboxSpec) (ports.Session, error) {
	if h.opts.inProd() {
		return nil, ErrHostModeInProd
	}
	spec, err := normalizeSpec(spec, h.opts, false)
	if err != nil {
		return nil, err
	}
	id := ids.New()
	dir, err := os.MkdirTemp("", "qa-sandbox-")
	if err != nil {
		return nil, fmt.Errorf("sandbox: temp dir: %w", err)
	}
	b := &hostBackend{dir: dir, ws: filepath.Join(dir, "workspace"), scratch: filepath.Join(dir, "scratch"), secrets: filepath.Join(dir, "secrets"), max: h.opts.maxOutput()}
	for _, d := range []string{b.ws, b.scratch, b.secrets} {
		if err := os.Mkdir(d, 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return nil, fmt.Errorf("sandbox: %w", err)
		}
	}
	if real, err := filepath.EvalSymlinks(b.ws); err == nil {
		b.ws = real
	}
	s := newSession(ctx, b, spec, h.opts, id)
	warnHostLimits(s.log, spec)
	repo := spec.RepoURL
	if p, ok := localRepoPath(repo); ok {
		abs, aerr := filepath.Abs(p)
		if aerr != nil {
			_ = s.finish(ctx)
			return nil, invalid("repoUrl %q: %v", repo, aerr)
		}
		repo = "file://" + abs
	}
	if err := s.prepare(ctx, repo); err != nil {
		_ = s.finish(ctx)
		return nil, err
	}
	s.log.Info().Str("kind", "host").Msg("sandbox_started")
	return s, nil
}

func warnHostLimits(l zerolog.Logger, spec common.SandboxSpec) {
	if len(spec.Mounts) > 0 || len(spec.EgressAllow) > 0 {
		l.Warn().Int("mounts", len(spec.Mounts)).Int("egress_allow", len(spec.EgressAllow)).
			Msg("sandbox_host_mode_does_not_enforce_mounts_or_egress")
	}
}

type hostBackend struct {
	dir, ws, scratch, secrets string
	max                       int
}

func (b *hostBackend) env() map[string]string {
	env := map[string]string{
		"PATH":   os.Getenv("PATH"),
		"HOME":   b.scratch,
		"TMPDIR": b.scratch,
		"LANG":   "C.UTF-8",
	}
	return env
}

func (b *hostBackend) scratchDir() string { return b.scratch }
func (b *hostBackend) secretDir() string  { return b.secrets }

func (b *hostBackend) close(context.Context) error {
	// Module caches are read-only trees: make every directory writable first.
	_ = filepath.WalkDir(b.dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	return os.RemoveAll(b.dir)
}

func (b *hostBackend) run(ctx context.Context, e rawExec) (rawResult, error) {
	cmd := exec.CommandContext(ctx, e.Argv[0], e.Argv[1:]...)
	cmd.Dir = b.ws
	if e.Cwd != "" {
		cmd.Dir = filepath.Join(b.ws, filepath.FromSlash(e.Cwd))
		if fi, err := os.Stat(cmd.Dir); err != nil || !fi.IsDir() {
			return rawResult{}, fmt.Errorf("%w: cwd %q is not a directory in the workspace", ports.ErrInvalid, e.Cwd)
		}
	}
	env := make([]string, 0, len(e.Env))
	for k, v := range e.Env {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	if len(e.Stdin) > 0 {
		cmd.Stdin = bytes.NewReader(e.Stdin)
	}
	out, errb := &limitBuffer{max: b.max}, &limitBuffer{max: b.max}
	cmd.Stdout, cmd.Stderr = out, errb
	killGroup(cmd)
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	res := rawResult{Stdout: out.Bytes(), Stderr: errb.Bytes()}
	if err == nil {
		return res, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		res.ExitCode = exitCodeOf(ee)
		return res, nil
	}
	if ctx.Err() != nil {
		res.ExitCode = -1
		return res, ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) || os.IsNotExist(err) {
		res.ExitCode = 127
		res.Stderr = append(res.Stderr, []byte(e.Argv[0]+": command not found\n")...)
		return res, nil
	}
	return res, err
}

// realpaths resolves each path under the workspace in Go, following symlinks
// (also dangling ones, which is what a write through them would create).
func (b *hostBackend) realpaths(_ context.Context, paths []string) ([]string, error) {
	out := make([]string, len(paths))
	for i, p := range paths {
		abs := p
		if !filepath.IsAbs(p) {
			abs = filepath.Join(b.ws, filepath.FromSlash(p))
		}
		resolved, err := resolveLinks(filepath.Clean(abs), 0)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(b.ws, resolved)
		if err != nil {
			return nil, err
		}
		out[i] = filepath.ToSlash(rel)
	}
	return out, nil
}

const maxLinkDepth = 40

// resolveLinks is filepath.EvalSymlinks for a path whose tail may not exist.
func resolveLinks(p string, depth int) (string, error) {
	if depth > maxLinkDepth {
		return "", fmt.Errorf("sandbox: too many symlinks resolving %s", p)
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real, nil
	}
	parent, name := filepath.Split(p)
	parent = filepath.Clean(parent)
	if parent == p {
		return p, nil
	}
	if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(p)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(parent, target)
		}
		return resolveLinks(filepath.Clean(target), depth+1)
	}
	rp, err := resolveLinks(parent, depth+1)
	if err != nil {
		return "", err
	}
	return filepath.Join(rp, name), nil
}
