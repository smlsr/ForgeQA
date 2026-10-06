package sandbox

import "context"

// rawExec is one command handed to a backend. Cwd is relative to the workspace
// root; Env is added to the backend's own environment.
type rawExec struct {
	Argv  []string
	Cwd   string
	Env   map[string]string
	Stdin []byte
}

// rawResult is what a backend saw: the command's exit code and its capped output.
type rawResult struct {
	ExitCode int
	Stdout   []byte
	Stderr   []byte
}

// backend is the part that differs between docker and host mode. Everything
// else (policy, scope, git, artifacts, ledger) lives in Session.
type backend interface {
	// run executes e in the workspace and returns when the command ends or ctx
	// is done. A non-zero exit code is a result, not an error.
	run(ctx context.Context, e rawExec) (rawResult, error)
	// realpaths returns, for each path (workspace-relative or absolute), its
	// symlink-resolved location relative to the workspace root. A path that
	// leaves the workspace comes back starting with "../".
	realpaths(ctx context.Context, paths []string) ([]string, error)
	// env is the environment every command starts with.
	env() map[string]string
	// scratchDir is a writable directory outside the workspace.
	scratchDir() string
	// secretDir is a directory outside the workspace for 0600 secret files.
	secretDir() string
	// close releases every resource. It must be safe to call after a failed start.
	close(ctx context.Context) error
}
