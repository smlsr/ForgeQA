package learn

import (
	"context"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
)

// Kind says which signal produced a proposal (qa_strategy_proposals.kind).
type Kind string

// Declared proposal kinds.
const (
	KindGap              Kind = "gap"
	KindRepeatedVerifier Kind = "repeated_verifier"
	KindPattern          Kind = "pattern"
	KindFailurePattern   Kind = "failure_pattern"
	KindHuman            Kind = "human"
)

// Status is the review state of a proposal (qa_strategy_proposals.status).
type Status string

// Declared proposal states.
const (
	StatusProposed         Status = "proposed"
	StatusInReview         Status = "in_review"
	StatusApproved         Status = "approved"
	StatusRejected         Status = "rejected"
	StatusChangesRequested Status = "changes_requested"
)

// Open reports whether a person still has to decide.
func (s Status) Open() bool {
	return s == StatusProposed || s == StatusInReview || s == StatusChangesRequested
}

// Evidence points at one place in one run that supports a proposal.
type Evidence struct {
	RunID   string `json:"runId"`
	CaseID  string `json:"caseId,omitempty"`
	Excerpt string `json:"excerpt"`
}

// TemplatePatch changes one template of a skill. Content is the whole file
// after the change; Diff shows the change that authors kept making.
type TemplatePatch struct {
	SkillKey string `json:"skillKey"`
	Path     string `json:"path"`
	Diff     string `json:"diff,omitempty"`
	Content  string `json:"content"`
}

// MemoryDraft is a MEMORY entry a proposal would add.
type MemoryDraft struct {
	Section common.MemorySection `json:"section"`
	Body    string               `json:"body"`
}

// Draft is the proposed change. The JSON is qa_strategy_proposals.draft; the
// documented keys are skillZipKey, strategyBody and templatePatch, the others
// carry what the three need to be applied and reviewed.
type Draft struct {
	// Signature identifies the fact the proposal is about; one open proposal exists per kind and signature.
	Signature string `json:"signature,omitempty"`
	Summary   string `json:"summary,omitempty"`
	// SkillKey is the key of the skill the draft creates or changes.
	SkillKey      string               `json:"skillKey,omitempty"`
	SkillZipKey   string               `json:"skillZipKey,omitempty"`
	StrategyBody  *common.StrategyBody `json:"strategyBody,omitempty"`
	EnableSkill   string               `json:"enableSkill,omitempty"`
	TemplatePatch *TemplatePatch       `json:"templatePatch,omitempty"`
	Memory        *MemoryDraft         `json:"memory,omitempty"`
	StrategyNote  string               `json:"strategyNote,omitempty"`
	SkillOutline  string               `json:"skillOutline,omitempty"`
	// Facts are the numbers the reviewer weighs: needed kinds, impact facts, counts.
	Facts map[string]string `json:"facts,omitempty"`
}

