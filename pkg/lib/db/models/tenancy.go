package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Tenant is a row of qa_tenants. A tenant: the top of the isolation hierarchy. Master table, carries no tenant_id of its own.
type Tenant struct {
	ID        string         `gorm:"column:id;primaryKey"`
	Name      string         `gorm:"column:name"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
	Settings  datatypes.JSON `gorm:"column:settings;type:jsonb;default:'{}'"`
}

// TableName returns the table the model maps to.
func (Tenant) TableName() string { return "qa_tenants" }

// Project is a row of qa_projects. A project inside a tenant. Master table: tenant_id and subtenant_id drive row level security for every child table.
type Project struct {
	ID          string         `gorm:"column:id;primaryKey"`
	TenantID    string         `gorm:"column:tenant_id"`
	SubtenantID *string        `gorm:"column:subtenant_id"`
	Key         string         `gorm:"column:key"`
	Name        string         `gorm:"column:name"`
	Archived    bool           `gorm:"column:archived"`
	Quotas      datatypes.JSON `gorm:"column:quotas;type:jsonb;default:'{}'"`
	CreatedAt   time.Time      `gorm:"column:created_at;autoCreateTime"`
	Settings    datatypes.JSON `gorm:"column:settings;type:jsonb;default:'{}'"`
	SCMKind     *string        `gorm:"column:scm_kind"`
	TrackerKind *string        `gorm:"column:tracker_kind"`
}

// TableName returns the table the model maps to.
func (Project) TableName() string { return "qa_projects" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *Project) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_projects", column: "settings", schema: "project-config", doc: m.Settings, required: false},
	)
}

// ProjectMember is a row of qa_project_members. A subject and its role in one project.
type ProjectMember struct {
	ID        string `gorm:"column:id;primaryKey"`
	ProjectID string `gorm:"column:project_id"`
	Subject   string `gorm:"column:subject"`
	Role      string `gorm:"column:role"`
}

// TableName returns the table the model maps to.
func (ProjectMember) TableName() string { return "qa_project_members" }

// APIKey is a row of qa_api_keys. A machine key for the CLI and CI. Only the SHA-256 of the key is stored.
type APIKey struct {
	ID         string         `gorm:"column:id;primaryKey"`
	TenantID   string         `gorm:"column:tenant_id"`
	ProjectID  *string        `gorm:"column:project_id"`
	Name       string         `gorm:"column:name"`
	Hash       string         `gorm:"column:hash"`
	Roles      datatypes.JSON `gorm:"column:roles;type:jsonb"`
	ExpiresAt  *time.Time     `gorm:"column:expires_at"`
	LastUsedAt *time.Time     `gorm:"column:last_used_at"`
	CreatedAt  time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (APIKey) TableName() string { return "qa_api_keys" }

// Connector is a row of qa_connectors. A project connector (tracker, SCM, observability) and its last probe.
type Connector struct {
	ID          string         `gorm:"column:id;primaryKey"`
	ProjectID   string         `gorm:"column:project_id"`
	Kind        string         `gorm:"column:kind"`
	Name        string         `gorm:"column:name"`
	SecretRef   string         `gorm:"column:secret_ref"`
	Config      datatypes.JSON `gorm:"column:config;type:jsonb;default:'{}'"`
	LastProbeOk *bool          `gorm:"column:last_probe_ok"`
	LastProbeAt *time.Time     `gorm:"column:last_probe_at"`
	Enabled     bool           `gorm:"column:enabled"`
	Mode        string         `gorm:"column:mode;default:webhook"`
}

// TableName returns the table the model maps to.
func (Connector) TableName() string { return "qa_connectors" }

// SecretRef is a row of qa_secret_refs. A named pointer into the vault. Never holds a secret value.
type SecretRef struct {
	ID        string `gorm:"column:id;primaryKey"`
	ProjectID string `gorm:"column:project_id"`
	Name      string `gorm:"column:name"`
	VaultKey  string `gorm:"column:vault_key"`
}

// TableName returns the table the model maps to.
func (SecretRef) TableName() string { return "qa_secret_refs" }

// ConfigRevision is a row of qa_config_revisions. One revision of a project configuration document.
type ConfigRevision struct {
	ID        string         `gorm:"column:id;primaryKey"`
	ProjectID string         `gorm:"column:project_id"`
	Kind      string         `gorm:"column:kind"`
	Body      datatypes.JSON `gorm:"column:body;type:jsonb"`
	Actor     *string        `gorm:"column:actor"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (ConfigRevision) TableName() string { return "qa_config_revisions" }

// Environment is a row of qa_environments. A named environment with its capabilities.
type Environment struct {
	ID           string         `gorm:"column:id;primaryKey"`
	ProjectID    string         `gorm:"column:project_id"`
	Name         string         `gorm:"column:name"`
	BaseURL      *string        `gorm:"column:base_url"`
	Capabilities datatypes.JSON `gorm:"column:capabilities;type:jsonb;default:'[]'"`
	Healthcheck  *string        `gorm:"column:healthcheck"`
	SeedCommand  *string        `gorm:"column:seed_command"`
	SecretRefs   datatypes.JSON `gorm:"column:secret_refs;type:jsonb;default:'[]'"`
	AllowLoad    bool           `gorm:"column:allow_load"`
}

// TableName returns the table the model maps to.
func (Environment) TableName() string { return "qa_environments" }

// ModelRoute is a row of qa_model_routes. Maps a logical model name to a provider model and prices; project_id NULL is the platform default.
type ModelRoute struct {
	ID                  string   `gorm:"column:id;primaryKey"`
	ProjectID           *string  `gorm:"column:project_id"`
	Logical             string   `gorm:"column:logical"`
	Provider            string   `gorm:"column:provider"`
	Model               string   `gorm:"column:model"`
	MaxTokens           *int     `gorm:"column:max_tokens"`
	Temperature         *float32 `gorm:"column:temperature"`
	PriceInMicrosPer1k  *int64   `gorm:"column:price_in_micros_per_1k"`
	PriceOutMicrosPer1k *int64   `gorm:"column:price_out_micros_per_1k"`
}

// TableName returns the table the model maps to.
func (ModelRoute) TableName() string { return "qa_model_routes" }

// Schedule is a row of qa_schedules. A cron job: regression, scout, inventory, changelog or SLA sweep.
type Schedule struct {
	ID        string     `gorm:"column:id;primaryKey"`
	ProjectID string     `gorm:"column:project_id"`
	Kind      string     `gorm:"column:kind"`
	Cron      string     `gorm:"column:cron"`
	TargetID  *string    `gorm:"column:target_id"`
	Enabled   bool       `gorm:"column:enabled"`
	LastRunAt *time.Time `gorm:"column:last_run_at"`
	NextRunAt *time.Time `gorm:"column:next_run_at"`
}

// TableName returns the table the model maps to.
func (Schedule) TableName() string { return "qa_schedules" }

// Notification is a row of qa_notifications. An outbound notification channel for one event.
type Notification struct {
	ID        string `gorm:"column:id;primaryKey"`
	ProjectID string `gorm:"column:project_id"`
	Channel   string `gorm:"column:channel"`
	Event     string `gorm:"column:event"`
	TargetRef string `gorm:"column:target_ref"`
	Enabled   bool   `gorm:"column:enabled"`
}

// TableName returns the table the model maps to.
func (Notification) TableName() string { return "qa_notifications" }

// Audit is a row of qa_audit. An audit row. Master table: carries tenant_id because it outlives its project.
type Audit struct {
	ID        string         `gorm:"column:id;primaryKey"`
	TenantID  string         `gorm:"column:tenant_id"`
	ProjectID *string        `gorm:"column:project_id"`
	Actor     string         `gorm:"column:actor"`
	Action    string         `gorm:"column:action"`
	Payload   datatypes.JSON `gorm:"column:payload;type:jsonb"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (Audit) TableName() string { return "qa_audit" }

// Lock is a row of qa_locks. A ticket lock held by a worker until it expires.
type Lock struct {
	ProjectID string    `gorm:"column:project_id;primaryKey"`
	TicketRef string    `gorm:"column:ticket_ref;primaryKey"`
	Holder    string    `gorm:"column:holder"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
}

// TableName returns the table the model maps to.
func (Lock) TableName() string { return "qa_locks" }
