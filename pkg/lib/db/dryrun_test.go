package db_test

import (
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// dryRunDialector is a Postgres dialector that never connects, enough for DryRun statements.
func dryRunDialector() gorm.Dialector {
	return postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x", WithoutReturning: true, Conn: nil})
}
