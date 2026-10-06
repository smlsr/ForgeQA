package common

// IntegrityCheck is the result of one authoring integrity check.
type IntegrityCheck struct {
	Check   string `json:"check" desc:"Check name, for example path-allowlist or assertion-density."`
	Passed  bool   `json:"passed" desc:"Whether the check passed."`
	Details string `json:"details,omitempty" desc:"What the check found."`
}

// AuthoringResult is the S08 output.
type AuthoringResult struct {
	DiffKey       string           `json:"diffKey,omitempty" desc:"Evidence key of diff.patch."`
	FilesChanged  []string         `json:"filesChanged,omitempty" desc:"Files written."`
	TestsAdded    []string         `json:"testsAdded,omitempty" desc:"Tests added."`
	TestsAmended  []string         `json:"testsAmended,omitempty" desc:"Tests amended."`
	Integrity     []IntegrityCheck `json:"integrity,omitempty" desc:"Integrity checks and their results."`
	CostUsdMicros int64            `json:"costUsdMicros,omitempty" minimum:"0" desc:"Authoring spend in micros of a US dollar."`
}

// ArtifactRef points at one evidence object.
type ArtifactRef struct {
	ID     string `json:"id,omitempty" desc:"Artifact id."`
	Kind   string `json:"kind" desc:"Artifact kind: junit, coverage, log, trace, video, har, report and so on."`
	Key    string `json:"key" desc:"Object key under qa/{tenant}/{project}/{ticket}/pass{N}/."`
	SHA256 string `json:"sha256,omitempty" pattern:"^[0-9a-f]{64}$" desc:"Hex SHA-256 of the object."`
	Bytes  int64  `json:"bytes,omitempty" minimum:"0" desc:"Object size in bytes."`
}

// Attempt is one try of a test.
type Attempt struct {
	N          int        `json:"n" minimum:"1" desc:"Attempt number."`
	Status     TestStatus `json:"status" desc:"Outcome of the attempt."`
	DurationMs int64      `json:"durationMs,omitempty" minimum:"0" desc:"Duration in milliseconds."`
	Error      string     `json:"error,omitempty" desc:"Failure message with secrets redacted."`
}

// TestResult is the outcome of one test.
type TestResult struct {
	ID         string     `json:"id" desc:"Test id."`
	CaseID     string     `json:"caseId,omitempty" desc:"Plan case the test proves."`
	Name       string     `json:"name" desc:"Test name."`
	Status     TestStatus `json:"status" desc:"Final outcome."`
	Attempts   []Attempt  `json:"attempts,omitempty" desc:"Every try, retries included."`
	DurationMs int64      `json:"durationMs,omitempty" minimum:"0" desc:"Total duration in milliseconds."`
	Evidence   []string   `json:"evidence,omitempty" desc:"Evidence keys for the test."`
}

// SuiteResult is the outcome of one skill run in S09.
type SuiteResult struct {
	SkillKey   string        `json:"skillKey" desc:"Skill that ran the suite."`
	Status     TestStatus    `json:"status" desc:"Suite outcome."`
	DurationMs int64         `json:"durationMs,omitempty" minimum:"0" desc:"Duration in milliseconds."`
	Artifacts  []ArtifactRef `json:"artifacts,omitempty" desc:"Evidence the suite produced."`
	Tests      []TestResult  `json:"tests,omitempty" desc:"Per-test results."`
}

// EnvProbe is one environment health probe taken around a suite.
type EnvProbe struct {
	Environment string `json:"environment" desc:"Environment name."`
	Phase       string `json:"phase" enum:"before,after" desc:"before or after the suite."`
	OK          bool   `json:"ok" desc:"Whether the health check passed."`
	Detail      string `json:"detail,omitempty" desc:"Probe detail."`
}

