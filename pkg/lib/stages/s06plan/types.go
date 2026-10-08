package s06plan

import (
	"context"
	"errors"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Names of what the stage writes.
const (
	// BundleName is the bundle file of the plan.
	BundleName = "06-plan.json"
	// Logical is the model route that plans.
	Logical = "qa-planner"
	// LabelPlanReady is the additive tracker label of a planned ticket.
	LabelPlanReady = "qa:plan-ready"
	// QAStatusPlanReady is the QA Status value of a planned ticket.
	QAStatusPlanReady = "Plan Ready"
	// ReasonPlanRejected is the stage failure reason of a rejected plan.
	ReasonPlanRejected = "plan_rejected"
)

// Values of jira.planTarget.
const (
	TargetAttachment         = "attachment"
	TargetDescriptionSection = "description_section"
	TargetComment            = "comment"
)

// Errors of the stage.
var (
	// ErrInvalidPlan means the planner answered with a plan that stays invalid
	// after one regeneration. The stage fails; it never passes a broken plan on.
	ErrInvalidPlan = errors.New("s06plan: the planner returned an invalid plan")
	// ErrNoInventory means S05 has no output, so there is no coverage to plan from.
	ErrNoInventory = errors.New("s06plan: no S05 output to plan from")
)

// Output is the S06 stage document. It satisfies schemas/stage-S06.json (plan
// and steps) and adds what the plan alone explains.
type Output struct {
	Plan          common.TestPlan              `json:"plan"`
	Steps         common.TestStepSet           `json:"steps"`
	Selections    []common.StrategySelection   `json:"selections,omitempty"`
	Clarification *common.ClarificationRequest `json:"clarification,omitempty"`
	// NotApplicable lists every test kind that does not apply, with the reason.
	NotApplicable []string `json:"notApplicable,omitempty"`
	// AuthoringMinutes is the estimated time to author the planned tests.
	AuthoringMinutes int `json:"authoringMinutes,omitempty"`
	// Thresholds are the numeric limits parsed from the criteria and NFRs.
	Thresholds []Threshold `json:"thresholds,omitempty"`
	// RTMIncomplete names the criteria no case proves after the regeneration.
	RTMIncomplete []string `json:"rtmIncomplete,omitempty"`
	// Risks are the RISK notes of the plan: incomplete traceability and selection gaps.
	Risks []string `json:"risks,omitempty"`
}

// Estimate is what one skill costs, measured from earlier runs.
type Estimate struct {
	AuthoringMinutes int
	ExecutionMinutes int
	CostUsdMicros    int64
}

// StepsGenerator writes revision 1 of the English test steps from the plan
// (the steps half of S06, W-014). It returns the set and what it spent.
type StepsGenerator interface {
	Generate(ctx context.Context, rc *pipeline.RunContext, plan common.TestPlan, brief *common.CodeBrief) (common.TestStepSet, int64, error)
}

// Options wire the stage. Plans is required.
type Options struct {
	// Plans keeps the generated plan so a run resumed after a plan approval
	// does not generate it again.
	Plans PlanStore
	// Cases records the case ids and skill keys of the plan in qa_run_cases. Nil skips it.
	Cases CaseStore
	// Steps writes the English test steps. Nil derives provisional revision 1
	// steps from the cases until the steps generator is wired.
	Steps StepsGenerator
	// Thresholds returns the effective thresholds of a project. Nil uses verdict.DefaultThresholds.
	Thresholds func(ctx context.Context, projectID string) (common.Thresholds, error)
	// Environments lists the project's environments. Nil means only the ticket's environment is known.
	Environments func(ctx context.Context, projectID string) ([]common.Environment, error)
	// History returns the measured cost of a skill. ok is false when the skill has no history.
	History func(ctx context.Context, projectID, skillKey string) (est Estimate, ok bool, err error)
	// Models and Selector replace the ports of the run; nil uses them.
	Models   ports.Models
	Selector ports.Selector
	// Logical overrides the qa-planner route.
	Logical string
	// Prompt overrides the embedded S06-plan prompt.
	Prompt string
}

// CaseRow is one qa_run_cases row written by the plan.
type CaseRow struct {
	ACID     string
	CaseID   string
	SkillKey string
	AssetID  string
	Decision common.SkillDecision
}
