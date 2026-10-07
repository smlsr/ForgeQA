package s10analyze

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Bundle file names written by the stage.
const (
	// BundleVerdict is 10-verdict.json, byte-identical to verdict.json.
	BundleVerdict = "10-verdict.json"
	// BundleDiff is the full pass diff, which carries more than verdict.deltas.
	BundleDiff = "10-verdict-diff.json"
	// bundleExecution is the bundle file of the S09 output; notes may cite it.
	bundleExecution = "09-execution.json"
)

// Deps are the collaborators of the stage. Store and Source are required;
// Models and Bundle default to the ports of the run.
type Deps struct {
	// Models is the model router; defaults to rc.Adapters.Models.
	Models ports.Models
	// Bundle writes the run bundle; defaults to rc.Adapters.BundleWriter.
	Bundle ports.BundleWriter
	// Store persists qa_verdicts and qa_run_cases.status.
	Store Store
	// Source reads thresholds, measurements, approved risks and the previous pass.
	Source Source
}

// Options tune the stage.
type Options struct {
	// Prompt overrides the embedded qa-analyst prompt.
	Prompt string
}

// Stage is S10. It implements pipeline.Stage.
type Stage struct {
	deps Deps
	opts Options
}

var _ pipeline.Stage = (*Stage)(nil)

// New builds the stage and reports every missing required collaborator.
func New(deps Deps, opts Options) (*Stage, error) {
	var missing []string
	if deps.Store == nil {
		missing = append(missing, "Store")
	}
	if deps.Source == nil {
		missing = append(missing, "Source")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("s10analyze: missing dependencies: %s", strings.Join(missing, ", "))
	}
	return &Stage{deps: deps, opts: opts}, nil
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS10 }

type scope struct {
	acs     []string
	texts   map[string]string
	plan    common.TestPlan
	exec    common.ExecutionResult
	authors common.AuthoringResult
}

// Run implements pipeline.Stage.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	sc := s.readStages(rc)
	facts, err := s.deps.Source.Facts(ctx, rc)
	if err != nil {
		return pipeline.StageOutput{}, fmt.Errorf("s10analyze: facts: %w", err)
	}

	classes, notes, cost, budgetStopped, err := s.classify(ctx, rc, sc, facts)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	runCost := facts.CostUsdMicros
	if runCost == 0 {
		runCost = rc.Run.CostUsdMicros
	}
	in := verdict.Input{
		RunID: rc.Run.ID, ProjectID: rc.Run.ProjectID, TicketRef: rc.Run.TicketRef, Pass: rc.Run.Pass,
		ACs: sc.acs, Cases: sc.plan.Cases, RTM: sc.plan.RTM, Suites: sc.exec.Suites, Classes: classes,
		Thresholds: facts.Thresholds, Measurements: facts.Measurements, Labels: facts.Labels, Severity: facts.Severity,
		EvidenceRules: facts.EvidenceRules, Integrity: sc.authors.Integrity, Accepted: facts.AcceptedRisks,
		BudgetStopped: facts.BudgetStopped || budgetStopped, Assumptions: facts.Assumptions, Previous: facts.Previous,
		CostUsdMicros: runCost + cost, Reports: facts.Reports, AnalystNotes: notes, EvidenceNames: []string{bundleExecution},
	}
	res := verdict.Compute(in)
	v := res.Verdict
	for ac, nerr := range res.NoteErrors {
		rc.Logger.Warn().Str("ac_id", ac).Err(nerr).Msg("analyst_note_rejected")
	}

	if err := s.persist(ctx, rc, v, res.Diff); err != nil {
		return pipeline.StageOutput{}, err
	}
	record(ctx, v)
	rc.Logger.Info().Str("overall", string(v.Overall)).Int("acs", len(v.PerAC)).Int("gates", len(v.Gates)).
		Int("classified", len(classes)).Int64("cost_usd_micros", cost).Msg("verdict_computed")
	return pipeline.StageOutput{Output: v, CostUSDMicros: cost}, nil
}

