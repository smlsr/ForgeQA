package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type scriptedExec struct {
	prefix string
	out    common.ExecOutput
}

// Sandbox starts in-memory sessions. Exec results are scripted with OnExec and
// default to exit code 0; when a Policy is set every write, delete and exec is
// evaluated first and a denial returns ErrPolicyDenied.
type Sandbox struct {
	base
	policy    ports.Policy
	baseFiles map[string][]byte
	execs     []scriptedExec
	sessions  int
}

var _ ports.Sandbox = (*Sandbox)(nil)

// NewSandbox returns a sandbox with no scripted commands and no policy.
func NewSandbox() *Sandbox { return &Sandbox{baseFiles: map[string][]byte{}} }

// WithPolicy makes every session consult p.
func (f *Sandbox) WithPolicy(p ports.Policy) *Sandbox {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.policy = p
	return f
}

// WithBaseFiles seeds the workspace every new session starts from.
func (f *Sandbox) WithBaseFiles(files map[string]string) *Sandbox {
	f.mu.Lock()
	defer f.mu.Unlock()
	for p, c := range files {
		f.baseFiles[p] = []byte(c)
	}
	return f
}

// OnExec scripts the result of every command whose joined argv starts with prefix.
// The first matching script wins.
func (f *Sandbox) OnExec(prefix string, out common.ExecOutput) *Sandbox {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.execs = append(f.execs, scriptedExec{prefix: prefix, out: out})
	return f
}

// Sessions returns how many sessions were started.
func (f *Sandbox) Sessions() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sessions
}

// Start implements ports.Sandbox.
func (f *Sandbox) Start(_ context.Context, spec common.SandboxSpec) (ports.Session, error) {
	unlock, err := f.begin("Start", spec.Image)
	if err != nil {
		return nil, err
	}
	defer unlock()
	f.sessions++
	files := make(map[string][]byte, len(f.baseFiles))
	baseCopy := make(map[string][]byte, len(f.baseFiles))
	for p, c := range f.baseFiles {
		files[p] = c
		baseCopy[p] = c
	}
	return &Session{sb: f, spec: spec, files: files, base: baseCopy}, nil
}

// Session is a fake sandbox session. Its state is guarded by the owning Sandbox.
type Session struct {
	sb     *Sandbox
	spec   common.SandboxSpec
	files  map[string][]byte
	base   map[string][]byte
	closed bool
}

var _ ports.Session = (*Session)(nil)

func (s *Session) check(ctx context.Context, in common.PolicyInput) error {
	if s.sb.policy == nil {
		return nil
	}
	d, err := s.sb.policy.Evaluate(ctx, in)
	if err != nil {
		return fmt.Errorf("%w: policy error: %v", ports.ErrPolicyDenied, err)
	}
	if !d.Allow {
		return fmt.Errorf("%w: %s", ports.ErrPolicyDenied, strings.Join(d.Reasons, "; "))
	}
	return nil
}

// Exec implements ports.Session. `rm [-f] path...` removes files after a
// delete check; every other command returns its scripted output.
func (s *Session) Exec(ctx context.Context, argv []string, _ common.ExecOptions) (common.ExecOutput, error) {
	unlock, err := s.sb.begin("Exec", strings.Join(argv, " "))
	if err != nil {
		return common.ExecOutput{}, err
	}
	defer unlock()
	if s.closed {
		return common.ExecOutput{}, ports.ErrClosed
	}
	if len(argv) == 0 {
		return common.ExecOutput{}, fmt.Errorf("%w: empty argv", ports.ErrInvalid)
	}
	if err := s.check(ctx, common.PolicyInput{Kind: "exec", Command: argv[0], Argv: argv}); err != nil {
		return common.ExecOutput{}, err
	}
	if argv[0] == "rm" {
		for _, p := range argv[1:] {
			if strings.HasPrefix(p, "-") {
				continue
			}
			if err := s.check(ctx, common.PolicyInput{Kind: "delete", Path: p, RealPath: p}); err != nil {
				return common.ExecOutput{}, err
			}
			delete(s.files, p)
		}
		return common.ExecOutput{}, nil
	}
	line := strings.Join(argv, " ")
	for _, e := range s.sb.execs {
		if strings.HasPrefix(line, e.prefix) {
			return e.out, nil
		}
	}
	return common.ExecOutput{}, nil
}

// WriteFile implements ports.Session.
func (s *Session) WriteFile(ctx context.Context, path string, data []byte) error {
	unlock, err := s.sb.begin("WriteFile", path, fmt.Sprintf("%d bytes", len(data)))
	if err != nil {
		return err
	}
	defer unlock()
	if s.closed {
		return ports.ErrClosed
	}
	if s.spec.ReadOnly {
		return fmt.Errorf("%w: session is read-only", ports.ErrPolicyDenied)
	}
	if err := s.check(ctx, common.PolicyInput{Kind: "write", Path: path, RealPath: path}); err != nil {
		return err
	}
	s.files[path] = append([]byte(nil), data...)
	return nil
}

// ReadFile implements ports.Session.
func (s *Session) ReadFile(_ context.Context, path string) ([]byte, error) {
	unlock, err := s.sb.begin("ReadFile", path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if s.closed {
		return nil, ports.ErrClosed
	}
	c, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ports.ErrNotFound, path)
	}
	return append([]byte(nil), c...), nil
}

// Diff implements ports.Session against the files present at Start.
func (s *Session) Diff(_ context.Context) (common.DiffResult, error) {
	unlock, err := s.sb.begin("Diff")
	if err != nil {
		return common.DiffResult{}, err
	}
	defer unlock()
	if s.closed {
		return common.DiffResult{}, ports.ErrClosed
	}
	return diffTrees(s.base, s.files), nil
}

// Collect implements ports.Session.
func (s *Session) Collect(_ context.Context, globs []string) ([]common.SandboxArtifact, error) {
	unlock, err := s.sb.begin("Collect", strings.Join(globs, ","))
	if err != nil {
		return nil, err
	}
	defer unlock()
	if s.closed {
		return nil, ports.ErrClosed
	}
	paths := make([]string, 0, len(s.files))
	for p := range s.files {
		if matchAny(globs, p) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	out := make([]common.SandboxArtifact, 0, len(paths))
	for _, p := range paths {
		sum := sha256.Sum256(s.files[p])
		out = append(out, common.SandboxArtifact{Path: p, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(s.files[p])), Data: append([]byte(nil), s.files[p]...)})
	}
	return out, nil
}

// Close implements ports.Session. Closing twice is not an error.
func (s *Session) Close(_ context.Context) error {
	unlock, err := s.sb.begin("Close")
	if err != nil {
		return err
	}
	defer unlock()
	s.closed = true
	return nil
}
