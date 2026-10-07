package s10analyze

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

// Facts are the inputs of the verdict that no earlier stage output carries.
type Facts struct {
	// Thresholds is thresholds.yaml merged with policy.
	Thresholds common.Thresholds
	// Severity overrides the severity of a gate by name.
	Severity map[string]common.GateSeverity
	// Measurements are the numbers the gates judge, read from the S09 artifacts
	// and the S08 integrity run.
	Measurements verdict.Measurements
	// Labels are the labels of the ticket, for api:breaking-approved.
	Labels []string
	// EvidenceRules maps a skill key to the evidence kinds it must produce.
	EvidenceRules map[string][]string
	// FlakeScores holds the flake score of a test by id, when the executor reported one.
	FlakeScores map[string]float64
	// AcceptedRisks are the approved approvals of kind risk: Subject is the
	// criterion id, Reason the approver's reason, Actor the approver.
	AcceptedRisks []common.AcceptedRisk
	// Assumptions are the assumptions recorded while planning.
	Assumptions []string
	// BudgetStopped is true when the run stopped at its USD budget.
	BudgetStopped bool
	// Reports maps api, a11y, perf, security and voice to an evidence key.
	Reports map[string]string
	// Previous is the previous pass of the ticket; nil on a first pass.
	Previous *verdict.Snapshot
	// CostUsdMicros is the spend of the run so far; 0 means read it from the run row.
	CostUsdMicros int64
}

// Source reads what S10 needs beyond the stage outputs of the run.
type Source interface {
	// Facts returns the facts of the run.
	Facts(ctx context.Context, rc *pipeline.RunContext) (Facts, error)
	// FailureLog returns the redacted log of a failed test, "" when there is none.
	FailureLog(ctx context.Context, rc *pipeline.RunContext, test common.TestResult) (string, error)
}