// ExecutionResult is the S09 output.
type ExecutionResult struct {
	Suites        []SuiteResult `json:"suites,omitempty" desc:"One entry per executed suite."`
	EnvProbes     []EnvProbe    `json:"envProbes,omitempty" desc:"Environment probes."`
	CostUsdMicros int64         `json:"costUsdMicros,omitempty" minimum:"0" desc:"Execution spend in micros of a US dollar."`
}

// AcResult is the verdict for one criterion.
type AcResult struct {
	ACID         string   `json:"acId" desc:"Criterion id."`
	Status       AcStatus `json:"status" desc:"pass, fail, risk, untested, blocked or na."`
	CaseIDs      []string `json:"caseIds,omitempty" desc:"Cases mapped to the criterion."`
	EvidenceKeys []string `json:"evidenceKeys,omitempty" desc:"Evidence that proves the status."`
	Reasons      []string `json:"reasons,omitempty" desc:"Why the criterion got this status."`
}

// CaseResult is the verdict for one case.
type CaseResult struct {
	CaseID         string         `json:"caseId" desc:"Case id."`
	ACID           string         `json:"acId,omitempty" desc:"Criterion the case proves."`
	SkillKey       string         `json:"skillKey,omitempty" desc:"Skill that ran it."`
	Status         TestStatus     `json:"status" desc:"Outcome."`
	Classification Classification `json:"classification,omitempty" desc:"Why it failed, when it did."`
}

// Gate is one quality gate evaluated in S10.
type Gate struct {
	Name      string       `json:"name" desc:"Gate name, for example coverageChangedPct."`
	Value     float64      `json:"value" desc:"Measured value."`
	Threshold float64      `json:"threshold" desc:"Configured threshold."`
	Passed    bool         `json:"passed" desc:"Whether the gate passed."`
	Severity  GateSeverity `json:"severity,omitempty" desc:"What a failed gate does to the verdict."`
}

// VerdictDeltas compares a pass with the previous one.
type VerdictDeltas struct {
	NewlyFailing       []string `json:"newlyFailing,omitempty" desc:"Tests that passed before and fail now."`
	NewlyPassing       []string `json:"newlyPassing,omitempty" desc:"Tests that failed before and pass now."`
	Flakes             []string `json:"flakes,omitempty" desc:"Tests that flipped between attempts."`
	CoverageDeltaPct   float64  `json:"coverageDeltaPct,omitempty" desc:"Change in changed-line coverage, in percentage points."`
	CostDeltaUsdMicros int64    `json:"costDeltaUsdMicros,omitempty" desc:"Change in spend in micros of a US dollar."`
}

// AcceptedRisk records a human accepting a RISK on one criterion.
type AcceptedRisk struct {
	ACID   string `json:"acId" desc:"Criterion id."`
	Reason string `json:"reason" desc:"Why the risk is accepted."`
	Actor  string `json:"actor" desc:"Approver who accepted it."`
}

// Verdict is the S10 output and the body of qa_verdicts.payload.
type Verdict struct {
	RunID          string            `json:"runId" desc:"Run id."`
	ProjectID      string            `json:"projectId" desc:"Project id."`
	TicketRef      string            `json:"ticketRef" desc:"Ticket under test."`
	Pass           int               `json:"pass" minimum:"1" desc:"Pass number."`
	Overall        Overall           `json:"overall" desc:"Overall outcome."`
	PerAC          []AcResult        `json:"perAc,omitempty" desc:"Verdict per criterion."`
	Cases          []CaseResult      `json:"cases,omitempty" desc:"Verdict per case."`
	Gates          []Gate            `json:"gates,omitempty" desc:"Quality gates."`
	Integrity      []IntegrityCheck  `json:"integrity,omitempty" desc:"Authoring integrity checks."`
	Classification map[string]int    `json:"classification,omitempty" desc:"Count of failures per classification."`
	Deltas         *VerdictDeltas    `json:"deltas,omitempty" desc:"Difference from the previous pass."`
	AcceptedRisks  []AcceptedRisk    `json:"acceptedRisks,omitempty" desc:"Risks a human accepted."`
	EvidenceKeys   []string          `json:"evidenceKeys,omitempty" desc:"Every evidence key referenced by the verdict."`
	Reports        map[string]string `json:"reports,omitempty" desc:"Evidence key of each specialised report: api, a11y, perf, security, voice."`
	Notes          string            `json:"notes,omitempty" desc:"Analyst notes, at most 60 words, citing evidence labels."`
	CostUsdMicros  int64             `json:"costUsdMicros,omitempty" minimum:"0" desc:"Run spend in micros of a US dollar."`
}

