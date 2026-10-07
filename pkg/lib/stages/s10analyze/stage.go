package s10analyze

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

// BundleName is the bundle file of the verdict.
const BundleName = "10-verdict.json"

// Options wire the stage. Only Store is required.
type Options struct {
	// Store persists qa_verdicts and qa_run_cases and reads the previous pass.
	Store verdict.Store
	// Analyst decides product versus test_defect. Nil builds a ModelAnalyst
	// over the run's Models port.
	Analyst Analyst
	// Thresholds returns the effective thresholds of a project. Nil uses verdict.DefaultThresholds.
	Thresholds func(ctx context.Context, projectID string) (common.Thresholds, error)
	// ApprovedRisks returns the decided approvals of a run. ports.Approvals has
	// no list call, so the composition root supplies one. Nil means none.
	ApprovedRisks func(ctx context.Context, projectID, runID string) ([]common.Approval, error)
	// Environments lists the project's environments, for the timeout-to-env-URL rule.
	Environments func(ctx context.Context, projectID string) ([]common.Environment, error)
	// FlakeHistory returns the flake score of a test and the failure signatures seen before.
	FlakeHistory func(ctx context.Context, projectID, testID string) (score float64, signatures []string, err error)
	// Severity overrides the severity of a gate by name.
	Severity map[string]common.GateSeverity
}

// Stage is stage S10. It implements pipeline.Stage.
type Stage struct{ opts Options }

var _ pipeline.Stage = (*Stage)(nil)

// New returns the S10 stage.
func New(opts Options) (*Stage, error) {
	if opts.Store == nil {
		return nil, errors.New("s10analyze: a verdict store is required")
	}
	return &Stage{opts: opts}, nil
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS10 }

// Run implements pipeline.Stage. It always reports status ok, even for a FAIL
// verdict: the overall is the product of the stage, S11 decides what happens next.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	run := rc.Run
	g, err := s.gather(ctx, rc)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	analystCost, err := s.classify(ctx, rc, g)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	in := g.in
	in.CostUsdMicros += analystCost

	if in.Previous, err = s.opts.Store.Previous(ctx, run.ProjectID, run.TicketRef, run.Pass); err != nil {
		return pipeline.StageOutput{}, err
	}
	res, err := verdict.Compute(in)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	if err := s.opts.Store.Save(ctx, run.ProjectID, res.Verdict, res.Rows); err != nil {
		return pipeline.StageOutput{}, err
	}
	if rc.Adapters.BundleWriter != nil {
		raw, err := json.Marshal(res.Verdict)
		if err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s10analyze: marshal verdict: %w", err)
		}
		if _, err := rc.Adapters.BundleWriter.PutStage(ctx, run.ID, BundleName, raw); err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s10analyze: write %s: %w", BundleName, err)
		}
	}
	record(ctx, res.Verdict)
	rc.Logger.Info().Str("overall", string(res.Verdict.Overall)).Int("acs", len(res.Verdict.PerAC)).
		Int("gates", len(res.Verdict.Gates)).Interface("classification", res.Verdict.Classification).
		Int("note_issues", len(res.NoteIssues)).Msg("s10 verdict computed")
	return pipeline.StageOutput{Output: res.Verdict, CostUSDMicros: analystCost}, nil
}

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

// gathered is the verdict input with the stage outputs it was built from.
type gathered struct {
	in   verdict.Input
	plan common.PlanOutput
	exec common.ExecutionResult
}

// gather builds the verdict input from the ticket and the outputs of S06, S08 and S09.
func (s *Stage) gather(ctx context.Context, rc *pipeline.RunContext) (*gathered, error) {
	run := rc.Run
	if rc.Ticket == nil {
		return nil, fmt.Errorf("s10analyze: run %s has no normalized ticket", run.ID)
	}
	var plan common.PlanOutput
	if err := rc.DecodeOutput(common.StageS06, &plan); err != nil {
		return nil, fmt.Errorf("s10analyze: %w", err)
	}
	var exec common.ExecutionResult
	if _, ok := rc.Output(common.StageS09); ok {
		if err := rc.DecodeOutput(common.StageS09, &exec); err != nil {
			return nil, fmt.Errorf("s10analyze: %w", err)
		}
	}
	var auth common.AuthoringResult
	if _, ok := rc.Output(common.StageS08); ok {
		if err := rc.DecodeOutput(common.StageS08, &auth); err != nil {
			return nil, fmt.Errorf("s10analyze: %w", err)
		}
	}

	th := verdict.DefaultThresholds()
	if s.opts.Thresholds != nil {
		var err error
		if th, err = s.opts.Thresholds(ctx, run.ProjectID); err != nil {
			return nil, fmt.Errorf("s10analyze: thresholds: %w", err)
		}
	}
	measured, err := loadMeasurements(ctx, rc.Adapters.Evidence, exec.Suites)
	if err != nil {
		return nil, err
	}
	required, err := s.requiredEvidence(ctx, rc)
	if err != nil {
		return nil, err
	}

	in := verdict.Input{
		RunID: run.ID, ProjectID: run.ProjectID, TicketRef: run.TicketRef, Pass: run.Pass,
		ACs: rc.Ticket.AcceptanceCriteria, Cases: plan.Plan.Cases, RTM: plan.Plan.RTM,
		Thresholds: th, Measured: measured, Severity: s.opts.Severity, Labels: rc.Ticket.Labels,
		Integrity: auth.Integrity, CostUsdMicros: auth.CostUsdMicros + exec.CostUsdMicros,
		Assumptions: assumptions(plan.Clarification),
	}
	in.Tests, in.Artifacts, in.Reports = flatten(exec.Suites, required)
	for _, su := range exec.Suites {
		if su.Status == common.TestStatusSkipped {
			in.BudgetStopped = true
		}
	}
	if rc.Adapters.Budget != nil {
		if berr := rc.Adapters.Budget.Check(ctx, run.ID); errors.Is(berr, ports.ErrBudgetExceeded) {
			in.BudgetStopped = true
		} else if berr != nil {
			return nil, fmt.Errorf("s10analyze: budget check: %w", berr)
		}
	}
	if s.opts.ApprovedRisks != nil {
		if in.Approvals, err = s.opts.ApprovedRisks(ctx, run.ProjectID, run.ID); err != nil {
			return nil, fmt.Errorf("s10analyze: approvals: %w", err)
		}
	}
	return &gathered{in: in, plan: plan, exec: exec}, nil
}

