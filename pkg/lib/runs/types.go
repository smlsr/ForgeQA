package runs

import (
	"encoding/json"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Triggers a run may be started by. common.Trigger lacks console and ci, which
// the API accepts.
var triggers = []string{"manual", "webhook", "poll", "schedule", "console", "ci"}

// Modes a run may be started in through the API.
var modes = []common.RunMode{common.RunModeFresh, common.RunModeRetest, common.RunModeTestFix, common.RunModeReplan, common.RunModeRegression}

// Scope says who asks and which project the request named.
type Scope struct {
	// Claims are the verified claims of the caller.
	Claims common.Claims
	// ProjectID is the X-Forge-Project of the request; it may be empty for a
	// read of one run, which is then judged by the caller's grants.
	ProjectID string
}

// PhaseRequest starts one phase of a ticket.
type PhaseRequest struct {
	TicketRef string
	Phase     common.Phase
	Ref       *common.RunRef
	Options   common.RunOptions
	// IdempotencyKey is the Idempotency-Key header, when present.
	IdempotencyKey string
}

// ListFilter narrows and pages GET /v1/runs.
type ListFilter struct {
	TicketRef string
	Status    common.RunStatus
	Mode      common.RunMode
	// From and To bound started_at; From is inclusive, To exclusive.
	From, To *time.Time
	Limit    int
	Cursor   string
}

// Case is one acceptance criterion case of a run.
type Case struct {
	ACID     string `json:"acId"`
	SkillKey string `json:"skillKey,omitempty"`
	Status   string `json:"status,omitempty"`
}

// StageSummary is one stage of a run without its output.
type StageSummary struct {
	ID            string     `json:"id"`
	RunID         string     `json:"runId"`
	Stage         string     `json:"stage"`
	Status        string     `json:"status"`
	CostUsdMicros int64      `json:"costUsdMicros"`
	StartedAt     time.Time  `json:"startedAt"`
	EndedAt       *time.Time `json:"endedAt,omitempty"`
}

// VerdictSummary is the verdict of a run in one line.
type VerdictSummary struct {
	Overall string         `json:"overall"`
	Cases   map[string]int `json:"cases"`
}

// Links point at the artifacts of a run.
type Links struct {
	Bundle string `json:"bundle"`
	Steps  string `json:"steps"`
	Plan   string `json:"plan"`
	Stages string `json:"stages"`
	Events string `json:"events"`
}

// Detail is a run with its overall result, cases, stage summary, verdict
// summary and links.
type Detail struct {
	common.Run
	Overall string          `json:"overall"`
	Cases   []Case          `json:"cases"`
	Stages  []StageSummary  `json:"stages"`
	Verdict *VerdictSummary `json:"verdict,omitempty"`
	Links   Links           `json:"links"`
}

// StageOutput is one stage result with its redacted output.
type StageOutput struct {
	ID            string          `json:"id"`
	Stage         string          `json:"stage"`
	Status        string          `json:"status"`
	Output        json.RawMessage `json:"output"`
	CostUsdMicros int64           `json:"costUsdMicros"`
	StartedAt     time.Time       `json:"startedAt"`
	EndedAt       *time.Time      `json:"endedAt,omitempty"`
}

// StageEvent is a stage result as an SSE event. ID is its 1-based position in
// the run, by start time.
type StageEvent struct {
	ID   int
	Data map[string]any
}

// Replay is what a stream connection needs to start: the stage events after a
// position and the state of the run at that moment.
type Replay struct {
	Run    common.Run
	Events []StageEvent
	// Total is how many stage results the run has.
	Total int
	// Overall is the verdict overall, empty while the run has none.
	Overall string
}

// Finished reports whether the run is in a state no worker will change.
func Finished(s common.RunStatus) bool {
	switch s {
	case common.RunStatusPass, common.RunStatusFail, common.RunStatusRisk, common.RunStatusKickedBack, common.RunStatusCancelled, common.RunStatusFailed:
		return true
	}
	return false
}

func active(s common.RunStatus) bool {
	return s == common.RunStatusQueued || s == common.RunStatusRunning || s == common.RunStatusAwaiting
}

// OverallOf is the overall result shown for a run: the verdict's when it has
// one, otherwise derived from the status.
func OverallOf(status common.RunStatus, verdict string) string {
	if verdict != "" {
		return verdict
	}
	switch status {
	case common.RunStatusQueued, common.RunStatusRunning, common.RunStatusAwaiting:
		return string(common.OverallRunning)
	case common.RunStatusPass:
		return string(common.OverallPass)
	case common.RunStatusFail, common.RunStatusFailed:
		return string(common.OverallFail)
	case common.RunStatusRisk:
		return string(common.OverallRisk)
	case common.RunStatusKickedBack:
		return string(common.OverallKickedBack)
	case common.RunStatusCancelled:
		return "cancelled"
	}
	return ""
}
