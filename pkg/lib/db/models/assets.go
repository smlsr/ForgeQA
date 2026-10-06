package models

import (
	"time"

	"gorm.io/datatypes"
)

// TestAsset is a row of qa_test_assets. A reusable test asset of a project.
type TestAsset struct {
	ID          string         `gorm:"column:id;primaryKey"`
	ProjectID   string         `gorm:"column:project_id"`
	SkillKey    string         `gorm:"column:skill_key"`
	Path        string         `gorm:"column:path"`
	Name        string         `gorm:"column:name"`
	Fingerprint string         `gorm:"column:fingerprint"`
	Origin      string         `gorm:"column:origin"`
	Reusable    bool           `gorm:"column:reusable"`
	Retired     bool           `gorm:"column:retired"`
	Approval    string         `gorm:"column:approval;default:candidate"`
	Provenance  datatypes.JSON `gorm:"column:provenance;type:jsonb;default:'{}'"`
	Stats       datatypes.JSON `gorm:"column:stats;type:jsonb;default:'{}'"`
	Kind        *string        `gorm:"column:kind"`
	ObjectKey   *string        `gorm:"column:object_key"`
}

// TableName returns the table the model maps to.
func (TestAsset) TableName() string { return "qa_test_assets" }

// TestAssetVersion is a row of qa_test_asset_versions. One version of a test asset.
type TestAssetVersion struct {
	ID          string    `gorm:"column:id;primaryKey"`
	AssetID     string    `gorm:"column:asset_id"`
	Version     int       `gorm:"column:version"`
	Fingerprint string    `gorm:"column:fingerprint"`
	Supersedes  *string   `gorm:"column:supersedes"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (TestAssetVersion) TableName() string { return "qa_test_asset_versions" }

// Dataset is a row of qa_datasets. A versioned synthetic dataset.
type Dataset struct {
	ID          string         `gorm:"column:id;primaryKey"`
	ProjectID   string         `gorm:"column:project_id"`
	Name        string         `gorm:"column:name"`
	Version     int            `gorm:"column:version;default:1"`
	Schema      datatypes.JSON `gorm:"column:schema;type:jsonb"`
	Seed        int64          `gorm:"column:seed"`
	RowCounts   datatypes.JSON `gorm:"column:row_counts;type:jsonb;default:'{}'"`
	ObjectKey   string         `gorm:"column:object_key"`
	Fingerprint string         `gorm:"column:fingerprint"`
	CreatedAt   time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (Dataset) TableName() string { return "qa_datasets" }

// InventoryFile is a row of qa_inventory_files. A test file found by the inventory scan.
type InventoryFile struct {
	ID         string     `gorm:"column:id;primaryKey"`
	ProjectID  string     `gorm:"column:project_id"`
	Path       string     `gorm:"column:path"`
	Kind       *string    `gorm:"column:kind"`
	FlakeScore *float32   `gorm:"column:flake_score"`
	LastSeenAt *time.Time `gorm:"column:last_seen_at"`
}

// TableName returns the table the model maps to.
func (InventoryFile) TableName() string { return "qa_inventory_files" }

// InventoryACMap is a row of qa_inventory_ac_map. Links an inventory file to the acceptance criteria it covers.
type InventoryACMap struct {
	FileID    string `gorm:"column:file_id;primaryKey"`
	ACID      string `gorm:"column:ac_id;primaryKey"`
	TicketRef string `gorm:"column:ticket_ref;primaryKey"`
}

// TableName returns the table the model maps to.
func (InventoryACMap) TableName() string { return "qa_inventory_ac_map" }

// RegressionPlan is a row of qa_regression_plans. A regression plan of a project.
type RegressionPlan struct {
	ID        string         `gorm:"column:id;primaryKey"`
	ProjectID string         `gorm:"column:project_id"`
	Name      string         `gorm:"column:name"`
	Kind      string         `gorm:"column:kind"`
	AreaSlugs datatypes.JSON `gorm:"column:area_slugs;type:jsonb"`
	AssetPins datatypes.JSON `gorm:"column:asset_pins;type:jsonb"`
	Schedule  *string        `gorm:"column:schedule"`
	EnvName   *string        `gorm:"column:env_name"`
	Enabled   bool           `gorm:"column:enabled"`
	LastRunID *string        `gorm:"column:last_run_id"`
}

// TableName returns the table the model maps to.
func (RegressionPlan) TableName() string { return "qa_regression_plans" }

// RegressionRun is a row of qa_regression_runs. Links a regression plan to one of its runs.
type RegressionRun struct {
	ID     string `gorm:"column:id;primaryKey"`
	PlanID string `gorm:"column:plan_id"`
	RunID  string `gorm:"column:run_id"`
}

// TableName returns the table the model maps to.
func (RegressionRun) TableName() string { return "qa_regression_runs" }
