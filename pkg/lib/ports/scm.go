package ports

import (
	"context"
	"net/http"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Scm reads and writes the source-control host (Bitbucket, GitHub, GitLab or a
// local folder). Writes are idempotent by marker or by name.
type Scm interface {
	// ListFiles lists the entries under path at ref.
	ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error)
	// GetFile returns the content of path at ref. A missing file returns ErrNotFound.
	GetFile(ctx context.Context, ref, path string) ([]byte, error)
	// Blame attributes each line of path at ref to a commit.
	Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error)
	// Diff returns the patch and changed paths between base and head.
	Diff(ctx context.Context, base, head string) (common.DiffResult, error)
	// ListPRs lists open pull requests.
	ListPRs(ctx context.Context) ([]common.PullRequest, error)
	// GetPR reads one pull request. An unknown id returns ErrNotFound.
	GetPR(ctx context.Context, id string) (common.PullRequest, error)
	// UpsertPRComment writes body as the pull request comment tagged marker and
	// returns its id. The same marker updates the comment instead of adding one.
	UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error)
	// SetStatus publishes a commit status. state is pending, success, failure or error.
	SetStatus(ctx context.Context, sha, name, state, url, desc string) error
	// CreateBranch creates branch name from fromRef. An existing branch is left as is.
	CreateBranch(ctx context.Context, name, fromRef string) error
	// OpenPR opens a pull request from head into base, or returns the open one for the same pair.
	OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error)
	// Search searches file content in the default branch.
	Search(ctx context.Context, query string) ([]common.RepoFile, error)
	// WebhookVerify checks the signature of an incoming delivery and decodes it.
	// An unsigned or wrongly signed request returns an error.
	WebhookVerify(ctx context.Context, r *http.Request) (common.ScmEvent, error)
	// Probe checks authentication with a minimal read.
	Probe(ctx context.Context) (common.ConnectorProbe, error)
}
