package models

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// BeforeCreate applies the database default of roles (["qa"]); the literal
// contains quotes that a struct tag cannot carry.
func (k *APIKey) BeforeCreate(*gorm.DB) error {
	if len(k.Roles) == 0 {
		k.Roles = datatypes.JSON(`["qa"]`)
	}
	return nil
}
