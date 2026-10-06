package models

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// VoiceScenario is a row of qa_voice_scenarios. A voice test scenario.
type VoiceScenario struct {
	ID          string         `gorm:"column:id;primaryKey"`
	ProjectID   string         `gorm:"column:project_id"`
	Name        string         `gorm:"column:name"`
	Timeline    datatypes.JSON `gorm:"column:timeline;type:jsonb"`
	CompiledRef *string        `gorm:"column:compiled_ref"`
	LastRunID   *string        `gorm:"column:last_run_id"`
	Route       *string        `gorm:"column:route"`
	WAVKey      *string        `gorm:"column:wav_key"`
	TemplateKey *string        `gorm:"column:template_key"`
	Status      string         `gorm:"column:status;default:draft"`
}

// TableName returns the table the model maps to.
func (VoiceScenario) TableName() string { return "qa_voice_scenarios" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *VoiceScenario) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_voice_scenarios", column: "timeline", schema: "voice-scenario", doc: m.Timeline, required: true},
	)
}

// VoiceRoute is a row of qa_voice_routes. A route of the twoway voice catalog.
type VoiceRoute struct {
	ID               string         `gorm:"column:id;primaryKey"`
	ProjectID        string         `gorm:"column:project_id"`
	Dest             string         `gorm:"column:dest"`
	Features         datatypes.JSON `gorm:"column:features;type:jsonb;default:'[]'"`
	Languages        datatypes.JSON `gorm:"column:languages;type:jsonb;default:'[]'"`
	Vendors          datatypes.JSON `gorm:"column:vendors;type:jsonb;default:'[]'"`
	RequiredSecrets  datatypes.JSON `gorm:"column:required_secrets;type:jsonb;default:'[]'"`
	EnabledIn        datatypes.JSON `gorm:"column:enabled_in;type:jsonb;default:'[]'"`
	CostClass        string         `gorm:"column:cost_class;default:medium"`
	GreetingLeadInMs *int           `gorm:"column:greeting_lead_in_ms"`
	Notes            *string        `gorm:"column:notes"`
}

// TableName returns the table the model maps to.
func (VoiceRoute) TableName() string { return "qa_voice_routes" }

// VoiceArtifactSource is a row of qa_voice_artifact_sources. An artifact source of the twoway voice registry.
type VoiceArtifactSource struct {
	ID             string         `gorm:"column:id;primaryKey"`
	ProjectID      string         `gorm:"column:project_id"`
	Source         string         `gorm:"column:source"`
	ObjectSuffix   string         `gorm:"column:object_suffix"`
	Required       bool           `gorm:"column:required"`
	FieldMap       datatypes.JSON `gorm:"column:field_map;type:jsonb;default:'{}'"`
	WellKnownPaths datatypes.JSON `gorm:"column:well_known_paths;type:jsonb;default:'[]'"`
	SampleKey      *string        `gorm:"column:sample_key"`
}

// TableName returns the table the model maps to.
func (VoiceArtifactSource) TableName() string { return "qa_voice_artifact_sources" }
