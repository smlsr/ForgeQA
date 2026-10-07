package learn

import (
	"context"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Kind is what a proposal is about.
type Kind string

// Declared proposal kinds (qa_strategy_proposals.kind).
const (
	KindGap              Kind = "gap"
	KindRepeatedVerifier Kind = "repeated_verifier"
	KindPattern          Kind = "pattern"
	KindFailurePattern   Kind = "failure_pattern"
	KindHuman            Kind = "human"
)

// Status is where a proposal is in review.
type Status string

// Declared proposal statuses (qa_strategy_proposals.status).
const (
	StatusProposed         Status = "proposed"
	StatusInReview         Status = "in_review"
	StatusApproved         Status = "approved"
	StatusRejected         Status = "rejected"
	StatusChangesRequested Status = "changes_requested"
)

// Open reports whether the proposal still waits for a person.
func (s Status) Open() bool {
	return s == StatusProposed || s == StatusInReview || s == StatusChangesRequested
}

// Evidence is one observation a proposal rests on. The excerpt is redacted and
// clipped; it never holds a prompt, a completion or artifact bytes.
type Evidence struct {
	RunID   string `json:"runId,omitempty"`
	CaseID  string `json:"caseId,omitempty"`
	Excerpt string `json:"excerpt,omitempty"`
}

func (e Evidence) key() string { return e.RunID + "\x00" + e.CaseID }

// MemorySuggestion is a MEMORY entry an approval confirms.
type MemorySuggestion struct {
	Section common.MemorySection `json:"section"`
	Body    string               `json:"body"`
}

// TemplatePatch is a change to a template of an existing skill. Content is the
// structure the authored templates share, with literals replaced by
// placeholders; Path is where the project-scoped copy lives under skills/.
type TemplatePatch struct {
	SkillKey string `json:"skillKey"`
	Path     string `json:"path"`
	Content  string `json:"content"`
}

// Draft is what an approval would apply. Exactly the fields the kind needs are
// set. It is the JSONB of qa_strategy_proposals.draft.
type Draft struct {
	Signature         string               `json:"signature,omitempty"`
	Summary           string               `json:"summary,omitempty"`
	SkillKey          string               `json:"skillKey,omitempty"`
	SkillFolderZipKey string               `json:"skillFolderZipKey,omitempty"`
	StrategyBody      *common.StrategyBody `json:"strategyBody,omitempty"`
	EnableSkill       string               `json:"enableSkill,omitempty"`
	TemplatePatch     *TemplatePatch       `json:"templatePatch,omitempty"`
	Memory            []MemorySuggestion   `json:"memory,omitempty"`
	Note              string               `json:"note,omitempty"`
	Outline           string               `json:"outline,omitempty"`
	NeededKinds       []common.TestKind    `json:"neededKinds,omitempty"`
	Impact            map[string]float64   `json:"impact,omitempty"`
	// Applied lists the decision steps already carried out, so a repeated
	// decision skips them.
	Applied []string `json:"applied,omitempty"`
}

// Proposal is a row of qa_strategy_proposals.
type Proposal struct {
	ID            string
	ProjectID     string
	Kind          Kind
	Evidence      []Evidence
	Draft         Draft
	Status        Status
	Reviewer      string
	ReviewComment string
	DecidedAt     *time.Time
	CreatedAt     time.Time
}

// VerifierSighting is one custom verifier a run used. Files holds the text
// files of the verifier folder by relative path (README.md, the entry file);
// Fixture is the fixture the run tested.
type VerifierSighting struct {
	ProjectID string
	RunID     string
	CaseID    string
	Fixture   string
	Language  string
	Entry     string
	Manifest  common.VerifierManifest
	Files     map[string]string
}

// Authored is one template an authoring step wrote for a skill.
type Authored struct {
	ProjectID string
	RunID     string
	CaseID    string
	SkillKey  string
	Path      string
	Template  string
}

// FailureObs is one classified failure with its normalised message signature.
type FailureObs struct {
	ProjectID      string
	RunID          string
	CaseID         string
	SkillKey       string
	Classification common.Classification
	Signature      string
	Excerpt        string
}

// SkillStats counts how an installed skill performed across runs.
type SkillStats struct {
	Runs  int
	Green int
	Flaky int
}

// FlakeRate is the share of runs that were flaky.
func (s SkillStats) FlakeRate() float64 {
	if s.Runs == 0 {
		return 0
	}
	return float64(s.Flaky) / float64(s.Runs)
}

// Store persists proposals and the observations the detectors read. DBStore
// (qa_strategy_proposals) belongs to the API ticket A-016; MemStore serves
// tests and processes with no database. Every Add* and RecordSkillRun is
// idempotent for the same natural key, so a repeated hook never double counts.
type Store interface {
	Create(ctx context.Context, p Proposal) error
	// Get returns ErrNotFound (ports) for an unknown id.
	Get(ctx context.Context, id string) (Proposal, error)
	Save(ctx context.Context, p Proposal) error
	// List returns the project's proposals oldest first, limited to statuses when given.
	List(ctx context.Context, projectID string, statuses ...Status) ([]Proposal, error)

	AddVerifier(ctx context.Context, v VerifierSighting) error
	Verifiers(ctx context.Context, projectID string) ([]VerifierSighting, error)
	AddAuthored(ctx context.Context, a Authored) error
	Authored(ctx context.Context, projectID string) ([]Authored, error)
	AddFailure(ctx context.Context, f FailureObs) error
	Failures(ctx context.Context, projectID string) ([]FailureObs, error)

	RecordSkillRun(ctx context.Context, projectID, runID, skillKey string, green, flaky bool) error
	SkillStats(ctx context.Context, projectID, skillKey string) (SkillStats, error)
	ResetSkillStats(ctx context.Context, projectID, skillKey string) error
}

// OriginLearned is the qa_project_skills.origin of a skill the learner proposed.
const OriginLearned = "learned"

// InstalledSkill is a skill a project has installed.
type InstalledSkill struct {
	Key      string
	Version  string
	Maturity common.Maturity
	Enabled  bool
	Origin   string
	Learning *common.SkillLearning
}

// Registry is the skills registry (A-005): install a draft as an experimental
// project skill and change a project skill's maturity or enabled flag.
type Registry interface {
	// InstallExperimental unpacks the zip at zipKey as a project-scoped skill with
	// maturity experimental, origin learned, and returns it.
	InstallExperimental(ctx context.Context, projectID, zipKey string) (InstalledSkill, error)
	Installed(ctx context.Context, projectID string) ([]InstalledSkill, error)
	SetMaturity(ctx context.Context, projectID, skillKey string, m common.Maturity) error
	SetEnabled(ctx context.Context, projectID, skillKey string, enabled bool) error
}

// Catalog lists the platform skills that can prove a test kind, enabled or not.
type Catalog interface {
	ForKind(ctx context.Context, kind common.TestKind) ([]common.SkillManifest, error)
}

// Strategies writes a project configuration revision of kind strategy.
type Strategies interface {
	ApplyStrategy(ctx context.Context, projectID string, body common.StrategyBody, actor string) error
}

// TemplatePatcher opens the pull request that adds a project-scoped copy of a
// patched template under skills/. It returns a reference to the request.
type TemplatePatcher interface {
	OpenTemplatePatch(ctx context.Context, projectID string, patch TemplatePatch, actor string) (string, error)
}
