package models

import (
	"time"

	"gorm.io/datatypes"
)

// MemoryEntry is a row of qa_memory_entries. One entry of the project memory.
type MemoryEntry struct {
	ID         string         `gorm:"column:id;primaryKey"`
	ProjectID  string         `gorm:"column:project_id"`
	Section    string         `gorm:"column:section"`
	Body       string         `gorm:"column:body"`
	Status     string         `gorm:"column:status"`
	Confidence *float32       `gorm:"column:confidence"`
	UseCount   int            `gorm:"column:use_count"`
	Source     datatypes.JSON `gorm:"column:source;type:jsonb"`
	Version    int            `gorm:"column:version;default:1"`
	UpdatedAt  time.Time      `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName returns the table the model maps to.
func (MemoryEntry) TableName() string { return "qa_memory_entries" }

// Area is a row of qa_areas. A product area of a project.
type Area struct {
	ID            string         `gorm:"column:id;primaryKey"`
	ProjectID     string         `gorm:"column:project_id"`
	Slug          string         `gorm:"column:slug"`
	Title         string         `gorm:"column:title"`
	ParentSlug    *string        `gorm:"column:parent_slug"`
	Rules         datatypes.JSON `gorm:"column:rules;type:jsonb;default:'[]'"`
	IncludeInFull bool           `gorm:"column:include_in_full"`
	Nightly       bool           `gorm:"column:nightly"`
	Voice         bool           `gorm:"column:voice"`
}

// TableName returns the table the model maps to.
func (Area) TableName() string { return "qa_areas" }
