package verdict

import (
	"path"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// LabelAPIBreakingApproved is the tracker label that lets a breaking API change through.
const LabelAPIBreakingApproved = "api:breaking-approved"

// Reasons put in AcResult.Reasons when the status is not a plain pass.
const (
	ReasonNoExecutedTests = "no_executed_tests"
	ReasonMissingEvidence = "missing_evidence"
	ReasonSkippedTests    = "skipped_tests"
	ReasonCaseNotExecuted = "case_not_executed"
	ReasonNotApplicable   = "not_applicable"
)

const (
	notePrefix   = "note: "
	maxNoteWords = 60
)

// Test is one executed test with its classification.
type Test struct {
	common.TestResult
	// SkillKey is the skill whose suite ran the test.
	SkillKey string `json:"skillKey,omitempty"`
	// Class says why the test failed or flipped; empty for a clean pass.
	Class common.Classification `json:"class,omitempty"`
	// Reasoning is the classifier's explanation, kept for the notes.
	Reasoning string `json:"reasoning,omitempty"`
	// Note is the analyst's note about the test, if any.
	Note string `json:"note,omitempty"`
	// MissingEvidence lists the evidence kinds the skill requires and the suite lacks.
	MissingEvidence []string `json:"missingEvidence,omitempty"`
}

// Failed reports whether the final outcome of the test is a failure.
func (t Test) Failed() bool {
	return t.Status == common.TestStatusFail || t.Status == common.TestStatusError
}

// Flipped reports whether the test passed after at least one failed attempt.
func (t Test) Flipped() bool {
	if t.Status != common.TestStatusPass {
		return false
	}
	for _, a := range t.Attempts {
		if a.Status == common.TestStatusFail || a.Status == common.TestStatusError {
			return true
		}
	}
	return false
}

// NeedsClass reports whether the test must carry a classification.
func (t Test) NeedsClass() bool { return t.Failed() || t.Flipped() }

// Measurements are the numbers the gates judge. A nil value was not measured
// and produces no gate.
type Measurements struct {
	CoverageChangedPct *float64 `json:"coverageChangedPct,omitempty"`
	MutationScore      *float64 `json:"mutationScore,omitempty"`
	// AssertionDensityLines is the worst measured number of body lines per assertion.
	AssertionDensityLines *float64      `json:"assertionDensityLines,omitempty"`
	A11ySerious           *float64      `json:"a11ySerious,omitempty"`
	SpectralErrors        *float64      `json:"spectralErrors,omitempty"`
	APIBreaking           *float64      `json:"apiBreaking,omitempty"`
	ZapHigh               *float64      `json:"zapHigh,omitempty"`
	SecurityHigh          *float64      `json:"securityHigh,omitempty"`
	K6                    []K6Threshold `json:"k6,omitempty"`
	VoiceWER              *float64      `json:"voiceWer,omitempty"`
	VoiceJudge            *float64      `json:"voiceJudge,omitempty"`
}

// K6Threshold is one k6 threshold derived from an NFR.
type K6Threshold struct {
	Name      string  `json:"name"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	// Op is "<=" (default) or ">=".
	Op string `json:"op,omitempty"`
}

// Previous is the previous pass of the same ticket.
type Previous struct {
	Verdict common.Verdict
	// Tests maps a test id to its final status in that pass.
	Tests map[string]common.TestStatus
}

// Input is everything Compute needs.
type Input struct {
	RunID     string
	ProjectID string
	TicketRef string
	Pass      int

	ACs   []common.AcceptanceCriterion
	Cases []common.TestCase
	RTM   []common.RTMEntry
	Tests []Test

	// Artifacts are the evidence keys of the run; their base names are the
	// labels analyst notes may cite.
	Artifacts []string

	Thresholds common.Thresholds
	Measured   Measurements
	// Severity overrides the default severity of a gate by name.
	Severity map[string]common.GateSeverity
	Labels   []string

	// Approvals are the decided approvals of the run; only approved risk kinds count.
	Approvals []common.Approval
	Integrity []common.IntegrityCheck
	Reports   map[string]string

	BudgetStopped bool
	Assumptions   []string
	CostUsdMicros int64
	Previous      *Previous
}

// Diff is the full comparison with the previous pass. The schema carries only
// the fields of common.VerdictDeltas; the rest is for logs and the render.
type Diff struct {
	common.VerdictDeltas
	StillFailing []string `json:"stillFailing,omitempty"`
	CasesAdded   []string `json:"casesAdded,omitempty"`
	CasesRemoved []string `json:"casesRemoved,omitempty"`
}

// RunCaseRow is one qa_run_cases row to update: the status of a criterion run by a skill.
type RunCaseRow struct {
	ACID     string
	SkillKey string
	Status   common.TestStatus
}

// Result is what Compute returns.
type Result struct {
	Verdict common.Verdict
	Diff    *Diff
	Rows    []RunCaseRow
	// NoteIssues lists analyst notes that were replaced because they failed validation.
	NoteIssues []string
}

func label(key string) string { return path.Base(key) }

func hasLabel(labels []string, want string) bool {
	for _, l := range labels {
		if strings.EqualFold(l, want) {
			return true
		}
	}
	return false
}
