package s08author

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/harness"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
)

// DefaultConventions are the test conventions used when the repository has none.
const DefaultConventions = `- One test per acceptance criterion; the name carries the criterion.
- Tests are deterministic: no fixed sleeps, no network outside the sandbox.
- Use the repository's existing test helpers and fixtures before writing new ones.`

// StageOptions tunes the pipeline stage.
type StageOptions struct {
	// Repo is the repository the tests are authored in.
	Repo Repo
	// Skills reads SKILL.md, templates and examples.
	Skills SkillSource
	// Scope is the write scope used when the project config has none.
	Scope common.WriteScope
	// Conventions are the repository's test conventions; default DefaultConventions.
	Conventions string
	// TestFix returns the instruction and the only files a test_fix run may
	// change. Required when a run has mode test_fix.
	TestFix func(rc *pipeline.RunContext) (instruction string, scopeFiles []string, err error)
	// Forge returns the Forge target of the run, or nil for a standalone run.
	Forge func(rc *pipeline.RunContext) *Forge
}

// Stage is pipeline stage S08.
type Stage struct {
	worker *Worker
	opts   StageOptions
}

var _ pipeline.Stage = (*Stage)(nil)

// NewStage returns the S08 stage.
func NewStage(w *Worker, opts StageOptions) (*Stage, error) {
	if w == nil {
		return nil, errors.New("s08author: a worker is required")
	}
	if opts.Skills == nil {
		return nil, errors.New("s08author: a skill source is required")
	}
	if opts.Repo.URL == "" || opts.Repo.BaseBranch == "" {
		return nil, errors.New("s08author: the repository url and base branch are required")
	}
	return &Stage{worker: w, opts: opts}, nil
}

// ID implements pipeline.Stage.
func (s *Stage) ID() common.StageID { return common.StageS08 }

// Run implements pipeline.Stage: it works every authoring ticket of S07 in
// order on one pass branch and merges the results into one AuthoringResult. The
// first ticket that fails ends the stage.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	var tickets common.AuthoringTicketsOutput
	if err := rc.DecodeOutput(common.StageS07, &tickets); err != nil {
		return pipeline.StageOutput{}, err
	}
	var plan common.PlanOutput
	if err := rc.DecodeOutput(common.StageS06, &plan); err != nil {
		return pipeline.StageOutput{}, err
	}
	if len(tickets.Tickets) == 0 {
		return pipeline.StageOutput{
			Status: common.StageStatusSkipped, Reason: "no authoring tickets",
			Output: map[string]any{"reason": "no authoring tickets"},
		}, nil
	}
	manifests := map[string]common.SkillManifest{}
	if sk := rc.Adapters.Skills; sk != nil {
		list, err := sk.ForProject(ctx, rc.Run.ProjectID)
		if err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s08author: skills: %w", err)
		}
		for _, m := range list {
			manifests[m.Key] = m
		}
	}

	var instruction string
	var scopeFiles []string
	if rc.Run.Mode == common.RunModeTestFix {
		if s.opts.TestFix == nil {
			return stageFail(AuthoringResult{Outcome: OutcomeFail, Reason: ReasonTestFixScopeNeeds,
				Detail: "the run is test_fix but no instruction and scope were configured"}), nil
		}
		var err error
		if instruction, scopeFiles, err = s.opts.TestFix(rc); err != nil {
			return pipeline.StageOutput{}, err
		}
	}
	var forge *Forge
	if s.opts.Forge != nil {
		forge = s.opts.Forge(rc)
	}
	scope := s.opts.Scope
	if rc.Project != nil && rc.Project.WriteScope != nil {
		scope = *rc.Project.WriteScope
	}

	merged := AuthoringResult{
		FilesChanged: []string{}, TestsAdded: []string{}, TestsAmended: []string{}, Integrity: []common.IntegrityCheck{},
		Outcome: OutcomePass,
	}
	for i, t := range tickets.Tickets {
		in, err := s.input(ctx, rc, plan, t, manifests, scope)
		if err != nil {
			return pipeline.StageOutput{}, err
		}
		in.Instruction, in.ScopeFiles, in.Forge, in.Continue = instruction, scopeFiles, forge, i > 0
		res, err := s.worker.Author(ctx, in)
		if err != nil {
			return pipeline.StageOutput{}, err
		}
		merge(&merged, res.Output)
		s.worker.Cleanup(res)
		if res.Status != common.StageStatusOk {
			out := stageFail(merged)
			out.Reason = res.Output.Reason
			return out, nil
		}
	}
	return pipeline.StageOutput{Status: common.StageStatusOk, Output: merged, CostUSDMicros: merged.CostUsdMicros, Reason: merged.Reason}, nil
}

func stageFail(a AuthoringResult) pipeline.StageOutput {
	a.Outcome = OutcomeFail
	if a.FilesChanged == nil {
		a.FilesChanged, a.TestsAdded, a.TestsAmended = []string{}, []string{}, []string{}
	}
	if a.Integrity == nil {
		a.Integrity = []common.IntegrityCheck{}
	}
	return pipeline.StageOutput{Status: common.StageStatusFail, Output: a, CostUSDMicros: a.CostUsdMicros, Reason: a.Reason}
}

