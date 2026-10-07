package models

import (
	"time"
)

// Recording is a row of qa_recordings. A screen or voice recording of a run.
type Recording struct {
	ID          string  `gorm:"column:id;primaryKey"`
	RunID       string  `gorm:"column:run_id"`
	Kind        string  `gorm:"column:kind"`
	ObjectKey   string  `gorm:"column:object_key"`
	ChaptersKey *string `gorm:"column:chapters_key"`
	DurationMs  *int    `gorm:"column:duration_ms"`
	Bytes       *int64  `gorm:"column:bytes"`
}

// TableName returns the table the model maps to.
func (Recording) TableName() string { return "qa_recordings" }

// Observation is a row of qa_observations. A log, metric, stat or trace assertion of a run.
type Observation struct {
	ID         string    `gorm:"column:id;primaryKey"`
	RunID      string    `gorm:"column:run_id"`
	CaseID     *string   `gorm:"column:case_id"`
	Kind       string    `gorm:"column:kind"`
	Source     string    `gorm:"column:source"`
	Query      *string   `gorm:"column:query"`
	Matched    bool      `gorm:"column:matched"`
	ExcerptKey *string   `gorm:"column:excerpt_key"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (Observation) TableName() string { return "qa_observations" }
