package s08author

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/harness"
)

// Failure reasons of a stage result.
const (
	ReasonNoResult          = "no_result"
	ReasonBadResult         = "bad_result"
	ReasonHarnessFailed     = "harness_failed"
	ReasonWriteScope        = "write_scope_violation"
	ReasonIntegrity         = "integrity_failed"
	ReasonSubsetFailed      = "subset_failed"
	ReasonNoChanges         = "no_changes"
	ReasonNoWriteScope      = "no_write_scope"
	ReasonInvalidTask       = "invalid_task"
	ReasonUnreadableChange  = "unreadable_change"
	ReasonCommitFailed      = "commit_failed"
	ReasonPushFailed        = "push_failed"
	ReasonPRFailed          = "pr_failed"
	ReasonScopeReverted     = "scope_violation_reverted"
	ReasonTestFixScopeNeeds = "test_fix_scope_missing"
)

// Outcome is how the authoring turned out, ahead of the stage status.
type Outcome string

// Outcomes. Pass and Risk are stage status ok; Fail is stage status fail.
const (
	OutcomePass Outcome = "pass"
	OutcomeRisk Outcome = "risk"
	OutcomeFail Outcome = "fail"
)

// AuthoringResult is the S08 output (schemas/stage-S08.json) plus the fields
// the later stages and the console read.
type AuthoringResult struct {
	DiffKey       string                  `json:"diffKey,omitempty"`
	FilesChanged  []string                `json:"filesChanged"`
	TestsAdded    []string                `json:"testsAdded"`
	TestsAmended  []string                `json:"testsAmended"`
	Integrity     []common.IntegrityCheck `json:"integrity"`
	CostUsdMicros int64                   `json:"costUsdMicros"`

	Outcome       Outcome  `json:"outcome"`
	Reason        string   `json:"reason,omitempty"`
	Detail        string   `json:"detail,omitempty"`
	Summary       string   `json:"summary,omitempty"`
	OpenQuestions []string `json:"openQuestions,omitempty"`
	Branch        string   `json:"branch,omitempty"`
	Commit        string   `json:"commit,omitempty"`
	PRURL         string   `json:"prUrl,omitempty"`
	Reverted      []string `json:"reverted,omitempty"`
}

// Result is what Worker.Author returns for one authoring ticket.
type Result struct {
	// Status is ok for pass and risk, fail otherwise.
	Status common.StageStatus
	Output AuthoringResult
	// Patch is the authored diff, without the harness' own files.
	Patch string
	// Workdir is the checkout the change was applied to. The caller removes it
	// with Worker.Cleanup once it is done reading it.
	Workdir string
}

// Repo names the repository the tests are authored in.
type Repo struct {
	// URL is the clone URL, without credentials.
	URL string
	// BaseBranch is the branch the QA branch starts from and the PR targets.
	BaseBranch string
	// Ref is the commit or branch to author against; empty means BaseBranch.
	Ref string
}

// Forge makes the worker push to an existing run branch instead of opening a PR.
type Forge struct {
	// RunBranch is the branch the run already has.
	RunBranch string
	// PRID is the run's pull request on the SCM; the worker comments the plan
	// summary on it.
	PRID string
}

// Input is one authoring ticket to work.
type Input struct {
	Run common.Run
	// Ticket is the S07 work order.
	Ticket common.TestAuthoringTicket
	// Task carries the ticket text, plan cases, steps, skills, memory and
	// conventions. The worker fills the allowed paths and the test_fix fields.
	Task harness.TaskInput
	Repo Repo
	// Scope is the project's write scope. The worker adds the skills' output paths.
	Scope common.WriteScope
	// Instruction and ScopeFiles are set in test_fix mode: only ScopeFiles may change.
	Instruction string
	ScopeFiles  []string
	// PRBody is the plan summary written to the pull request.
	PRBody string
	// StepsRev is the revision of the step set the tests implement.
	StepsRev int
	// Forge is set when the run belongs to a Forge dispatch.
	Forge *Forge
	// Continue makes the worker add its commit to the pass branch an earlier
	// authoring ticket of the same run already pushed.
	Continue bool
}

// TestFix reports whether the input is a test_fix run.
func (in Input) TestFix() bool { return in.Run.Mode == common.RunModeTestFix }

// Branch is the branch the authored tests are committed to.
func (in Input) Branch() string {
	if in.Forge != nil && in.Forge.RunBranch != "" {
		return in.Forge.RunBranch
	}
	return "qa/" + in.Run.TicketRef + "/pass" + itoa(in.Run.Pass)
}
