package models

import (
	"time"

	"gorm.io/datatypes"
)

// WebhookDelivery is a row of qa_webhook_deliveries. An inbound webhook delivery. The body lives in the object store.
type WebhookDelivery struct {
	ID          string    `gorm:"column:id;primaryKey"`
	ProjectID   *string   `gorm:"column:project_id"`
	Source      string    `gorm:"column:source"`
	Event       string    `gorm:"column:event"`
	DeliveryID  *string   `gorm:"column:delivery_id"`
	SignatureOK bool      `gorm:"column:signature_ok"`
	Status      string    `gorm:"column:status"`
	PayloadKey  *string   `gorm:"column:payload_key"`
	ReceivedAt  time.Time `gorm:"column:received_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (WebhookDelivery) TableName() string { return "qa_webhook_deliveries" }

// BusDedupe is a row of qa_bus_dedupe. Consumer idempotency record for one bus event.
type BusDedupe struct {
	EventID  string    `gorm:"column:event_id;primaryKey"`
	Consumer string    `gorm:"column:consumer"`
	SeenAt   time.Time `gorm:"column:seen_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (BusDedupe) TableName() string { return "qa_bus_dedupe" }

// ChangelogEntry is a row of qa_changelog_entries. A weekly changelog entry built from a ticket release note.
type ChangelogEntry struct {
	ID          string         `gorm:"column:id;primaryKey"`
	ProjectID   string         `gorm:"column:project_id"`
	TicketRef   string         `gorm:"column:ticket_ref"`
	Week        string         `gorm:"column:week"`
	Title       string         `gorm:"column:title"`
	Description string         `gorm:"column:description"`
	Impacts     datatypes.JSON `gorm:"column:impacts;type:jsonb;default:'[]'"`
	Audience    string         `gorm:"column:audience"`
	Visibility  string         `gorm:"column:visibility"`
	MergedAt    *time.Time     `gorm:"column:merged_at"`
}

// TableName returns the table the model maps to.
func (ChangelogEntry) TableName() string { return "qa_changelog_entries" }