// Proposal is one qa_strategy_proposals row.
type Proposal struct {
	ID            string     `json:"id"`
	ProjectID     string     `json:"projectId"`
	Kind          Kind       `json:"kind"`
	Evidence      []Evidence `json:"evidence"`
	Draft         Draft      `json:"draft"`
	Status        Status     `json:"status"`
	Reviewer      string     `json:"reviewer,omitempty"`
	ReviewComment string     `json:"reviewComment,omitempty"`
	DecidedAt     *time.Time `json:"decidedAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
}

func (p Proposal) clone() Proposal {
	p.Evidence = append([]Evidence(nil), p.Evidence...)
	if p.DecidedAt != nil {
		t := *p.DecidedAt
		p.DecidedAt = &t
	}
	if p.Draft.Facts != nil {
		f := make(map[string]string, len(p.Draft.Facts))
		for k, v := range p.Draft.Facts {
			f[k] = v
		}
		p.Draft.Facts = f
	}
	return p
}

// Action is what a reviewer decides.
type Action string

// Declared review actions.
const (
	ActionApprove        Action = "approve"
	ActionReject         Action = "reject"
	ActionRequestChanges Action = "request_changes"
)

// Decision is a reviewer's answer to a proposal. Reject and request_changes need a Comment.
type Decision struct {
	Action  Action
	Actor   string
	Comment string
}

// Promotion records one change of a skill's maturity.
type Promotion struct {
	ProjectID string
	SkillKey  string
	From      common.Maturity
	To        common.Maturity
	// GreenRuns and FlakeRate are the numbers the decision rested on.
	GreenRuns int
	FlakeRate float64
}

// Report says what one learner call did.
type Report struct {
	// Created are the new proposals.
	Created []Proposal
	// Extended are the ids of open proposals that gained evidence.
	Extended []string
	// Promotions are the maturity changes made.
	Promotions []Promotion
}

func (r *Report) add(o Report) {
	r.Created = append(r.Created, o.Created...)
	r.Extended = append(r.Extended, o.Extended...)
	r.Promotions = append(r.Promotions, o.Promotions...)
}

// VerifierUse is one custom verifier a run authored and ran.
type VerifierUse struct {
	RunID    string
	CaseID   string
	Manifest common.VerifierManifest
	// Usage is the verifier's README or usage text.
	Usage string
	// Files are the verifier folder's source files by relative path.
	Files map[string]string
	// Fixture is the path of the fixture the case ran against.
	Fixture string
}

// AuthoringDiff is how an author changed one template of a skill in one run.
type AuthoringDiff struct {
	RunID        string
	CaseID       string
	SkillKey     string
	TemplatePath string
	// Diff is the change against the template; Content is the template after the change.
	Diff    string
	Content string
}

// FailureRecord is one failed test with the reason S10 gave.
type FailureRecord struct {
	RunID          string
	CaseID         string
	Classification common.Classification
	Message        string
}

// SkillOutcomes are the results of a skill in a project since it was installed.
type SkillOutcomes struct {
	Runs      int
	GreenRuns int
	FlakyRuns int
}

// FlakeRate is the share of runs that flaked; no runs means 0.
func (o SkillOutcomes) FlakeRate() float64 {
	if o.Runs <= 0 {
		return 0
	}
	return float64(o.FlakyRuns) / float64(o.Runs)
}

// Store persists qa_strategy_proposals.
type Store interface {
	// Save inserts the proposal, or replaces the one with the same id.
	Save(ctx context.Context, p Proposal) error
	// Get returns one proposal of the project. An unknown id, or one of another
	// project, returns ports.ErrNotFound.
	Get(ctx context.Context, projectID, id string) (Proposal, error)
	// List returns every proposal of a project, oldest first.
	List(ctx context.Context, projectID string) ([]Proposal, error)
}

// Source is the read side of run history. Its window (for example the last 90
// days) is its own business; the engine dedupes whatever it sees again.
type Source interface {
	// Projects lists the projects the nightly job covers.
	Projects(ctx context.Context) ([]string, error)
	// Catalog lists the platform's skills, enabled or not.
	Catalog(ctx context.Context) ([]common.SkillManifest, error)
	// RunGaps returns the selection gaps of a finished run.
	RunGaps(ctx context.Context, run common.Run) ([]strategies.Gap, error)
	// VerifierUses returns the custom verifiers the project's runs used.
	VerifierUses(ctx context.Context, projectID string) ([]VerifierUse, error)
	// AuthoringDiffs returns the template changes the project's runs made.
	AuthoringDiffs(ctx context.Context, projectID string) ([]AuthoringDiff, error)
	// Failures returns the failed tests of the project's runs.
	Failures(ctx context.Context, projectID string) ([]FailureRecord, error)
	// SkillOutcomes returns how a skill has done in a project.
	SkillOutcomes(ctx context.Context, projectID, skillKey string) (SkillOutcomes, error)
}

// SkillRegistry changes what a project can use. The skills catalog implements it.
type SkillRegistry interface {
	// InstallExperimental installs the skill folder zipped under zipKey in the
	// object store as an experimental, project-scoped skill and enables it.
	InstallExperimental(ctx context.Context, projectID, zipKey string) (common.SkillManifest, error)
	// Enable enables a catalog skill for the project.
	Enable(ctx context.Context, projectID, skillKey string) error
	// Experimental lists the project's experimental skills.
	Experimental(ctx context.Context, projectID string) ([]common.SkillManifest, error)
	// SetMaturity sets the maturity of the project's copy of a skill and whether it is enabled.
	SetMaturity(ctx context.Context, projectID, skillKey string, maturity common.Maturity, enabled bool) error
}

// StrategyWriter applies a strategy as a config revision of kind strategy.
type StrategyWriter interface {
	// ReviseStrategy stores body for the project and returns the revision id.
	ReviseStrategy(ctx context.Context, projectID string, body common.StrategyBody, actor string) (string, error)
}

// RepoWriter commits one file to a branch of the project's repository.
// ports.Scm has no write for file content, so the connector that owns the repository provides this.
type RepoWriter interface {
	// PutFile creates or replaces path on branch with content in one commit.
	PutFile(ctx context.Context, branch, path string, content []byte, message string) error
}
