package db

import "gorm.io/gorm/logger"

// NewGormLogger exposes the package logger to the external tests.
func NewGormLogger() logger.Interface { return newGormLogger() }