// readStages decodes what S06, S08 and S09 left. A stage that did not run
// leaves its part empty; the verdict then reports RISK instead of failing S10.
func (s *Stage) readStages(rc *pipeline.RunContext) scope {
	var sc scope
	var s06 struct {
		Plan common.TestPlan `json:"plan"`
	}
	if err := rc.DecodeOutput(common.StageS06, &s06); err == nil {
		sc.plan = s06.Plan
	} else {
		rc.Logger.Warn().Msg("no S06 plan, every criterion will be RISK")
	}
	if err := rc.DecodeOutput(common.StageS09, &sc.exec); err != nil {
		rc.Logger.Warn().Msg("no S09 execution result, every criterion will be RISK")
	}
	_ = rc.DecodeOutput(common.StageS08, &sc.authors)
	sc.acs, sc.texts = scopeACs(rc.Ticket, sc.plan)
	return sc
}

// scopeACs lists the in-scope criteria: the ticket's, minus proposed and
// declined ones; without a ticket, the criteria the plan covers.
func scopeACs(t *common.Ticket, plan common.TestPlan) ([]string, map[string]string) {
	texts := map[string]string{}
	var ids []string
	if t != nil {
		for _, ac := range t.AcceptanceCriteria {
			if slices.Contains(ac.Tags, "proposed") || slices.Contains(ac.Tags, "declined") {
				continue
			}
			ids = append(ids, ac.ID)
			texts[ac.ID] = ac.Text
		}
	}
	if len(ids) > 0 {
		return ids, texts
	}
	for _, c := range plan.Cases {
		for _, id := range c.ACIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	for _, e := range plan.RTM {
		if !slices.Contains(ids, e.ACID) {
			ids = append(ids, e.ACID)
		}
	}
	return ids, texts
}

// classify gives every problem test a class: rules first, the analyst for what
// remains. It returns the classes, the analyst's per-criterion notes and the
// analyst's cost. budgetStopped is true when the analyst could not run for
// lack of budget.
func (s *Stage) classify(ctx context.Context, rc *pipeline.RunContext, sc scope, facts Facts) (map[string]verdict.Classified, map[string]string, int64, bool, error) {
	cases := map[string]common.TestCase{}
	for _, c := range sc.plan.Cases {
		cases[c.ID] = c
	}
	probeFailed := map[string]bool{}
	for _, p := range sc.exec.EnvProbes {
		if !p.OK {
			probeFailed[p.Environment] = true
		}
	}

	classes := map[string]verdict.Classified{}
	var ambiguous []Ambiguous
	for _, su := range sc.exec.Suites {
		for _, t := range su.Tests {
			if !verdict.Problem(t) {
				continue
			}
			c := cases[t.CaseID]
			log, err := s.deps.Source.FailureLog(ctx, rc, t)
			if err != nil {
				rc.Logger.Warn().Str("test_id", t.ID).Err(err).Msg("failure_log_unavailable")
			}
			f := verdict.Failure{
				Test: t, SkillKey: su.SkillKey, Log: redact.String(log), FlakeScore: facts.FlakeScores[t.ID],
				EnvProbeFailed: c.Environment != "" && probeFailed[c.Environment],
			}
			if got, ok := verdict.Classify(f, facts.Thresholds); ok {
				classes[t.ID] = got
				continue
			}
			ambiguous = append(ambiguous, Ambiguous{Failure: f, CaseID: t.CaseID, ACIDs: acsOf(c, sc.plan.RTM, t.CaseID)})
		}
	}
	if len(ambiguous) == 0 {
		return classes, nil, 0, false, nil
	}

	models := s.deps.Models
	if models == nil {
		models = rc.Adapters.Models
	}
	if models == nil {
		return addFallbacks(classes, ambiguous, "analyst_unavailable: no model router"), nil, 0, false, nil
	}
	acs := make([]ACText, 0, len(sc.acs))
	for _, id := range sc.acs {
		acs = append(acs, ACText{ID: id, Text: sc.texts[id]})
	}
	analyst := Analyst{Models: models, Prompt: s.opts.Prompt, RunID: rc.Run.ID}
	an, err := analyst.Analyze(ctx, acs, ambiguous, artifactNames(sc.exec))
	switch {
	case err == nil:
		for id, c := range an.Classes {
			classes[id] = c
		}
		return classes, an.Notes, an.CostUsdMicros, false, nil
	case ctx.Err() != nil:
		return nil, nil, 0, false, ctx.Err()
	case errors.Is(err, ports.ErrBudgetExceeded):
		rc.Logger.Warn().Msg("analyst_budget_exceeded")
		return addFallbacks(classes, ambiguous, "analyst_unavailable: budget_exceeded"), nil, an.CostUsdMicros, true, nil
	default:
		rc.Logger.Warn().Err(err).Msg("analyst_unavailable")
		reason := "analyst_unavailable: error"
		if errors.Is(err, ports.ErrInvalidJSON) {
			reason = "analyst_unavailable: invalid_json"
		}
		return addFallbacks(classes, ambiguous, reason), nil, an.CostUsdMicros, false, nil
	}
}

func addFallbacks(classes map[string]verdict.Classified, ambiguous []Ambiguous, reason string) map[string]verdict.Classified {
	for _, a := range ambiguous {
		classes[a.Failure.Test.ID] = fallback(a.Failure.Test.ID, reason)
	}
	return classes
}

func acsOf(c common.TestCase, rtm []common.RTMEntry, caseID string) []string {
	ids := slices.Clone(c.ACIDs)
	for _, e := range rtm {
		if slices.Contains(e.CaseIDs, caseID) && !slices.Contains(ids, e.ACID) {
			ids = append(ids, e.ACID)
		}
	}
	return ids
}

// artifactNames lists the labels of the run's evidence, plus the bundle file of
// the execution, for the analyst to cite.
func artifactNames(exec common.ExecutionResult) []string {
	var arts []common.ArtifactRef
	for _, su := range exec.Suites {
		arts = append(arts, su.Artifacts...)
	}
	return append(verdict.ArtifactNames(arts), bundleExecution)
}

func (s *Stage) persist(ctx context.Context, rc *pipeline.RunContext, v common.Verdict, diff *verdict.Diff) error {
	bundle := s.deps.Bundle
	if bundle == nil {
		bundle = rc.Adapters.BundleWriter
	}
	if bundle == nil {
		return errors.New("s10analyze: no bundle writer")
	}
	if err := s.deps.Store.SaveVerdict(ctx, rc.Run.ProjectID, v); err != nil {
		return err
	}
	if err := s.deps.Store.SetCaseStatuses(ctx, rc.Run.ProjectID, rc.Run.ID, v.PerAC); err != nil {
		return err
	}
	body, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("s10analyze: marshal verdict: %w", err)
	}
	if _, err := bundle.PutStage(ctx, rc.Run.ID, BundleVerdict, body); err != nil {
		return fmt.Errorf("s10analyze: write %s: %w", BundleVerdict, err)
	}
	if diff == nil {
		return nil
	}
	body, err = json.Marshal(diff)
	if err != nil {
		return fmt.Errorf("s10analyze: marshal diff: %w", err)
	}
	if _, err := bundle.PutStage(ctx, rc.Run.ID, BundleDiff, body); err != nil {
		return fmt.Errorf("s10analyze: write %s: %w", BundleDiff, err)
	}
	return nil
}

// record counts the classifications and the failed integrity checks.
func record(ctx context.Context, v common.Verdict) {
	for class, n := range v.Classification {
		otel.Counter("forgeqa_classification_total").Add(ctx, int64(n), otel.Labels{"class": class})
	}
	for _, c := range v.Integrity {
		if !c.Passed {
			otel.Counter("forgeqa_integrity_failures_total").Add(ctx, 1, otel.Labels{"check": c.Check})
		}
	}
}