func assumptions(c *common.ClarificationRequest) []string {
	if c == nil || c.Status != common.ClarificationStatusAssumed {
		return nil
	}
	var out []string
	for _, q := range c.Questions {
		out = append(out, fmt.Sprintf("Q%d assumed: %s", q.N, q.Text))
	}
	return out
}

// requiredEvidence maps a skill key to the evidence kinds its rules require.
func (s *Stage) requiredEvidence(ctx context.Context, rc *pipeline.RunContext) (map[string][]string, error) {
	out := map[string][]string{}
	if rc.Adapters.Skills == nil {
		return out, nil
	}
	skills, err := rc.Adapters.Skills.ForProject(ctx, rc.Run.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("s10analyze: skills: %w", err)
	}
	for _, sk := range skills {
		out[sk.Key] = sk.EvidenceRules.Required
	}
	return out, nil
}

var reportKinds = []string{"api", "a11y", "perf", "security", "voice"}

func reportName(kind string) string {
	k := strings.TrimPrefix(kind, "report-")
	for _, r := range reportKinds {
		if k == r {
			return r
		}
	}
	return ""
}

// flatten lists the tests of every suite with the evidence their skill still
// lacks, the evidence keys of the run and the specialised report keys.
func flatten(suites []common.SuiteResult, required map[string][]string) ([]verdict.Test, []string, map[string]string) {
	var tests []verdict.Test
	var artifacts []string
	var reports map[string]string
	for _, su := range suites {
		have := map[string]bool{}
		for _, a := range su.Artifacts {
			have[a.Kind] = true
			artifacts = append(artifacts, a.Key)
			if r := reportName(a.Kind); r != "" {
				if reports == nil {
					reports = map[string]string{}
				}
				reports[r] = a.Key
			}
		}
		var missing []string
		for _, kind := range required[su.SkillKey] {
			if !have[kind] {
				missing = append(missing, kind)
			}
		}
		for _, t := range su.Tests {
			tests = append(tests, verdict.Test{TestResult: t, SkillKey: su.SkillKey, MissingEvidence: missing})
		}
	}
	return tests, artifacts, reports
}

// classify sets the class, reasoning and note of every failed or flipped test
// and returns the analyst spend.
func (s *Stage) classify(ctx context.Context, rc *pipeline.RunContext, g *gathered) (int64, error) {
	in, plan, exec := &g.in, g.plan, g.exec
	th := in.Thresholds
	analyst := s.opts.Analyst
	if analyst == nil && rc.Adapters.Models != nil {
		analyst = ModelAnalyst{Models: rc.Adapters.Models}
	}
	cl := Classifier{Thresholds: th, Analyst: analyst}
	cases := map[string]common.TestCase{}
	for _, c := range plan.Plan.Cases {
		cases[c.ID] = c
	}
	texts := map[string]string{}
	for _, ac := range in.ACs {
		texts[ac.ID] = ac.Text
	}
	hosts, err := s.envHosts(ctx, rc.Run.ProjectID)
	if err != nil {
		return 0, err
	}
	var probes []common.EnvProbe
	probes = append(probes, exec.EnvProbes...)

	var total int64
	for i := range in.Tests {
		t := &in.Tests[i]
		if !t.NeedsClass() {
			continue
		}
		c := cases[t.CaseID]
		f := Facts{
			Test: t.TestResult, SkillKey: t.SkillKey, Environment: c.Environment, Probes: probes, EnvHosts: hosts,
			Evidence: labels(t.Evidence, in.Artifacts),
		}
		for _, id := range c.ACIDs {
			f.ACs = append(f.ACs, ACText{ID: id, Text: texts[id]})
		}
		if s.opts.FlakeHistory != nil {
			if f.FlakeScore, f.KnownSignatures, err = s.opts.FlakeHistory(ctx, rc.Run.ProjectID, t.ID); err != nil {
				return 0, fmt.Errorf("s10analyze: flake history of %s: %w", t.ID, err)
			}
		}
		out, err := cl.Classify(ctx, rc.Run.ID, f)
		if err != nil {
			return 0, fmt.Errorf("s10analyze: classify %s: %w", t.ID, err)
		}
		t.Class, t.Reasoning, t.Note = out.Class, out.Reasoning, out.Note
		total += out.CostUsdMicros
	}
	return total, nil
}

func (s *Stage) envHosts(ctx context.Context, projectID string) ([]string, error) {
	if s.opts.Environments == nil {
		return nil, nil
	}
	envs, err := s.opts.Environments(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("s10analyze: environments: %w", err)
	}
	var hosts []string
	for _, e := range envs {
		if u, err := url.Parse(e.BaseURL); err == nil && u.Host != "" {
			hosts = append(hosts, u.Host)
			if h := u.Hostname(); h != u.Host {
				hosts = append(hosts, h)
			}
		}
	}
	sort.Strings(hosts)
	return hosts, nil
}

func labels(keys ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, ks := range keys {
		for _, k := range ks {
			if l := path.Base(k); l != "" && l != "." && !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
		}
	}
	return out
}
