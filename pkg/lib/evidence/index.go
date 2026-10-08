package evidence

import (
	"context"
	"time"
)

// Artifact is one row of qa_artifacts, with the project of its run.
type Artifact struct {
	// ID is the artifact id (ULID).
	ID string
	// RunID is the run that produced it.
	RunID string
	// ProjectID is the project of the run.
	ProjectID string
	// Kind is junit, coverage, log, trace, video, har, report, manual and so on.
	Kind string
	// Key is the object key.
	Key string
	// SHA256 is the lower-case hex digest of the object.
	SHA256 string
	// Bytes is the object size.
	Bytes int64
	// CreatedAt is when the row was first written; the Sweeper ages it.
	CreatedAt time.Time
}

// Index is the evidence index and the lookups around it. Every method runs
// under the tenant of the caller: DBIndex scopes it with row level security,
// from the claims on ctx or, for worker code, from the project id.
type Index interface {
	// Tenant returns the tenant that owns the project, for the key scheme.
	// An unknown project is ports.ErrNotFound.
	Tenant(ctx context.Context, projectID string) (string, error)
	// Insert records a. A row for the same run and object key is updated
	// instead, and the stored row (with its original id and creation time) is
	// returned.
	Insert(ctx context.Context, a Artifact) (Artifact, error)
	// Get returns one artifact, or ports.ErrNotFound when it does not exist or
	// belongs to another tenant.
	Get(ctx context.Context, id string) (Artifact, error)
	// RunProject returns the project of a run, or ports.ErrNotFound.
	RunProject(ctx context.Context, runID string) (string, error)
	// ByRun lists the artifacts of a run by id, optionally of one kind.
	ByRun(ctx context.Context, runID, kind string) ([]Artifact, error)
	// Expired lists up to limit artifacts of a project created before the
	// cutoff, with id above afterID, in id order, leaving out those an approved
	// library asset or an accepted manual review still references.
	Expired(ctx context.Context, projectID string, before time.Time, afterID string, limit int) ([]Artifact, error)
	// ProjectTTLDays returns the project's evidence.ttlDays override. ok is
	// false when the project sets none.
	ProjectTTLDays(ctx context.Context, projectID string) (days int, ok bool, err error)
	// Delete removes the row of an artifact. A missing row is not an error.
	Delete(ctx context.Context, a Artifact) error
}
