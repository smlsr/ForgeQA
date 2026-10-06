package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Git runs git against a working directory dir. Credentials never appear in
// urls, arguments or logs: the implementation injects a short-lived token.
type Git interface {
	// Clone clones url into dir and checks out ref.
	Clone(ctx context.Context, url, dir, ref string) error
	// Fetch fetches every remote of the repository in dir.
	Fetch(ctx context.Context, dir string) error
	// Checkout switches the working tree in dir to ref.
	Checkout(ctx context.Context, dir, ref string) error
	// CreateBranch creates branch name at HEAD and switches to it.
	CreateBranch(ctx context.Context, dir, name string) error
	// Add stages paths.
	Add(ctx context.Context, dir string, paths ...string) error
	// Commit commits the staged changes with message and trailers and returns the
	// new sha. Nothing staged returns ErrNothingToCommit.
	Commit(ctx context.Context, dir, message string, trailers map[string]string) (string, error)
	// Push pushes branch to remote.
	Push(ctx context.Context, dir, remote, branch string) error
	// Diff returns the patch and changed paths between base and head.
	Diff(ctx context.Context, dir, base, head string) (common.DiffResult, error)
	// HeadSha returns the sha of HEAD.
	HeadSha(ctx context.Context, dir string) (string, error)
	// IsSelfCommit reports whether sha was authored by FORGE-QA itself, which is
	// the case when it carries the Forge-QA-Pass trailer.
	IsSelfCommit(ctx context.Context, dir, sha string) (bool, error)
}
