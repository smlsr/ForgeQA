package models

import "time"

// SecretValue is a row of qa_secret_values. A vault secret sealed with
// AES-256-GCM: Ciphertext and Nonce only, never the value. No tenant_id: the
// project reaches the tenant.
type SecretValue struct {
	ProjectID  string    `gorm:"column:project_id;primaryKey"`
	Name       string    `gorm:"column:name;primaryKey"`
	Ciphertext []byte    `gorm:"column:ciphertext"`
	Nonce      []byte    `gorm:"column:nonce"`
	KeyVersion int       `gorm:"column:key_version;default:1"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (SecretValue) TableName() string { return "qa_secret_values" }
