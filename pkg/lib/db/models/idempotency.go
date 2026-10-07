package models

import (
	"time"

	"gorm.io/datatypes"
)

// IdempotencyKey is a row of qa_idempotency_keys. The first 2xx response of a
// creating POST, kept for 24 hours so a retry with the same Idempotency-Key
// and body gets it back. No tenant_id: the project reaches the tenant.
type IdempotencyKey struct {
	ProjectID string         `gorm:"column:project_id;primaryKey"`
	Key       string         `gorm:"column:key;primaryKey"`
	BodySHA   string         `gorm:"column:body_sha"`
	Status    int            `gorm:"column:status"`
	Response  datatypes.JSON `gorm:"column:response;type:jsonb;default:'{}'"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (IdempotencyKey) TableName() string { return "qa_idempotency_keys" }
