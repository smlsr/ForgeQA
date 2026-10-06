package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Sandbox starts isolated workspaces (docker, host dev mode, k8s job, forge).
type Sandbox interface {
	// Start creates a workspace for spec and returns the session that drives it.
	Start(ctx context.Context, spec common.SandboxSpec) (Session, error)
}

// Session is one running sandbox. Every Exec, WriteFile and delete passes
// through the Policy port first; a denial returns ErrPolicyDenied. After Close
// every method returns ErrClosed.
type Session interface {
	// Exec runs argv in the workspace and returns its exit code and output. A
	// non-zero exit code is a result, not an error.
	Exec(ctx context.Context, argv []string, opts common.ExecOptions) (common.ExecOutput, error)
	// WriteFile writes data to path inside the workspace.
	WriteFile(ctx context.Context, path string, data []byte) error
	// ReadFile reads path. A missing file returns ErrNotFound.
	ReadFile(ctx context.Context, path string) ([]byte, error)
	// Diff returns the patch and rename-aware changed paths against the state at Start.
	Diff(ctx context.Context) (common.DiffResult, error)
	// Collect returns the files whose path matches any glob.
	Collect(ctx context.Context, globs []string) ([]common.SandboxArtifact, error)
	// Close releases the workspace.
	Close(ctx context.Context) error
}
