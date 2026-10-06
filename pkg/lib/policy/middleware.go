package policy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
)

// DeniedError is returned by a Middleware hook when the policy refuses an
// operation or cannot decide. It matches ports.ErrPolicyDenied with errors.Is.
type DeniedError struct {
	Input    common.PolicyInput
	Decision common.PolicyDecision
	// Err is the engine failure behind a policy_error denial, if any.
	Err error
}

// Error lists the operation kind and the reasons; it never prints a command line.
func (e *DeniedError) Error() string {
	return fmt.Sprintf("policy: %s denied: %s", e.Input.Kind, strings.Join(e.Decision.Reasons, "; "))
}

// Unwrap exposes ports.ErrPolicyDenied and the engine failure.
func (e *DeniedError) Unwrap() []error {
	if e.Err != nil {
		return []error{ports.ErrPolicyDenied, e.Err}
	}
	return []error{ports.ErrPolicyDenied}
}

// Middleware is the set of hooks the sandbox adapter calls before it touches
// the workspace, and the integrity checker calls before it changes a test
// file. Each hook returns nil when the operation may proceed.
type Middleware struct {
	policy ports.Policy
	run    common.PolicyRun
	root   string
}

// NewMiddleware binds policy to one run. root is the workspace directory
// relative paths are resolved against; it must be the root the Engine was built
// with.
func NewMiddleware(p ports.Policy, run common.PolicyRun, root string) *Middleware {
	return &Middleware{policy: p, run: run, root: root}
}

// Write checks a write to p.
func (m *Middleware) Write(ctx context.Context, p string) error { return m.file(ctx, "write", p) }

// Delete checks the removal of p.
func (m *Middleware) Delete(ctx context.Context, p string) error { return m.file(ctx, "delete", p) }

// Exec checks running argv. Command is set to the joined argv.
func (m *Middleware) Exec(ctx context.Context, argv []string) error {
	return m.Check(ctx, common.PolicyInput{Kind: "exec", Command: strings.Join(argv, " "), Argv: argv})
}

// Network checks a connection to host (host or host:port).
func (m *Middleware) Network(ctx context.Context, host string) error {
	return m.Check(ctx, common.PolicyInput{Kind: "network", Host: host})
}

// Check evaluates in with the run of the middleware and converts a denial or
// engine failure into a *DeniedError.
func (m *Middleware) Check(ctx context.Context, in common.PolicyInput) error {
	in.Run = m.runOrZero()
	if m == nil || m.policy == nil {
		return &DeniedError{Input: in, Decision: common.PolicyDecision{Reasons: []string{ReasonPolicyError}}, Err: errNoPolicy}
	}
	dec, err := m.policy.Evaluate(ctx, in)
	if err != nil {
		dec.Allow = false
		if len(dec.Reasons) == 0 {
			dec.Reasons = []string{ReasonPolicyError}
		}
		return &DeniedError{Input: in, Decision: dec, Err: err}
	}
	if !dec.Allow {
		return &DeniedError{Input: in, Decision: dec}
	}
	return nil
}

func (m *Middleware) file(ctx context.Context, kind, p string) error {
	in := common.PolicyInput{Kind: kind, Path: p}
	abs := p
	if !filepath.IsAbs(abs) && m != nil {
		abs = filepath.Join(m.root, p)
	}
	real, err := resolve(abs)
	if err == nil && strings.ContainsRune(abs, 0) {
		err = errors.New("policy: path contains a NUL byte")
	}
	if err != nil {
		in.Run = m.runOrZero()
		return &DeniedError{Input: in, Decision: common.PolicyDecision{Reasons: []string{"realpath_error"}}, Err: err}
	}
	in.RealPath = real
	return m.Check(ctx, in)
}

// maxLinkHops bounds the symlink chain resolve follows.
const maxLinkHops = 40

// resolve is fsx.RealPath plus the case it cannot see: a dangling symlink as the
// last element, which a write would create the target of. The chain is followed
// by hand until the final element is not a link.
func resolve(p string) (string, error) {
	for hops := 0; hops < maxLinkHops; hops++ {
		fi, err := os.Lstat(p)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			return fsx.RealPath(p)
		}
		target, err := os.Readlink(p)
		if err != nil {
			return "", fmt.Errorf("policy: read link %q: %w", p, err)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(p), target)
		}
		p = target
	}
	return "", fmt.Errorf("policy: too many symbolic links at %q", p)
}

func (m *Middleware) runOrZero() common.PolicyRun {
	if m == nil {
		return common.PolicyRun{}
	}
	return m.run
}

var errNoPolicy = errors.New("policy: middleware has no policy")
