package library

import (
	"context"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Defaults of the thresholds the project configuration may override
// (library.autoApproveAfterPasses and library.retireAfterFails).
const (
	DefaultAutoApproveAfterPasses = 2
	DefaultRetireAfterFails       = 3
)

const (
	// EmbedModel is the logical model that embeds asset and query text.
	EmbedModel = "qa-embed"
	// SystemActor is the actor of every automatic approval and retirement.
	SystemActor = "system"
	// ExcerptBytes is how much of a text asset feeds its search document.
	ExcerptBytes = 2048

	defaultSearchLimit = 20
	defaultReuseLimit  = 10
)

// Audit actions written by Approve, Retire and Reinstate.
const (
	AuditApprove   = "library.asset.approve"
	AuditRetire    = "library.asset.retire"
	AuditReinstate = "library.asset.reinstate"
)

// Run is the run an asset was authored in.
type Run struct {
	ProjectID string
	RunID     string
	TicketRef string
	StepsRev  int
}

// Asset is what a caller registers. Content or ObjectKey must be set; when
// both are, Content is fingerprinted and ObjectKey is kept as the location.
type Asset struct {
	Kind     common.AssetKind
	SkillKey string
	Path     string
	Name     string
	// Content is the file body. Text kinds are normalized before hashing;
	// binary content (WAV, anything with a NUL byte or invalid UTF-8) is
	// hashed as it is.
	Content []byte
	// ObjectKey names an object-store object that holds the body. It is read
	// only when Content is empty.
	ObjectKey string
	// Origin defaults to run.
	Origin common.AssetOrigin
	// ACIDs are the acceptance criteria the asset proves (provenance.acIds).
	ACIDs []string
	// ACTexts are the texts of those criteria. They feed search and are not
	// part of the provenance the API returns.
	ACTexts []string
}

// Registration is the outcome of Register.
type Registration struct {
	Asset common.TestAsset
	// Version is the current version number of the asset.
	Version int
	// Created is true when the asset did not exist.
	Created bool
	// Changed is true when the call stored a new version (including the first).
	Changed bool
	// Supersedes is the id of the version row the new version replaced.
	Supersedes string
}

// Change is the outcome of RecordResult.
type Change struct {
	Asset common.TestAsset
	// Approved is true when this result approved the asset.
	Approved bool
	// Retired is true when this result retired the asset.
	Retired bool
	// Proposal is the known_flakes memory proposal a retirement made, if any.
	Proposal *common.MemoryEntry
}

// Query narrows Search and ForReuse. Empty fields do not filter.
type Query struct {
	// ACText is the acceptance-criterion text to rank by.
	ACText string
	// Areas are area slugs; an asset matches when its path starts with the
	// slug or holds it as a path segment.
	Areas    []string
	SkillKey string
	Kinds    []common.AssetKind
	// Status filters on approval. Empty means candidate and approved; retired
	// assets are listed only when asked for.
	Status common.AssetApproval
	// Limit caps the result; 0 takes the default (20 for Search, 10 for ForReuse).
	Limit int
}

// Match is one ranked asset.
type Match struct {
	Asset common.TestAsset
	// Score is the similarity in [0,1] (negative cosines count as 0).
	Score float64
	// MatchedOn names where the query overlaps the asset: name, path,
	// provenance.acText or content; semantic when only the embedding links them.
	MatchedOn []string
	// Method is embedding or trigram.
	Method string
	// Candidate is true when the asset is not approved yet; S05 flags it.
	Candidate bool
}

// Streak is the run of results behind the current approval state. It is
// engine state, kept next to the stats.
type Streak struct {
	// CleanPasses counts passes in a row that were not flaky.
	CleanPasses int
	// Fails counts failures in a row.
	Fails int
	// FlakyFail is true when any failure of the current run of failures was
	// classified flaky.
	FlakyFail bool
}

// Record is one library row as the engine reads and writes it.
type Record struct {
	Asset   common.TestAsset
	Version int
	Streak  Streak
	// ACTexts and Excerpt are the search document (name, criteria, first
	// ExcerptBytes of text content).
	ACTexts []string
	Excerpt string
}

// Version is one qa_test_asset_versions row.
type Version struct {
	ID          string
	AssetID     string
	Version     int
	Fingerprint string
	// Supersedes is the id of the version row this one replaced.
	Supersedes string
	CreatedAt  time.Time
}

// Store persists records (qa_test_assets) and their versions
// (qa_test_asset_versions). Save writes the row and the version in one
// transaction. Every method is scoped by the caller's tenant.
type Store interface {
	// Find returns the asset with this identity; ok is false when there is none.
	Find(ctx context.Context, projectID, path, name string) (rec Record, ok bool, err error)
	// Get returns the asset or an error wrapping ports.ErrNotFound.
	Get(ctx context.Context, assetID string) (Record, error)
	// List returns every asset of the project, oldest first.
	List(ctx context.Context, projectID string) ([]Record, error)
	// Save upserts rec and, when v is not nil, inserts the version.
	Save(ctx context.Context, rec Record, v *Version) error
	// Versions returns the versions of an asset, oldest first.
	Versions(ctx context.Context, assetID string) ([]Version, error)
}

// AuditEntry is one qa_audit row the engine asks for.
type AuditEntry struct {
	ProjectID string
	Actor     string
	Action    string
	Payload   map[string]any
}

// Auditor writes qa_audit rows.
type Auditor interface {
	Audit(ctx context.Context, e AuditEntry) error
}