// ReportResult is the S11 output: what was written where.
type ReportResult struct {
	CommentIDs  []string `json:"commentIds,omitempty" desc:"Tracker comment ids written or updated."`
	CheckIDs    []string `json:"checkIds,omitempty" desc:"Pull request check or build-status ids."`
	Labels      []string `json:"labels,omitempty" desc:"Labels set on the ticket."`
	Transitions []string `json:"transitions,omitempty" desc:"Tracker transitions performed."`
	RenderIDs   []string `json:"renderIds,omitempty" desc:"qa_output_renders rows written."`
	WouldWrite  []string `json:"wouldWrite,omitempty" desc:"Writes skipped in a ticketless or dry run."`
	QueueState  string   `json:"queueState,omitempty" enum:"enqueued,kicked-back,skipped" desc:"enqueued for manual QA, kicked-back to engineering, or skipped."`
}

// BundleFile is one entry of the RunBundle index.
type BundleFile struct {
	Name   string `json:"name" desc:"File name under the bundle prefix."`
	SHA256 string `json:"sha256" pattern:"^[0-9a-f]{64}$" desc:"Hex SHA-256 of the file."`
	Bytes  int64  `json:"bytes" minimum:"0" desc:"File size in bytes."`
}

// Bundle is bundle.json, the index of a run's evidence (FORGEQA/spec/OUTPUTS.md).
type Bundle struct {
	RunID     string       `json:"runId" desc:"Run id."`
	TicketRef string       `json:"ticketRef" desc:"Ticket under test."`
	Pass      int          `json:"pass" minimum:"1" desc:"Pass number."`
	Overall   Overall      `json:"overall" desc:"Overall outcome."`
	Files     []BundleFile `json:"files" desc:"Every file in the bundle."`
	CreatedAt *Timestamp   `json:"createdAt,omitempty" desc:"When the bundle was written (UTC)."`
}

// LedgerEntry is a qa_work_ledger row: tokens, spend and wall time of one unit of work.
type LedgerEntry struct {
	ID            string     `json:"id,omitempty" desc:"Ledger entry id (ULID)."`
	ProjectID     string     `json:"projectId" desc:"Project id."`
	RunID         string     `json:"runId,omitempty" desc:"Run id."`
	Kind          string     `json:"kind" desc:"What was spent on: model, sandbox or tool."`
	Stage         StageID    `json:"stage,omitempty" desc:"Stage that spent it."`
	Model         string     `json:"model,omitempty" desc:"Logical model name."`
	SkillKey      string     `json:"skillKey,omitempty" desc:"Skill that spent it."`
	TicketRef     string     `json:"ticketRef,omitempty" desc:"Ticket the work was for."`
	PRRef         string     `json:"prRef,omitempty" desc:"Pull request the work was for."`
	TokensIn      int        `json:"tokensIn,omitempty" minimum:"0" desc:"Prompt tokens."`
	TokensOut     int        `json:"tokensOut,omitempty" minimum:"0" desc:"Completion tokens."`
	CostUsdMicros int64      `json:"costUsdMicros" minimum:"0" desc:"Spend in micros of a US dollar."`
	WallMs        int64      `json:"wallMs,omitempty" minimum:"0" desc:"Wall-clock milliseconds."`
	CreatedAt     *Timestamp `json:"createdAt,omitempty" desc:"When the entry was written (UTC)."`
}
