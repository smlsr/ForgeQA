package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// TestStepSet is a row of qa_test_step_sets. A revision of the English test steps of a ticket.
type TestStepSet struct {
	ID            string         `gorm:"column:id;primaryKey"`
	ProjectID     string         `gorm:"column:project_id"`
	RunID         string         `gorm:"column:run_id"`
	TicketRef     string         `gorm:"column:ticket_ref"`
	Revision      int            `gorm:"column:revision"`
	Status        string         `gorm:"column:status"`
	Source        string         `gorm:"column:source"`
	Body          datatypes.JSON `gorm:"column:body;type:jsonb"`
	Diff          datatypes.JSON `gorm:"column:diff;type:jsonb"`
	Instruction   *string        `gorm:"column:instruction"`
	AcceptedBy    *string        `gorm:"column:accepted_by"`
	AcceptedAt    *time.Time     `gorm:"column:accepted_at"`
	JiraWrittenAt *time.Time     `gorm:"column:jira_written_at"`
	CreatedAt     time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (TestStepSet) TableName() string { return "qa_test_step_sets" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *TestStepSet) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_test_step_sets", column: "body", schema: "test-step-set", doc: m.Body, required: true},
	)
}

// StepComment is a row of qa_step_comments. A review comment on a step or a whole step set.
type StepComment struct {
	ID                 string    `gorm:"column:id;primaryKey"`
	StepSetID          string    `gorm:"column:step_set_id"`
	StepID             *string   `gorm:"column:step_id"`
	Author             string    `gorm:"column:author"`
	Body               string    `gorm:"column:body"`
	ResolvedByRevision *int      `gorm:"column:resolved_by_revision"`
	CreatedAt          time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (StepComment) TableName() string { return "qa_step_comments" }

// CodeBrief is a row of qa_code_briefs. The S03b code brief of a run.
type CodeBrief struct {
	ID        string         `gorm:"column:id;primaryKey"`
	RunID     string         `gorm:"column:run_id"`
	ProjectID string         `gorm:"column:project_id"`
	Body      datatypes.JSON `gorm:"column:body;type:jsonb"`
	TokensIn  *int           `gorm:"column:tokens_in"`
	TokensOut *int           `gorm:"column:tokens_out"`
	WallMs    *int           `gorm:"column:wall_ms"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (CodeBrief) TableName() string { return "qa_code_briefs" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *CodeBrief) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_code_briefs", column: "body", schema: "code-brief", doc: m.Body, required: true},
	)
}

// Clarification is a row of qa_clarifications. Questions the agent asked and the answers.
type Clarification struct {
	ID        string         `gorm:"column:id;primaryKey"`
	ProjectID string         `gorm:"column:project_id"`
	RunID     string         `gorm:"column:run_id"`
	Stage     string         `gorm:"column:stage"`
	Questions datatypes.JSON `gorm:"column:questions;type:jsonb"`
	Answers   datatypes.JSON `gorm:"column:answers;type:jsonb;default:'[]'"`
	Status    string         `gorm:"column:status"`
	Channel   datatypes.JSON `gorm:"column:channel;type:jsonb;default:'[]'"`
	ExpiresAt *time.Time     `gorm:"column:expires_at"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (Clarification) TableName() string { return "qa_clarifications" }

// Approval is a row of qa_approvals. A generic approval request.
type Approval struct {
	ID          string     `gorm:"column:id;primaryKey"`
	ProjectID   string     `gorm:"column:project_id"`
	RunID       *string    `gorm:"column:run_id"`
	Kind        string     `gorm:"column:kind"`
	Subject     *string    `gorm:"column:subject"`
	State       string     `gorm:"column:state"`
	RequestedBy string     `gorm:"column:requested_by"`
	DecidedBy   *string    `gorm:"column:decided_by"`
	Reason      *string    `gorm:"column:reason"`
	DecidedAt   *time.Time `gorm:"column:decided_at"`
	CreatedAt   time.Time  `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (Approval) TableName() string { return "qa_approvals" }

// Applicability is a row of qa_applicability. Whether one test kind applies to a run.
type Applicability struct {
	ID         string  `gorm:"column:id;primaryKey"`
	RunID      string  `gorm:"column:run_id"`
	Kind       string  `gorm:"column:kind"`
	Applicable bool    `gorm:"column:applicable"`
	Reason     string  `gorm:"column:reason"`
	Source     string  `gorm:"column:source"`
	Actor      *string `gorm:"column:actor"`
}

// TableName returns the table the model maps to.
func (Applicability) TableName() string { return "qa_applicability" }
