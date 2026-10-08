package s09execute

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runners"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

// DefaultRetries is how many times a failing test is re-run when no thresholds are injected.
const DefaultRetries = 2

// Workspace says which repository and ref a suite runs on.
type Workspace struct {
	// RepoURL is the repository the sandbox clones.
	RepoURL string
	// Ref is the commit to check out. Empty uses the run's commit, then its branch.
	Ref string
}

// Options wire the stage. The zero value is usable; an injected function that
// is nil means the feature is off.
type Options struct {
	// Environments lists the project's environments (qa_environments).
	Environments func(ctx context.Context, projectID string) ([]common.Environment, error)
	// Thresholds returns the effective thresholds of a project. Nil keeps
	// DefaultRetries and no other threshold.
	Thresholds func(ctx context.Context, projectID string) (common.Thresholds, error)
	// Workspace returns the repository of the run. Nil leaves the sandbox
	// spec without a RepoURL and uses the run's commit as ref.
	Workspace func(ctx context.Context, rc *pipeline.RunContext) (Workspace, error)
	// Diff returns the patch of the run (the S03 diff) that coverage of changed
	// lines is computed against. Nil means no changed-line coverage.
	Diff func(ctx context.Context, rc *pipeline.RunContext) (common.DiffResult, error)
	// Regression returns the cases a regression run adds to the plan: the
	// selection of the plan pins. Nil adds none.
	Regression func(ctx context.Context, rc *pipeline.RunContext) ([]common.TestCase, error)
	// HTTP probes health-check URLs. Nil uses a client with a 10 s timeout.
	HTTP *http.Client
	// Concurrency is how many suites run at once. Zero means one. A skill's
	// own execution.parallelism caps its suites further.
	Concurrency int
	// CostMicrosPerSecond prices the wall time of a suite, in USD micros. Zero
	// means a suite costs nothing; sandbox spend is ledgered by the sandbox itself.
	CostMicrosPerSecond int64
	// SandboxEnv is added to the environment of every command a suite runs, for
	// settings such as caches and proxies. It never carries secrets.
	SandboxEnv map[string]string
	// Now returns the current time. Nil uses time.Now.
	Now func() time.Time
}

// Stage is stage S09. It implements pipeline.Stage.
type Stage struct{ opts Options }

var _ pipeline.Stage = (*Stage)(nil)

// New returns the S09 stage.
func New(opts Options) *Stage {
	if opts.HTTP == nil {
		opts.HTTP = &http.Client{Timeout: 10 * time.Second}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Stage{opts: opts}
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS09 }

// Run implements pipeline.Stage. A suite that cannot run or cannot prove its
// result is a suite status, never a stage failure; only a broken port (evidence
// store, ledger, budget) or a cancelled context fails the stage.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	run := rc.Run
	d := rc.Adapters
	if d.Sandbox == nil || d.Evidence == nil || d.Skills == nil {
		return pipeline.StageOutput{}, errors.New("s09execute: the sandbox, evidence and skills ports are required")
	}
	var plan common.PlanOutput
	if err := rc.DecodeOutput(common.StageS06, &plan); err != nil {
		return pipeline.StageOutput{}, fmt.Errorf("s09execute: %w", err)
	}
	th := common.Thresholds{Retries: DefaultRetries}
	if s.opts.Thresholds != nil {
		var err error
		if th, err = s.opts.Thresholds(ctx, run.ProjectID); err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s09execute: thresholds: %w", err)
		}
	}
	manifests, err := d.Skills.ForProject(ctx, run.ProjectID)
	if err != nil {
		return pipeline.StageOutput{}, fmt.Errorf("s09execute: skills: %w", err)
	}
	catalog := make(map[string]common.SkillManifest, len(manifests))
	for _, m := range manifests {
		catalog[m.Key] = m
	}
	var envs []common.Environment
	if s.opts.Environments != nil {
		if envs, err = s.opts.Environments(ctx, run.ProjectID); err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s09execute: environments: %w", err)
		}
	}
	cases := append([]common.TestCase(nil), plan.Plan.Cases...)
	if s.opts.Regression != nil {
		extra, err := s.opts.Regression(ctx, rc)
		if err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s09execute: regression selection: %w", err)
		}
		cases = append(cases, extra...)
	}
	ex := &execution{s: s, rc: rc, th: th}
	if err := ex.prepare(ctx); err != nil {
		return pipeline.StageOutput{}, err
	}

	m := buildMatrix(cases, catalog, envs, plan.Plan.Environments)
	results, err := ex.runAll(ctx, m.groups)
	if err != nil {
		return pipeline.StageOutput{}, err
	}

	out := Result{Risks: m.risks}
	var index []IndexEntry
	for _, r := range results {
		out.Suites = append(out.Suites, r.suite)
		out.EnvProbes = append(out.EnvProbes, r.probes...)
		out.CostUsdMicros += r.cost
		out.BudgetStopped = out.BudgetStopped || r.budgetStopped
		index = append(index, r.index...)
	}
	if err := s.writeBundle(ctx, rc, out, index); err != nil {
		return pipeline.StageOutput{}, err
	}
	record(ctx, run.ProjectID, out)
	rc.Logger.Info().Int("suites", len(out.Suites)).Int("probes", len(out.EnvProbes)).
		Bool("budget_stopped", out.BudgetStopped).Int("risks", len(out.Risks)).Msg("s09 executed")
	return pipeline.StageOutput{Output: out, CostUSDMicros: out.CostUsdMicros}, nil
}

