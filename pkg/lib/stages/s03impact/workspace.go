package s03impact

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/code"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
)

// Workspace is the repository under test as S03 sees it.
type Workspace struct {
	// Head is the tree at the commit under test.
	Head fs.FS
	// Dir is the host directory of Head, when there is one. It lets the stage
	// run ripgrep; without it the stage searches Head in Go.
	Dir string
	// Commit is the sha of Head. It keys the symbol index cache.
	Commit string
	// DiffAvailable is false for a run with no branch, commit or pull request.
	DiffAvailable bool
	// Patch is the unified diff base...head. Empty when DiffAvailable is false.
	Patch string
	// Files lists the changed paths, rename-aware, when Patch carries none (an
	// SCM that returns only names).
	Files []common.ChangedFile
	// BaseFile reads a file at the merge base. Nil when there is no diff.
	BaseFile func(path string) ([]byte, bool)
}

// Source opens the workspace of a run.
type Source interface {
	Open(ctx context.Context, rc *pipeline.RunContext) (Workspace, error)
}

// SourceFunc adapts a function to [Source].
type SourceFunc func(ctx context.Context, rc *pipeline.RunContext) (Workspace, error)

// Open implements Source.
func (f SourceFunc) Open(ctx context.Context, rc *pipeline.RunContext) (Workspace, error) {
	return f(ctx, rc)
}

// GitSource reads a checkout on the host. The worker (or the sandbox) has
// already cloned the repository and checked out the ref under test in Dir.
type GitSource struct {
	// Dir is the checkout.
	Dir string
	// BaseRef is what the diff starts from. Empty means origin/HEAD, then main.
	BaseRef string
	// Runner runs git. Nil means the host.
	Runner code.Runner
}

// Open implements Source. A run without a branch, commit or pull request has no
// diff: the workspace is the head tree alone.
func (g GitSource) Open(ctx context.Context, rc *pipeline.RunContext) (Workspace, error) {
	ws := Workspace{Head: os.DirFS(g.Dir), Dir: g.Dir}
	if sha, err := g.git(ctx, "rev-parse", "HEAD"); err == nil {
		ws.Commit = strings.TrimSpace(sha)
	}
	ref := rc.Run.Ref
	if ref == nil || (ref.Branch == "" && ref.Commit == "" && ref.PRURL == "" && ref.PRID == "") {
		return ws, nil
	}
	base := g.baseRef(ctx)
	head := "HEAD"
	mergeBase, err := g.git(ctx, "merge-base", base, head)
	if err != nil {
		return ws, fmt.Errorf("s03impact: merge-base %s %s: %w", base, head, err)
	}
	mergeBase = strings.TrimSpace(mergeBase)
	patch, err := g.git(ctx, "diff", "--no-color", "--no-ext-diff", "-M", "--unified=0", mergeBase, head)
	if err != nil {
		return ws, fmt.Errorf("s03impact: git diff: %w", err)
	}
	ws.DiffAvailable, ws.Patch = true, patch
	ws.BaseFile = func(p string) ([]byte, bool) {
		out, err := g.git(ctx, "show", mergeBase+":"+p)
		return []byte(out), err == nil
	}
	return ws, nil
}

func (g GitSource) runner() code.Runner {
	if g.Runner != nil {
		return g.Runner
	}
	return code.ExecRunner{}
}

func (g GitSource) git(ctx context.Context, args ...string) (string, error) {
	out, exit, err := g.runner().Run(ctx, g.Dir, append([]string{"git"}, args...))
	if err != nil {
		return "", err
	}
	if exit != 0 {
		return "", fmt.Errorf("git %s exited %d", args[0], exit)
	}
	return string(out), nil
}

func (g GitSource) baseRef(ctx context.Context) string {
	if g.BaseRef != "" {
		return g.BaseRef
	}
	if out, err := g.git(ctx, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil && strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out)
	}
	return "main"
}
