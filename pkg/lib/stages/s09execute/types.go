package s09execute

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"

// Bundle file names of the stage.
const (
	// BundleName is the bundle file of the ExecutionResult.
	BundleName = "09-execution.json"
	// ArtifactsBundleName is the bundle file that indexes every artifact of the run.
	ArtifactsBundleName = "artifacts.json"
)

// Reasons a suite did not pass for a cause other than its tests.
const (
	ReasonEvidenceMissing     = "evidence_missing"
	ReasonLoadNotAllowed      = "load_not_allowed"
	ReasonBudget              = "budget"
	ReasonEnvironmentDown     = "environment_unhealthy"
	ReasonEnvironmentUnknown  = "environment_unknown"
	ReasonCapabilityMissing   = "capability_missing"
	ReasonSeedFailed          = "seed_failed"
	ReasonSecretMissing       = "secret_missing"
	ReasonSkillNotFound       = "skill_not_found"
	ReasonRunnerUnsupported   = "runner_unsupported"
	ReasonSandboxFailed       = "sandbox_failed"
	ReasonRunnerFailed        = "runner_failed"
	ReasonRunnerExit          = "runner_exit_nonzero"
	ReasonNoTestsRan          = "no_tests_ran"
	ReasonMeasurementsInvalid = "measurements_invalid"
)

// Classification hints S10 reads from a suite that did not run its tests.
const (
	HintEnvironment = "environment"
	HintInfra       = "infra"
)

// Artifact kinds S09 itself writes.
const (
	KindJUnit        = "junit"
	KindCoverage     = "coverage"
	KindMeasurements = "measurements"
	KindLogs         = "logs"
)

// Test is a common.TestResult with the retry flag S10 classifies on.
type Test struct {
	common.TestResult
	// Retried is true when the test failed an attempt and passed a later one.
	Retried bool `json:"retried,omitempty"`
}

// Suite is a common.SuiteResult with the fields S10 needs to tell a failing
// product from a suite that could not run.
type Suite struct {
	common.SuiteResult
	// Environment is the environment the suite ran in.
	Environment string `json:"environment,omitempty"`
	// CaseIDs are the plan cases the suite was built for.
	CaseIDs []string `json:"caseIds,omitempty"`
	// Reason says why a skipped or error suite did not run its tests.
	Reason string `json:"reason,omitempty"`
	// ClassificationHint is environment or infra when the cause was not the product.
	ClassificationHint string `json:"classificationHint,omitempty"`
	// Tests shadows the embedded field to carry the retry flag.
	Tests []Test `json:"tests,omitempty"`
}

// Risk is a note that an acceptance criterion could not be proven.
type Risk struct {
	ACID     string `json:"acId"`
	CaseID   string `json:"caseId,omitempty"`
	SkillKey string `json:"skillKey,omitempty"`
	Reason   string `json:"reason"`
	Note     string `json:"note"`
}

// Result is the S09 output. Its common fields are the ExecutionResult of
// schemas/stage-S09.json; S10 decodes it as a common.ExecutionResult and
// ignores the rest.
type Result struct {
	Suites        []Suite           `json:"suites,omitempty"`
	EnvProbes     []common.EnvProbe `json:"envProbes,omitempty"`
	CostUsdMicros int64             `json:"costUsdMicros,omitempty"`
	// BudgetStopped is true when the run budget ended the stage early; the
	// suites that did not run are skipped with reason budget.
	BudgetStopped bool `json:"budgetStopped,omitempty"`
	// Risks are the criteria the stage already knows are unproven.
	Risks []Risk `json:"risks,omitempty"`
}

// Execution returns the schema view of the result.
func (r Result) Execution() common.ExecutionResult {
	out := common.ExecutionResult{EnvProbes: r.EnvProbes, CostUsdMicros: r.CostUsdMicros}
	for _, s := range r.Suites {
		cs := s.SuiteResult
		cs.Tests = nil
		for _, t := range s.Tests {
			cs.Tests = append(cs.Tests, t.TestResult)
		}
		out.Suites = append(out.Suites, cs)
	}
	return out
}

// IndexEntry is one line of artifacts.json.
type IndexEntry struct {
	SkillKey    string `json:"skillKey"`
	Environment string `json:"environment,omitempty"`
	Kind        string `json:"kind"`
	Key         string `json:"key"`
	SHA256      string `json:"sha256,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
}
