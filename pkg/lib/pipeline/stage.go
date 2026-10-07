package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

// Stage is one step of the pipeline. A stage never knows which executor or
// which adapter implementations it runs under; everything it needs is in rc.
type Stage interface {
	// ID is the stage id, S00 to S11 or S03b.
	ID() common.StageID
	// Run does the work. It returns an [ErrAwaiting] error to park the run, or
	// any other error to fail the stage.
	Run(ctx context.Context, rc *RunContext) (StageOutput, error)
}

// StageOutput is what a stage hands back to the runner.
type StageOutput struct {
	// Status is the stage outcome. The zero value means ok.
	Status common.StageStatus
	// Output is the stage document, marshalled to JSON. For status ok it must
	// satisfy schemas/stage-<id>.json. For the other statuses it is optional
	// and the runner stores {"reason": Reason} when it is nil.
	Output any
	// CostUSDMicros is what the stage spent.
	CostUSDMicros int64
	// Reason says why a stage was skipped, kicked back or failed.
	Reason string
}

// Awaiting reasons carried by [ErrAwaiting] and by run.awaiting.
const (
	ReasonClarification = "clarification"
	ReasonPlanApproval  = "plan_approval"
	ReasonStepsAccept   = "steps_accept"
	ReasonCostlySkill   = "costly_skill"
)

// ErrAwaiting is returned by a stage that cannot go on until a person answers
// or decides. The runner records the stage as awaiting, parks the run and
// publishes run.awaiting. Return it as a value or a pointer.
type ErrAwaiting struct {
	// Reason is one of the Reason constants.
	Reason string
	// ApprovalID names the pending approval, when there is one.
	ApprovalID string
	// ClarificationID names the pending clarification, when there is one.
	ClarificationID string
}

// Error implements error.
func (e ErrAwaiting) Error() string { return "pipeline: awaiting " + e.Reason }

func asAwaiting(err error) (ErrAwaiting, bool) {
	var v ErrAwaiting
	if errors.As(err, &v) {
		return v, true
	}
	var p *ErrAwaiting
	if errors.As(err, &p) && p != nil {
		return *p, true
	}
	return ErrAwaiting{}, false
}

// RunContext is built once per run by the runner.
type RunContext struct {
	// Run is the qa_runs row.
	Run *common.Run
	// Ticket is the normalized ticket when the project already holds it in
	// qa_tickets_local, else nil until S00 normalizes it.
	Ticket *common.Ticket
	// Project is the merged project configuration.
	Project *common.ProjectConfig
	// Memory is the MEMORY view injected within the token budget.
	Memory []common.MemoryEntry
	// Adapters is every port the process built.
	Adapters ports.Deps
	// Ledger records tokens, spend and wall time.
	Ledger ports.LedgerSink
	// Events publishes bus events.
	Events bus.Publisher
	// Prev is the previous pass of the same ticket, if any.
	Prev *common.Run
	// Queue moves the qa_work_queue item of the run.
	Queue *workqueue.Queue
	// Logger carries service, module, run_id and stage fields.
	Logger zerolog.Logger

	results     map[common.StageID]common.StageResult
	prevResults map[common.StageID]common.StageResult
}

// Output returns the stored output of a stage: this run's row first, then the
// previous pass's, so a run that starts at S09 still reads the S06 plan. ok is
// false when neither pass has an ok row for the stage.
func (rc *RunContext) Output(id common.StageID) (json.RawMessage, bool) {
	for _, set := range []map[common.StageID]common.StageResult{rc.results, rc.prevResults} {
		if r, found := set[id]; found && r.Status == common.StageStatusOk {
			return r.Output, true
		}
	}
	return nil, false
}

// DecodeOutput unmarshals the stored output of a stage into v.
func (rc *RunContext) DecodeOutput(id common.StageID, v any) error {
	raw, ok := rc.Output(id)
	if !ok {
		return fmt.Errorf("pipeline: no ok output for %s in run %s", id, rc.Run.ID)
	}
	return json.Unmarshal(raw, v)
}

// stageOrder is the canonical stage order.
var stageOrder = []common.StageID{
	common.StageS00, common.StageS01, common.StageS02, common.StageS03, common.StageS03b, common.StageS04,
	common.StageS05, common.StageS06, common.StageS07, common.StageS08, common.StageS09, common.StageS10, common.StageS11,
}

// Stages returns every stage id in pipeline order.
func Stages() []common.StageID { return append([]common.StageID(nil), stageOrder...) }

func stageIndex(id common.StageID) int {
	for i, s := range stageOrder {
		if s == id {
			return i
		}
	}
	return -1
}
