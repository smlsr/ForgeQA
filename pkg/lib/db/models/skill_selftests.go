package models

import (
	"time"

	"gorm.io/datatypes"
)

// SkillSelftest is a row of qa_skill_selftests (009_skills.sql). One run of a
// skill's self-test for a project; status moves running to ok, failed or error.
type SkillSelftest struct {
	ID        string         `gorm:"column:id;primaryKey"`
	ProjectID string         `gorm:"column:project_id"`
	SkillKey  string         `gorm:"column:skill_key"`
	Version   string         `gorm:"column:version"`
	Status    string         `gorm:"column:status"`
	Output    datatypes.JSON `gorm:"column:output;type:jsonb;default:'{}'"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (SkillSelftest) TableName() string { return "qa_skill_selftests" }
