package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// TicketLocal is a row of qa_tickets_local. A normalized ticket known to a project.
type TicketLocal struct {
	ID         string         `gorm:"column:id;primaryKey"`
	ProjectID  string         `gorm:"column:project_id"`
	TempOrKey  string         `gorm:"column:temp_or_key"`
	Payload    datatypes.JSON `gorm:"column:payload;type:jsonb"`
	Source     string         `gorm:"column:source;default:pasted"`
	JiraKey    *string        `gorm:"column:jira_key"`
	RawText    *string        `gorm:"column:raw_text"`
	GateStatus *string        `gorm:"column:gate_status"`
	UpdatedAt  time.Time      `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName returns the table the model maps to.
func (TicketLocal) TableName() string { return "qa_tickets_local" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *TicketLocal) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_tickets_local", column: "payload", schema: "ticket", doc: m.Payload, required: true},
	)
}

// Run is a row of qa_runs. One pass of the pipeline over one ticket.
type Run struct {
	ID              string         `gorm:"column:id;primaryKey"`
	ProjectID       string         `gorm:"column:project_id"`
	TicketRef       string         `gorm:"column:ticket_ref"`
	Pass            int            `gorm:"column:pass"`
	Mode            string         `gorm:"column:mode"`
	Status          string         `gorm:"column:status"`
	Trigger         string         `gorm:"column:trigger"`
	FromStage       *string        `gorm:"column:from_stage"`
	CostUSDMicros   int64          `gorm:"column:cost_usd_micros"`
	StartedAt       time.Time      `gorm:"column:started_at;autoCreateTime"`
	EndedAt         *time.Time     `gorm:"column:ended_at"`
	PreviousRunID   *string        `gorm:"column:previous_run_id"`
	Ref             datatypes.JSON `gorm:"column:ref;type:jsonb;default:'{}'"`
	Phase           *string        `gorm:"column:phase"`
	BudgetUSDMicros *int64         `gorm:"column:budget_usd_micros"`
	Caller          string         `gorm:"column:caller;default:server"`
	IdempotencyKey  *string        `gorm:"column:idempotency_key"`
}

// TableName returns the table the model maps to.
func (Run) TableName() string { return "qa_runs" }

// StageResult is a row of qa_stage_results. The output of one stage of a run; the output is validated against stage-<stage>.json.
type StageResult struct {
	ID            string         `gorm:"column:id;primaryKey"`
	RunID         string         `gorm:"column:run_id"`
	Stage         string         `gorm:"column:stage"`
	Status        string         `gorm:"column:status"`
	Output        datatypes.JSON `gorm:"column:output;type:jsonb"`
	CostUSDMicros int64          `gorm:"column:cost_usd_micros"`
	StartedAt     time.Time      `gorm:"column:started_at;autoCreateTime"`
	EndedAt       *time.Time     `gorm:"column:ended_at"`
}

// TableName returns the table the model maps to.
func (StageResult) TableName() string { return "qa_stage_results" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *StageResult) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_stage_results", column: "output", schema: "stage-" + m.Stage, doc: m.Output, required: true},
	)
}

// RunCase is a row of qa_run_cases. One acceptance criterion case of a run.
type RunCase struct {
	ID       string  `gorm:"column:id;primaryKey"`
	RunID    string  `gorm:"column:run_id"`
	ACID     string  `gorm:"column:ac_id"`
	SkillKey *string `gorm:"column:skill_key"`
	AssetID  *string `gorm:"column:asset_id"`
	Decision *string `gorm:"column:decision"`
	Status   *string `gorm:"column:status"`
}

// TableName returns the table the model maps to.
func (RunCase) TableName() string { return "qa_run_cases" }

// Verdict is a row of qa_verdicts. The verdict of a run.
type Verdict struct {
	ID      string         `gorm:"column:id;primaryKey"`
	RunID   string         `gorm:"column:run_id"`
	Overall string         `gorm:"column:overall"`
	Payload datatypes.JSON `gorm:"column:payload;type:jsonb"`
}

// TableName returns the table the model maps to.
func (Verdict) TableName() string { return "qa_verdicts" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *Verdict) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_verdicts", column: "payload", schema: "verdict", doc: m.Payload, required: true},
	)
}

// WorkLedger is a row of qa_work_ledger. Tokens, spend and wall time of one unit of work.
type WorkLedger struct {
	ID            string    `gorm:"column:id;primaryKey"`
	ProjectID     string    `gorm:"column:project_id"`
	RunID         *string   `gorm:"column:run_id"`
	Kind          string    `gorm:"column:kind"`
	TokensIn      *int      `gorm:"column:tokens_in"`
	TokensOut     *int      `gorm:"column:tokens_out"`
	CostUSDMicros *int64    `gorm:"column:cost_usd_micros"`
	WallMs        *int      `gorm:"column:wall_ms"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime"`
	Stage         *string   `gorm:"column:stage"`
	Model         *string   `gorm:"column:model"`
	SkillKey      *string   `gorm:"column:skill_key"`
	TicketRef     *string   `gorm:"column:ticket_ref"`
	PRRef         *string   `gorm:"column:pr_ref"`
}

