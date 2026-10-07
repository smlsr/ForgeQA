// Package skills holds the HTTP handlers of the skills API of qa-api: the
// platform catalog, the per-project pins, import, self-test, manifest and
// delete. Skill logic (loading, validating, running) lives in pkg/lib/skills;
// this package only translates HTTP to those calls.
package skills

import (
	"errors"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Origins of a catalog row, as stored in qa_skills.origin.
const (
	OriginBundled  = "bundled"
	OriginImported = "imported"
	OriginLearned  = "learned"
)

// Self-test row states, as stored in qa_skill_selftests.status.
const (
	SelfTestRunning = "running"
	SelfTestOK      = "ok"
	SelfTestFailed  = "failed"
	SelfTestError   = "error"
)

// TwowayKey is the skill whose absence hides voice everywhere.
const TwowayKey = "twoway-voice-e2e"

// Actions carried by com.forgeqa.skill.changed.
const (
	ActionEnable    = "enable"
	ActionDisable   = "disable"
	ActionPin       = "pin"
	ActionImport    = "import"
	ActionDeprecate = "deprecate"
	ActionDelete    = "delete"
)

// Errors a Store returns. The handlers map them to HTTP statuses.
var (
	// ErrDuplicate means the catalog already holds the key and version, or the
	// same source digest under the key.
	ErrDuplicate = errors.New("skills: duplicate catalog row")
	// ErrNotFound means the skill, version or row does not exist.
	ErrNotFound = errors.New("skills: not found")
)

// CatalogEntry is one qa_skills row with the text of its manifest files.
type CatalogEntry struct {
	// Key is qa_skills.skill_key.
	Key string `json:"key"`
	// Version is the semantic version of this row.
	Version string `json:"version"`
	// Maturity is the lifecycle state.
	Maturity common.Maturity `json:"maturity"`
	// Title is the short title.
	Title string `json:"title"`
	// Proves lists the test kinds the skill proves.
	Proves []common.TestKind `json:"proves"`
	// Origin is bundled, imported or learned.
	Origin string `json:"origin"`
	// SourceDigest is the sha256 of the skill folder.
	SourceDigest string `json:"sourceDigest,omitempty"`

	// ProjectID is the owning project of an imported row; empty is the platform catalog.
	ProjectID string `json:"-"`
	// Manifest is the parsed skill.yaml.
	Manifest common.SkillManifest `json:"-"`
	// SkillYAML is the text of skill.yaml.
	SkillYAML string `json:"-"`
	// SkillMD is the text of SKILL.md.
	SkillMD string `json:"-"`
}

// Pin is one qa_project_skills row.
type Pin struct {
	// Key is the skill key.
	Key string
	// Version is the pinned version.
	Version string
	// Enabled says whether the project may use the skill.
	Enabled bool
	// Origin is the origin of the pinned catalog row.
	Origin string
	// SourceDigest is the digest of the pinned catalog row.
	SourceDigest string
}

// Refs counts what still references a skill.
type Refs struct {
	// RunCases counts qa_run_cases rows with the skill key.
	RunCases int `json:"runCases,omitempty"`
	// TestAssets counts qa_test_assets rows with the skill key.
	TestAssets int `json:"testAssets,omitempty"`
	// ProjectSkills counts qa_project_skills rows with the skill key.
	ProjectSkills int `json:"projectSkills,omitempty"`
}

// Total is the sum of every count.
func (r Refs) Total() int { return r.RunCases + r.TestAssets + r.ProjectSkills }

// SelfTest is one qa_skill_selftests row.
type SelfTest struct {
	// ID is the row id.
	ID string `json:"id"`
	// ProjectID is the project that started the run.
	ProjectID string `json:"-"`
	// SkillKey is the skill under test.
	SkillKey string `json:"skillKey"`
	// Version is the version that ran.
	Version string `json:"version"`
	// Status is running, ok, failed or error.
	Status string `json:"status"`
	// Output is the suite result, or the error text for status error.
	Output *common.SuiteResult `json:"output,omitempty"`
	// Error is why a run ended in error. It never holds secrets.
	Error string `json:"error,omitempty"`
	// CreatedAt is when the run was accepted.
	CreatedAt time.Time `json:"createdAt"`
}

// ProjectSkill is one item of GET /v1/skills and the PATCH response.
type ProjectSkill struct {
	// SkillKey is the skill key.
	SkillKey string `json:"skillKey"`
	// Version is the pinned version.
	Version string `json:"version"`
	// Enabled says whether the project may use the skill.
	Enabled bool `json:"enabled"`
	// Origin is bundled, imported or learned.
	Origin string `json:"origin"`
	// Maturity is the maturity of the pinned row.
	Maturity common.Maturity `json:"maturity,omitempty"`
	// Title is the short title.
	Title string `json:"title,omitempty"`
	// ApprovalID is set when enabling opened a costly_skill approval.
	ApprovalID string `json:"approvalId,omitempty"`
}
