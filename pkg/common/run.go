package common

import "encoding/json"

// RunRef pins a run to a point in the repository under test.
type RunRef struct {
	Branch string `json:"branch,omitempty" desc:"Branch name."`
	Commit string `json:"commit,omitempty" desc:"Commit SHA."`
	PRURL  string `json:"prUrl,omitempty" desc:"Pull request URL."`
	PRID   string `json:"prId,omitempty" desc:"Pull request id on the SCM."`
}

// RunOptions tunes one run.
type RunOptions struct {
	DryRun          bool      `json:"dryRun,omitempty" desc:"Run without writing to the tracker or SCM; writes are logged as would-write."`
	Stages          []StageID `json:"stages,omitempty" desc:"Run only these stages."`
	PlanApproval    bool      `json:"planApproval,omitempty" desc:"Stop after S06 until an approver accepts the plan."`
	BudgetUsdMicros int64     `json:"budgetUsdMicros,omitempty" minimum:"0" desc:"Spend limit for the run in micros of a US dollar. Zero uses the project default."`
}

// RunRequest asks the platform to start a run (S00 input).
type RunRequest struct {
	TicketRef      string     `json:"ticketRef" minLength:"1" desc:"Tracker key or local ticket reference of the ticket under test."`
	Trigger        Trigger    `json:"trigger,omitempty" desc:"How the run was started."`
	Mode           RunMode    `json:"mode,omitempty" desc:"Run mode. Defaults to fresh."`
	FromStage      StageID    `json:"fromStage,omitempty" desc:"Stage to start from when re-entering a run."`
	Phase          Phase      `json:"phase,omitempty" desc:"Run only this phase."`
	Ref            *RunRef    `json:"ref,omitempty" desc:"Branch, commit and pull request to verify."`
	Options        RunOptions `json:"options,omitempty" desc:"Per-run options."`
	Caller         Caller     `json:"caller,omitempty" desc:"Surface that sent the request."`
	IdempotencyKey string     `json:"idempotencyKey,omitempty" desc:"Client key that makes a repeated start return the same run."`
}

// Run is a qa_runs row.
type Run struct {
	ID              string     `json:"id" desc:"Run id (ULID)."`
	ProjectID       string     `json:"projectId" desc:"Project the run belongs to."`
	TicketRef       string     `json:"ticketRef" desc:"Ticket under test."`
	Pass            int        `json:"pass" minimum:"1" desc:"Pass number for the ticket; increments per run."`
	Mode            RunMode    `json:"mode" desc:"Run mode."`
	Status          RunStatus  `json:"status" desc:"Run status."`
	Trigger         Trigger    `json:"trigger,omitempty" desc:"How the run was started."`
	FromStage       StageID    `json:"fromStage,omitempty" desc:"Stage the run started from."`
	PreviousRunID   string     `json:"previousRunId,omitempty" desc:"The previous pass of the same ticket."`
	Ref             *RunRef    `json:"ref,omitempty" desc:"Branch, commit and pull request verified."`
	Phase           Phase      `json:"phase,omitempty" desc:"Phase the run covers."`
	Caller          Caller     `json:"caller,omitempty" desc:"Surface that started the run."`
	BudgetUsdMicros int64      `json:"budgetUsdMicros,omitempty" minimum:"0" desc:"Spend limit in micros of a US dollar."`
	CostUsdMicros   int64      `json:"costUsdMicros" minimum:"0" desc:"Spend so far in micros of a US dollar."`
	IdempotencyKey  string     `json:"idempotencyKey,omitempty" desc:"Client idempotency key."`
	StartedAt       *Timestamp `json:"startedAt,omitempty" desc:"When the run started (UTC)."`
	EndedAt         *Timestamp `json:"endedAt,omitempty" desc:"When the run ended (UTC)."`
}

// StageResult is a qa_stage_results row. Output is validated against schemas/stage-<id>.json.
type StageResult struct {
	ID            string          `json:"id" desc:"Stage result id (ULID)."`
	RunID         string          `json:"runId" desc:"Run the stage belongs to."`
	Stage         StageID         `json:"stage" desc:"Stage id."`
	Status        StageStatus     `json:"status" desc:"Stage outcome."`
	Output        json.RawMessage `json:"output" desc:"Stage output JSON; its schema is schemas/stage-<id>.json."`
	CostUsdMicros int64           `json:"costUsdMicros" minimum:"0" desc:"Stage spend in micros of a US dollar."`
	StartedAt     *Timestamp      `json:"startedAt,omitempty" desc:"When the stage started (UTC)."`
	EndedAt       *Timestamp      `json:"endedAt,omitempty" desc:"When the stage ended (UTC)."`
}

// ErrorBody is the JSON body of every non-2xx API response.
type ErrorBody struct {
	Code    string `json:"code" desc:"Stable machine-readable error code, for example not_found."`
	Message string `json:"message" desc:"Human-readable message. Never contains secrets or ticket bodies."`
}