func record(ctx context.Context, projectID string, out Result) {
	for _, su := range out.Suites {
		otel.Counter("forgeqa_skill_executions_total").Add(ctx, 1, otel.Labels{"skill_key": su.SkillKey, "status": string(su.Status)})
		otel.Histogram("forgeqa_skill_duration_ms").Record(ctx, float64(su.DurationMs), otel.Labels{"skill_key": su.SkillKey})
		for _, a := range su.Artifacts {
			otel.Counter("forgeqa_evidence_bytes_total").Add(ctx, a.Bytes, otel.Labels{"kind": a.Kind})
		}
	}
	if out.BudgetStopped {
		otel.Counter("forgeqa_budget_stops_total").Add(ctx, 1, otel.Labels{"project_id": projectID})
	}
}

func (s *Stage) writeBundle(ctx context.Context, rc *pipeline.RunContext, out Result, index []IndexEntry) error {
	w := rc.Adapters.BundleWriter
	if w == nil {
		return nil
	}
	if index == nil {
		index = []IndexEntry{}
	}
	for name, v := range map[string]any{BundleName: out, ArtifactsBundleName: index} {
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("s09execute: marshal %s: %w", name, err)
		}
		if _, err := w.PutStage(ctx, rc.Run.ID, name, raw); err != nil {
			return fmt.Errorf("s09execute: write %s: %w", name, err)
		}
	}
	return nil
}

// execution is the state of one stage run.
type execution struct {
	s       *Stage
	rc      *pipeline.RunContext
	th      common.Thresholds
	changed runners.ChangedLines
	ws      Workspace
}

// groupResult is what one group hands back to the stage.
type groupResult struct {
	suite         Suite
	probes        []common.EnvProbe
	index         []IndexEntry
	cost          int64
	budgetStopped bool
}

func (ex *execution) prepare(ctx context.Context) error {
	run := ex.rc.Run
	if ex.s.opts.Workspace != nil {
		ws, err := ex.s.opts.Workspace(ctx, ex.rc)
		if err != nil {
			return fmt.Errorf("s09execute: workspace: %w", err)
		}
		ex.ws = ws
	}
	if ex.ws.Ref == "" && run.Ref != nil {
		ex.ws.Ref = run.Ref.Commit
		if ex.ws.Ref == "" {
			ex.ws.Ref = run.Ref.Branch
		}
	}
	if ex.s.opts.Diff != nil {
		diff, err := ex.s.opts.Diff(ctx, ex.rc)
		if err != nil {
			return fmt.Errorf("s09execute: diff: %w", err)
		}
		ex.changed = runners.ParseChangedLines(diff.Patch)
	}
	return nil
}

// runAll runs the groups in matrix order, at most Concurrency at once and at
// most execution.parallelism per skill, and returns one result per group in
// matrix order. The budget is checked before each executable group starts.
func (ex *execution) runAll(ctx context.Context, groups []*group) ([]groupResult, error) {
	results := make([]groupResult, len(groups))
	errs := make([]error, len(groups))
	conc := max(ex.s.opts.Concurrency, 1)
	global := make(chan struct{}, conc)
	perSkill := map[string]chan struct{}{}
	var wg sync.WaitGroup
	stopped := false
	for i, g := range groups {
		if g.decided() {
			results[i] = ex.decidedResult(g)
			continue
		}
		sem, ok := perSkill[g.skillKey]
		if !ok {
			sem = make(chan struct{}, max(g.skill.Execution.Parallelism, 1))
			perSkill[g.skillKey] = sem
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return nil, ctx.Err()
		}
		select {
		case global <- struct{}{}:
		case <-ctx.Done():
			<-sem
			wg.Wait()
			return nil, ctx.Err()
		}
		if !stopped && ex.rc.Adapters.Budget != nil {
			if err := ex.rc.Adapters.Budget.Check(ctx, ex.rc.Run.ID); err != nil {
				if !errors.Is(err, ports.ErrBudgetExceeded) {
					<-global
					<-sem
					wg.Wait()
					return nil, fmt.Errorf("s09execute: budget: %w", err)
				}
				stopped = true
			}
		}
		if stopped {
			results[i] = ex.skipped(g, ReasonBudget)
			results[i].budgetStopped = true
			<-global
			<-sem
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-global; <-sem }()
			results[i], errs[i] = ex.runGroup(ctx, g)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

func (ex *execution) base(g *group) Suite {
	return Suite{
		SuiteResult: common.SuiteResult{SkillKey: g.skillKey},
		Environment: g.envName,
		CaseIDs:     g.caseIDs(),
	}
}

func (ex *execution) decidedResult(g *group) groupResult {
	su := ex.base(g)
	su.Status, su.Reason, su.ClassificationHint = g.status, g.reason, g.hint
	return groupResult{suite: su}
}

func (ex *execution) skipped(g *group, reason string) groupResult {
	su := ex.base(g)
	su.Status, su.Reason = common.TestStatusSkipped, reason
	return groupResult{suite: su}
}
