package skills

import (
	"encoding/json"
	"errors"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Origins of a catalog row.
const (
	OriginBundled  = "bundled"
	OriginImported = "imported"
	OriginLearned  = "learned"
)

// Self-test statuses of qa_skill_selftests.
const (
	StatusRunning = "running"
	StatusOK      = "ok"
	StatusFailed  = "failed"
	StatusError   = "error"
)

// Action values of the com.forgeqa.skill.changed event.
const (
	ActionEnable    = "enable"
	ActionDisable   = "disable"
	ActionPin       = "pin"
	ActionImport    = "import"
	ActionDeprecate = "deprecate"
	ActionMaturity  = "maturity"
	ActionDelete    = "delete"
)

// VoiceSkillKey is the skill that gates every voice route. It is never part of
// a base pack.
const VoiceSkillKey = "twoway-voice-e2e"

// Codes of the error bodies this package adds to the httpx set.
const (
	CodeSkillDisabled  = "skill_disabled"
	CodeReferenced     = "referenced"
	CodeBundled        = "bundled"
	CodeDuplicate      = "duplicate"
	CodeUnknownVersion = "unknown_version"
)

// DefaultBasePack is the base pack of FORGEQA/spec/SKILLS.md: the skills a new
// project starts with. twoway-voice-e2e is never in it.
var DefaultBasePack = []string{
	"gotest-unit", "vitest-unit", "pytest-unit", "playwright-ui", "playwright-api",
	"openapi-schemathesis", "spectral-oasdiff", "k6-perf", "axe-a11y",
	"observability-logs-metrics", "synthetic-data", "custom-verifier", "manual",
}

var (
	// ErrDuplicate is returned by Store.InsertSkill when the key exists.
	ErrDuplicate = errors.New("skills: duplicate skill key")
	// ErrNotFound is returned by a Store write that names a missing row.
	ErrNotFound = errors.New("skills: not found")
)

// CatalogEntry is one qa_skills row.
type CatalogEntry struct {
	Key          string               `json:"key"`
	Version      string               `json:"version"`
	Maturity     string               `json:"maturity"`
	Title        string               `json:"title"`
	Proves       []common.TestKind    `json:"proves"`
	Origin       string               `json:"origin"`
	SourceDigest string               `json:"sourceDigest,omitempty"`
	CostClass    common.CostClass     `json:"costClass,omitempty"`
	ProjectID    string               `json:"-"`
	Manifest     common.SkillManifest `json:"-"`
}

// Pin is one qa_project_skills row.
type Pin struct {
	ProjectID    string
	Key          string
	Version      string
	Enabled      bool
	Origin       string
	SourceDigest string
}

// ProjectSkill is one item of GET /v1/skills and the PATCH response.
type ProjectSkill struct {
	SkillKey   string `json:"skillKey"`
	Version    string `json:"version"`
	Enabled    bool   `json:"enabled"`
	Origin     string `json:"origin"`
	Maturity   string `json:"maturity"`
	Title      string `json:"title"`
	ApprovalID string `json:"approvalId,omitempty"`
}

// Refs counts what still references a skill.
type Refs struct {
	RunCases      int `json:"runCases,omitempty"`
	TestAssets    int `json:"testAssets,omitempty"`
	ProjectSkills int `json:"projectSkills,omitempty"`
}

// Total is the sum of the three counts.
func (r Refs) Total() int { return r.RunCases + r.TestAssets + r.ProjectSkills }

// Selftest is one qa_skill_selftests row.
type Selftest struct {
	ID        string          `json:"id"`
	ProjectID string          `json:"-"`
	SkillKey  string          `json:"skillKey"`
	Version   string          `json:"version"`
	Status    string          `json:"status"`
	Output    json.RawMessage `json:"output,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
}

func entryFromManifest(m common.SkillManifest, origin, digest, projectID string) CatalogEntry {
	return CatalogEntry{
		Key: m.Key, Version: m.Version, Maturity: string(m.Maturity), Title: m.Title, Proves: m.Proves,
		Origin: origin, SourceDigest: digest, CostClass: m.Applicability.CostClass, ProjectID: projectID, Manifest: m,
	}
}

func projectSkill(e CatalogEntry, p Pin) ProjectSkill {
	return ProjectSkill{SkillKey: e.Key, Version: p.Version, Enabled: p.Enabled, Origin: p.Origin, Maturity: e.Maturity, Title: e.Title}
}