// TableName returns the table the model maps to.
func (WorkLedger) TableName() string { return "qa_work_ledger" }

// WorkQueueItem is a row of qa_work_queue. The agent work queue. Distinct from qa_manual_queue.
type WorkQueueItem struct {
	ID        string    `gorm:"column:id;primaryKey"`
	ProjectID string    `gorm:"column:project_id"`
	RunID     *string   `gorm:"column:run_id"`
	TicketRef string    `gorm:"column:ticket_ref"`
	State     string    `gorm:"column:state"`
	Reason    *string   `gorm:"column:reason"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
	Phase     *string   `gorm:"column:phase"`
	Stage     *string   `gorm:"column:stage"`
}

// TableName returns the table the model maps to.
func (WorkQueueItem) TableName() string { return "qa_work_queue" }

// Artifact is a row of qa_artifacts. An index row for one evidence object in the object store.
type Artifact struct {
	ID        string  `gorm:"column:id;primaryKey"`
	RunID     string  `gorm:"column:run_id"`
	Kind      string  `gorm:"column:kind"`
	ObjectKey string  `gorm:"column:object_key"`
	SHA256    *string `gorm:"column:sha256"`
	Bytes     *int64  `gorm:"column:bytes"`
}

// TableName returns the table the model maps to.
func (Artifact) TableName() string { return "qa_artifacts" }

// OutputRender is a row of qa_output_renders. A rendered output of a run (comment, verdict JSON, report).
type OutputRender struct {
	ID    string `gorm:"column:id;primaryKey"`
	RunID string `gorm:"column:run_id"`
	Kind  string `gorm:"column:kind"`
	Body  string `gorm:"column:body"`
}

// TableName returns the table the model maps to.
func (OutputRender) TableName() string { return "qa_output_renders" }

// PlanApproval is a row of qa_plan_approvals. The plan approval state of a run.
type PlanApproval struct {
	ID        string     `gorm:"column:id;primaryKey"`
	RunID     string     `gorm:"column:run_id"`
	State     string     `gorm:"column:state"`
	Actor     *string    `gorm:"column:actor"`
	DecidedAt *time.Time `gorm:"column:decided_at"`
}

// TableName returns the table the model maps to.
func (PlanApproval) TableName() string { return "qa_plan_approvals" }

// ScoutRun is a row of qa_scout_runs. A repository scan.
type ScoutRun struct {
	ID        string         `gorm:"column:id;primaryKey"`
	ProjectID string         `gorm:"column:project_id"`
	SCM       string         `gorm:"column:scm"`
	Report    datatypes.JSON `gorm:"column:report;type:jsonb"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (ScoutRun) TableName() string { return "qa_scout_runs" }

// BeforeSave validates the JSONB columns that carry a documented schema; a violation aborts the write.
func (m *ScoutRun) BeforeSave(*gorm.DB) error {
	return validateJSON(
		jsonCheck{table: "qa_scout_runs", column: "report", schema: "scout-report", doc: m.Report, required: true},
	)
}
