package ports

import (
	"context"
	"io"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Tracker reads and writes the issue tracker (Jira Cloud, Jira DC, Jira Rovo,
// or the logging no-op). Every write is idempotent so a retried stage never
// duplicates a comment, attachment or subtask. Standard field keys for
// CreateIssue, CreateSubtask and SetFields are summary, description (markdown),
// labels ([]string) and forgeTaskId (string).
type Tracker interface {
	// GetIssue reads one issue. An unknown key returns ErrNotFound.
	GetIssue(ctx context.Context, key string) (common.RawIssue, error)
	// UpsertComment writes body as the comment tagged with marker and returns its
	// id. A second call with the same marker updates that comment; it never adds one.
	UpsertComment(ctx context.Context, key, marker, body string) (string, error)
	// UpdateDescription replaces the issue description with markdown.
	UpdateDescription(ctx context.Context, key, markdown string) error
	// SetLabels adds and removes labels; labels not named are untouched.
	SetLabels(ctx context.Context, key string, add, remove []string) error
	// SetFields sets custom or standard fields by key.
	SetFields(ctx context.Context, key string, fields map[string]any) error
	// Transition moves the issue through the workflow transition called name.
	Transition(ctx context.Context, key, name string) error
	// AddAttachment attaches the bytes of r as name. A second call with the same
	// name replaces the attachment.
	AddAttachment(ctx context.Context, key, name string, r io.Reader) error
	// CreateSubtask creates a subtask of parent and returns its key. It is
	// idempotent by fields["forgeTaskId"]: the same id under the same parent
	// returns the existing key.
	CreateSubtask(ctx context.Context, parent string, fields map[string]any) (string, error)
	// CreateIssue creates an issue and returns its key.
	CreateIssue(ctx context.Context, fields map[string]any) (string, error)
	// ListComments returns the comments created after since, oldest first. The
	// zero time returns every comment.
	ListComments(ctx context.Context, key string, since time.Time) ([]common.IssueComment, error)
	// Search runs a tracker query (JQL or free text) and returns matching issues.
	Search(ctx context.Context, query string) ([]common.RawIssue, error)
	// Probe checks authentication with a minimal read.
	Probe(ctx context.Context) (common.ConnectorProbe, error)
}
