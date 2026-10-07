package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Skill is a row of qa_skills. A skill in the platform catalog (project_id NULL) or a project skill.
type Skill struct {
	ID           string         `gorm:"column:id;primaryKey"`
	SkillKey     string         `gorm:"column:skill_key"`
	Version      string         `gorm:"column:version"`
	Maturity     string         `gorm:"column:maturity"`
	Manifest     datatypes.JSON `gorm:"column:manifest;type:jsonb"`
	SourceDigest *string        `gorm:"column:source_digest"`
	Origin       string         `gorm:"column:origin;default:bundled"`
	ProjectID    *string        `gorm:"column:project_id"`
}

// TableName returns the table the model maps to.
func (Skill) TableName() string { return "qa_skills" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *Skill) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_skills", column: "manifest", schema: "skill", doc: m.Manifest, required: true},
	)
}

// ProjectSkill is a row of qa_project_skills. A skill enabled for one project.
type ProjectSkill struct {
	ID           string  `gorm:"column:id;primaryKey"`
	ProjectID    string  `gorm:"column:project_id"`
	SkillKey     string  `gorm:"column:skill_key"`
	Version      string  `gorm:"column:version"`
	Enabled      bool    `gorm:"column:enabled"`
	Origin       string  `gorm:"column:origin"`
	SourceDigest *string `gorm:"column:source_digest"`
}

// TableName returns the table the model maps to.
func (ProjectSkill) TableName() string { return "qa_project_skills" }

// Strategy is a row of qa_strategies. A skill-selection strategy of one project.
type Strategy struct {
	ID        string         `gorm:"column:id;primaryKey"`
	ProjectID string         `gorm:"column:project_id"`
	Key       string         `gorm:"column:key"`
	Body      datatypes.JSON `gorm:"column:body;type:jsonb"`
	Status    string         `gorm:"column:status"`
}

// TableName returns the table the model maps to.
func (Strategy) TableName() string { return "qa_strategies" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *Strategy) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_strategies", column: "body", schema: "strategy", doc: m.Body, required: true},
	)
}

// StrategySelection is a row of qa_strategy_selections. Which skill was selected for one case of a run, and why.
type StrategySelection struct {
	ID           string         `gorm:"column:id;primaryKey"`
	RunID        string         `gorm:"column:run_id"`
	CaseID       string         `gorm:"column:case_id"`
	SkillKey     *string        `gorm:"column:skill_key"`
	StrategyKey  *string        `gorm:"column:strategy_key"`
	Score        *float32       `gorm:"column:score"`
	Reasons      datatypes.JSON `gorm:"column:reasons;type:jsonb;default:'[]'"`
	Alternatives datatypes.JSON `gorm:"column:alternatives;type:jsonb;default:'[]'"`
	Gap          bool           `gorm:"column:gap"`
}

// TableName returns the table the model maps to.
func (StrategySelection) TableName() string { return "qa_strategy_selections" }

// StrategyProposal is a row of qa_strategy_proposals. A learning proposal awaiting review.
type StrategyProposal struct {
	ID            string         `gorm:"column:id;primaryKey"`
	ProjectID     string         `gorm:"column:project_id"`
	Kind          string         `gorm:"column:kind"`
	Evidence      datatypes.JSON `gorm:"column:evidence;type:jsonb;default:'[]'"`
	Draft         datatypes.JSON `gorm:"column:draft;type:jsonb"`
	Status        string         `gorm:"column:status"`
	Reviewer      *string        `gorm:"column:reviewer"`
	ReviewComment *string        `gorm:"column:review_comment"`
	DecidedAt     *time.Time     `gorm:"column:decided_at"`
	CreatedAt     time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (StrategyProposal) TableName() string { return "qa_strategy_proposals" }

// SkillSelfTest is a row of qa_skill_selftests. One self-test run of a skill version in a project.
type SkillSelfTest struct {
	ID        string         `gorm:"column:id;primaryKey"`
	ProjectID string         `gorm:"column:project_id"`
	SkillKey  string         `gorm:"column:skill_key"`
	Version   string         `gorm:"column:version"`
	Status    string         `gorm:"column:status"`
	Output    datatypes.JSON `gorm:"column:output;type:jsonb;default:'{}'"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (SkillSelfTest) TableName() string { return "qa_skill_selftests" }

// CustomVerifier is a row of qa_custom_verifiers. A verifier tool authored by a project.
type CustomVerifier struct {
	ID          string         `gorm:"column:id;primaryKey"`
	ProjectID   string         `gorm:"column:project_id"`
	Name        string         `gorm:"column:name"`
	Path        string         `gorm:"column:path"`
	Manifest    datatypes.JSON `gorm:"column:manifest;type:jsonb"`
	Fingerprint string         `gorm:"column:fingerprint"`
	Approved    bool           `gorm:"column:approved"`
}

// TableName returns the table the model maps to.
func (CustomVerifier) TableName() string { return "qa_custom_verifiers" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *CustomVerifier) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_custom_verifiers", column: "manifest", schema: "verifier-manifest", doc: m.Manifest, required: true},
	)
}
