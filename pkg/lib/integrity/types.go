package integrity

import (
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Names of the eight checks, in the order Check runs them.
const (
	CheckAllowlist        = "allowlist"
	CheckTestRemoved      = "test_removed"
	CheckAssertionDensity = "assertion_density"
	CheckSnapshots        = "snapshots"
	CheckAntiPatterns     = "anti_patterns"
	CheckScope            = "scope"
	CheckMutation         = "mutation"
	CheckPostHocDiff      = "post_hoc_diff"
)

// Severity of a failed check. A failed mutation check is a risk, every other
// failure is a fail.
const (
	SeverityFail = "fail"
	SeverityRisk = "risk"
)

// ModeTestFix limits the change to the tests named in Options.OnlyTests.
const ModeTestFix = "test_fix"

// Defaults applied when a threshold is zero. They match thresholds.yaml.
const (
	DefaultAssertionDensityLines = 12
	DefaultMutationScore         = 60
	DefaultMutationMinutesCap    = 10
	DefaultMutationSample        = 20
)

// AllChecks returns the check names in run order.
func AllChecks() []string {
	return []string{
		CheckAllowlist, CheckTestRemoved, CheckAssertionDensity, CheckSnapshots,
		CheckAntiPatterns, CheckScope, CheckMutation, CheckPostHocDiff,
	}
}

// PreCommitChecks is the subset the git pre-commit hook runs: everything that
// needs no test execution.
func PreCommitChecks() []string {
	out := make([]string, 0, 7)
	for _, name := range AllChecks() {
		if name != CheckMutation {
			out = append(out, name)
		}
	}
	return out
}

// Thresholds are the numeric limits of thresholds.yaml that integrity applies.
// A zero value means the default.
type Thresholds struct {
	// AssertionDensityLines: a test needs at least one assertion per this many body lines.
	AssertionDensityLines int `json:"assertionDensityLines,omitempty"`
	// MutationScore is the minimum percentage of mutants a test run must kill.
	MutationScore float64 `json:"mutationScore,omitempty"`
	// MutationMinutesCap bounds one mutation smoke run.
	MutationMinutesCap int `json:"mutationMinutesCap,omitempty"`
	// MutationSample bounds the mutants one run may try.
	MutationSample int `json:"mutationSample,omitempty"`
}

func (t Thresholds) withDefaults() Thresholds {
	if t.AssertionDensityLines <= 0 {
		t.AssertionDensityLines = DefaultAssertionDensityLines
	}
	if t.MutationScore <= 0 {
		t.MutationScore = DefaultMutationScore
	}
	if t.MutationMinutesCap <= 0 {
		t.MutationMinutesCap = DefaultMutationMinutesCap
	}
	if t.MutationSample <= 0 {
		t.MutationSample = DefaultMutationSample
	}
	return t
}

// Amendment lets a ticket change an existing test on purpose. A finding about
// Test is excused only when Reason is not empty.
type Amendment struct {
	Test   string `json:"test"`
	Reason string `json:"reason"`
}

// Options is everything Check needs besides the workspace and the diff.
type Options struct {
	// WriteScope and OnlyTests are the port-level options.
	common.IntegrityOptions
	// SkillOutputPaths are the selected skills' outputPaths; they extend WriteScope.Allow.
	SkillOutputPaths []string   `json:"skillOutputPaths,omitempty"`
	Thresholds       Thresholds `json:"thresholds"`
	// Mode is "" or ModeTestFix.
	Mode string `json:"mode,omitempty"`
	// ScopeFiles lists the files a test_fix may change. Empty: the files that define OnlyTests.
	ScopeFiles []string `json:"scopeFiles,omitempty"`
	// Amend lists the tests the ticket amends on purpose, each with a reason.
	Amend []Amendment `json:"amend,omitempty"`
	// CaseKind and SnapshotApproval together allow snapshot baseline changes:
	// the case kind must be "visual" and the approval recorded.
	CaseKind         string `json:"caseKind,omitempty"`
	SnapshotApproval bool   `json:"snapshotApproval,omitempty"`
	// BaseRef is the commit the change started from (default HEAD). post_hoc_diff
	// needs it unless Staged is set.
	BaseRef string `json:"baseRef,omitempty"`
	// HeadRef is the commit the change ended at. Empty: the working tree.
	HeadRef string `json:"headRef,omitempty"`
	// Staged checks the index against HEAD, as the pre-commit hook does.
	Staged bool `json:"staged,omitempty"`
	// Files supplies before and after contents; nil reads git and the workspace.
	Files FileSource `json:"-"`
	// Mutation runs the mutation smoke; nil makes the mutation check fail closed
	// when a test file changed.
	Mutation MutationRunner `json:"-"`
	// MutationTargets are the production files the new tests target. Empty: the
	// file next to each changed test.
	MutationTargets []string `json:"mutationTargets,omitempty"`
	// SessionLog is a JSON-lines tool log; denied writes in it land in Report.DeniedWrites.
	SessionLog string `json:"sessionLog,omitempty"`
	// Checks selects checks by name. Empty runs all eight.
	Checks []string `json:"checks,omitempty"`
}

// CheckResult is the outcome of one check.
type CheckResult struct {
	Name     string   `json:"name"`
	Passed   bool     `json:"passed"`
	Severity string   `json:"severity,omitempty"`
	Details  []string `json:"details"`
}

// DeniedWrite is a write the sandbox's policy refused, read from the session log.
type DeniedWrite struct {
	Path   string `json:"path"`
	Tool   string `json:"tool,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Report is the outcome of Check. It feeds Verdict.integrity[].
type Report struct {
	Passed       bool          `json:"passed"`
	Checks       []CheckResult `json:"checks"`
	DeniedWrites []DeniedWrite `json:"denied_writes"`
}

// Failed returns the checks that did not pass.
func (r Report) Failed() []CheckResult {
	var out []CheckResult
	for _, c := range r.Checks {
		if !c.Passed {
			out = append(out, c)
		}
	}
	return out
}

// Common converts the report to the port type.
func (r Report) Common() common.IntegrityReport {
	out := common.IntegrityReport{Passed: r.Passed, Checks: make([]common.IntegrityCheck, 0, len(r.Checks))}
	for _, c := range r.Checks {
		details := strings.Join(c.Details, "; ")
		if !c.Passed && c.Severity == SeverityRisk {
			details = "risk: " + details
		}
		out.Checks = append(out.Checks, common.IntegrityCheck{Check: c.Name, Passed: c.Passed, Details: details})
	}
	return out
}

func pass(name string, details ...string) CheckResult {
	return CheckResult{Name: name, Passed: true, Details: nonNil(details)}
}

func fail(name, severity string, details []string) CheckResult {
	return CheckResult{Name: name, Severity: severity, Details: nonNil(details)}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