// merge folds the result of one authoring ticket into the stage result.
func merge(dst *AuthoringResult, src AuthoringResult) {
	dst.FilesChanged = uniqueSorted(append(dst.FilesChanged, src.FilesChanged...))
	dst.TestsAdded = uniqueSorted(append(dst.TestsAdded, src.TestsAdded...))
	dst.TestsAmended = uniqueSorted(append(dst.TestsAmended, src.TestsAmended...))
	dst.Integrity = append(dst.Integrity, src.Integrity...)
	dst.CostUsdMicros += src.CostUsdMicros
	dst.Reverted = uniqueSorted(append(dst.Reverted, src.Reverted...))
	dst.OpenQuestions = append(dst.OpenQuestions, src.OpenQuestions...)
	for _, v := range []struct {
		d *string
		s string
	}{
		{&dst.DiffKey, src.DiffKey}, {&dst.Branch, src.Branch}, {&dst.Commit, src.Commit}, {&dst.PRURL, src.PRURL}, {&dst.Detail, src.Detail},
	} {
		if v.s != "" {
			*v.d = v.s
		}
	}
	if src.Summary != "" {
		dst.Summary = strings.TrimSpace(dst.Summary + "\n" + src.Summary)
	}
	if src.Outcome == OutcomeFail || (src.Outcome == OutcomeRisk && dst.Outcome == OutcomePass) {
		dst.Outcome = src.Outcome
	}
	if src.Reason != "" && (dst.Reason == "" || src.Outcome == OutcomeFail) {
		dst.Reason = src.Reason
	}
}

// input builds the worker input of one authoring ticket from the S06 plan, the
// run and the project.
func (s *Stage) input(ctx context.Context, rc *pipeline.RunContext, plan common.PlanOutput, t common.TestAuthoringTicket, manifests map[string]common.SkillManifest, scope common.WriteScope) (Input, error) {
	want := map[string]bool{}
	for _, id := range t.Tests {
		want[id] = true
	}
	var cases []common.TestCase
	acs := map[string]bool{}
	for _, c := range plan.Plan.Cases {
		if len(want) == 0 || want[c.ID] {
			cases = append(cases, c)
			for _, ac := range c.ACIDs {
				acs[ac] = true
			}
		}
	}
	var steps []common.Step
	for _, st := range plan.Steps.Steps {
		if acs[st.ACID] {
			steps = append(steps, st)
		}
	}
	var bundles []harness.SkillBundle
	for _, key := range t.SkillKeys {
		m, ok := manifests[key]
		if !ok {
			return Input{}, fmt.Errorf("s08author: skill %q is not enabled for the project", key)
		}
		md, files, err := s.opts.Skills.Files(ctx, key)
		if err != nil {
			return Input{}, err
		}
		bundles = append(bundles, harness.SkillBundle{Manifest: m, SkillMD: md, Files: files})
	}
	conv := s.opts.Conventions
	if strings.TrimSpace(conv) == "" {
		conv = DefaultConventions
	}
	return Input{
		Run: *rc.Run, Ticket: t,
		Task: harness.TaskInput{
			TicketMarkdown: ticketMarkdown(rc, t),
			Cases:          cases, Steps: steps, Skills: bundles, Memory: rc.Memory, Conventions: conv,
		},
		Repo: s.opts.Repo, Scope: scope,
		PRBody:   planSummary(rc, plan, cases),
		StepsRev: plan.Steps.Revision,
	}, nil
}

func ticketMarkdown(rc *pipeline.RunContext, t common.TestAuthoringTicket) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Authoring ticket %s for %s\n\n", t.ID, rc.Run.TicketRef)
	if rc.Ticket != nil {
		fmt.Fprintf(&b, "%s\n\n", rc.Ticket.Summary)
		b.WriteString("## Acceptance criteria of the ticket\n\n")
		for _, ac := range rc.Ticket.AcceptanceCriteria {
			fmt.Fprintf(&b, "- %s: %s\n", ac.ID, ac.Text)
		}
		b.WriteString("\n")
	}
	b.WriteString("## Done when\n\n")
	for _, ac := range t.ACs {
		fmt.Fprintf(&b, "- %s\n", ac)
	}
	if len(t.Inputs) > 0 {
		b.WriteString("\n## Inputs\n\n")
		for _, in := range t.Inputs {
			fmt.Fprintf(&b, "- %s\n", in)
		}
	}
	if len(t.Outputs) > 0 {
		b.WriteString("\n## Write only these paths\n\n")
		for _, o := range t.Outputs {
			fmt.Fprintf(&b, "- %s\n", o)
		}
	}
	return b.String()
}

func planSummary(rc *pipeline.RunContext, plan common.PlanOutput, cases []common.TestCase) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Test plan for %s, pass %d: %d case(s).\n", rc.Run.TicketRef, rc.Run.Pass, len(cases))
	for _, c := range cases {
		fmt.Fprintf(&b, "- %s (%s): %s\n", c.ID, strings.Join(c.ACIDs, ", "), c.Target)
	}
	if len(plan.Plan.ExitCriteria) > 0 {
		b.WriteString("\nExit criteria: " + strings.Join(plan.Plan.ExitCriteria, "; ") + "\n")
	}
	return b.String()
}
