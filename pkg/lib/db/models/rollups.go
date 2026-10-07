package models

import "time"

// LedgerDaily is a row of qa_ledger_daily. The spend and tokens of one project
// on one UTC day, summed by a trigger on qa_work_ledger.
type LedgerDaily struct {
	ProjectID     string    `gorm:"column:project_id;primaryKey"`
	Day           time.Time `gorm:"column:day;primaryKey;type:date"`
	CostUSDMicros int64     `gorm:"column:cost_usd_micros"`
	TokensIn      int64     `gorm:"column:tokens_in"`
	TokensOut     int64     `gorm:"column:tokens_out"`
}

// TableName returns the table the model maps to.
func (LedgerDaily) TableName() string { return "qa_ledger_daily" }
