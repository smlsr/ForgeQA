package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// States of qa_plan_approvals.state.
const (
	PlanApproved = "approved"
	PlanRework   = "rework"
)

// PlanApproval is a qa_plan_approvals row: the latest decision of a run's plan.
// An approval is final; a rework is superseded by the next decision once the
// reworked plan awaits approval again.
type PlanApproval struct {
	RunID     string
	State     string
	Actor     string
	DecidedAt time.Time
}

// PlanStore keeps qa_plan_approvals, one row per run: the latest decision.
type PlanStore interface {
	// Get returns the decision of a run; false when none was made.
	Get(ctx context.Context, runID string) (PlanApproval, bool, error)
	// Decide stores the decision. A run whose plan is already approved returns
	// ports.ErrAlreadyDecided; a stored rework is replaced.
	Decide(ctx context.Context, pa PlanApproval) error
	// Reset deletes the decision, for one whose effect could not be applied.
	Reset(ctx context.Context, runID string) error
}

// MemPlanStore is a PlanStore in memory.
type MemPlanStore struct {
	mu   sync.Mutex
	rows map[string]PlanApproval
}

var _ PlanStore = (*MemPlanStore)(nil)

// NewMemPlanStore returns an empty store.
func NewMemPlanStore() *MemPlanStore { return &MemPlanStore{rows: map[string]PlanApproval{}} }

// Get implements PlanStore.
func (s *MemPlanStore) Get(_ context.Context, runID string) (PlanApproval, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pa, ok := s.rows[runID]
	return pa, ok, nil
}

// Decide implements PlanStore.
func (s *MemPlanStore) Decide(_ context.Context, pa PlanApproval) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.rows[pa.RunID]; ok && prev.State != PlanRework {
		return fmt.Errorf("%w: plan of run %s is %s", ports.ErrAlreadyDecided, pa.RunID, prev.State)
	}
	s.rows[pa.RunID] = pa
	return nil
}

// Reset implements PlanStore.
func (s *MemPlanStore) Reset(_ context.Context, runID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rows, runID)
	return nil
}

// RunReader is the part of pipeline.Store the plan reads: the run and its stage rows.
type RunReader interface {
	LoadRun(ctx context.Context, projectID, runID string) (common.Run, error)
	StageResults(ctx context.Context, projectID, runID string) ([]common.StageResult, error)
}

var _ RunReader = pipeline.Store(nil)

// PlanCase is one case of the plan with the decisions the reviewer needs.
type PlanCase struct {
	ID          string               `json:"id"`
	ACIDs       []string             `json:"acIds"`
	Kind        common.TestKind      `json:"kind"`
	Target      string               `json:"target"`
	Steps       []string             `json:"steps"`
	Expected    []string             `json:"expected"`
	SkillKey    string               `json:"skillKey"`
	StrategyKey string               `json:"strategyKey"`
	AssetID     string               `json:"assetId"`
	Decision    common.SkillDecision `json:"decision"`
	Priority    common.CasePriority  `json:"priority"`
}

// PlanGate is a condition the run must meet to end testing.
type PlanGate struct {
	Name string `json:"name"`
}

// PlanApprovalView is the decision of the plan; State is null before one is made.
type PlanApprovalView struct {
	State     *string           `json:"state"`
	Actor     *string           `json:"actor"`
	DecidedAt *common.Timestamp `json:"decidedAt"`
}

// PlanView is the body of GET /v1/runs/{id}/plan.
type PlanView struct {
	Cases         []PlanCase                     `json:"cases"`
	RTM           []common.RTMEntry              `json:"rtm"`
	Applicability []common.ApplicabilityDecision `json:"applicability"`
	Selections    []common.StrategySelection     `json:"selections"`
	Gates         []PlanGate                     `json:"gates"`
	Estimates     common.PlanEstimates           `json:"estimates"`
	Approval      PlanApprovalView               `json:"approval"`
}

// PlanDecision is a person's answer to a plan.
type PlanDecision struct {
	// Approve true approves; false asks for rework and needs a Reason.
	Approve bool
	Actor   string
	Reason  string
}

// PlansDeps are the collaborators of Plans.
type PlansDeps struct {
	// Runs reads the run and its stage rows (a pipeline.Store).
	Runs RunReader
	// Store keeps qa_plan_approvals.
	Store PlanStore
	// Approvals records the decision in the inbox and runs the plan handler.
	Approvals *Service
	// Resumer continues the awaiting run.
	Resumer Resumer
	// Settings supplies pipeline.reworkMode; steps_rework when nil.
	Settings SettingsFunc
	// Clock stamps decisions; the real clock when nil.
	Clock clock.Clock
}

// Plans assembles the plan of a run and decides it.
type Plans struct{ deps PlansDeps }

// NewPlans builds Plans and reports every missing collaborator.
func NewPlans(deps PlansDeps) (*Plans, error) {
	var missing []string
	if deps.Runs == nil {
		missing = append(missing, "Runs")
	}
	if deps.Store == nil {
		missing = append(missing, "Store")
	}
	if deps.Approvals == nil {
		missing = append(missing, "Approvals")
	}
	if deps.Resumer.Runs == nil || deps.Resumer.Bus == nil {
		missing = append(missing, "Resumer")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: approvals.PlansDeps missing %v", ports.ErrInvalid, missing)
	}
	if deps.Clock == nil {
		deps.Clock = clock.Real{}
	}
	return &Plans{deps: deps}, nil
}

// Register sets the handler of the plan kind on reg, so a plan approved from
// the inbox resumes the run the same way POST /v1/runs/{id}/plan does.
func (p *Plans) Register(reg *Registry) error {
	return reg.Register(common.ApprovalKindPlan, p.Handle)
}

func (p *Plans) run(ctx context.Context, projectID, runID string) (common.Run, error) {
	run, err := p.deps.Runs.LoadRun(ctx, projectID, runID)
	switch {
	case errors.Is(err, pipeline.ErrRunNotFound):
		return common.Run{}, fmt.Errorf("%w: run %s", ports.ErrNotFound, runID)
	case err != nil:
		return common.Run{}, fmt.Errorf("approvals: load run: %w", err)
	case run.ProjectID != "" && run.ProjectID != projectID:
		return common.Run{}, fmt.Errorf("%w: run %s", ports.ErrNotFound, runID)
	}
	return run, nil
}

func stageOutput(results []common.StageResult, stage common.StageID) (common.StageResult, bool) {
	for _, r := range results {
		if r.Stage == stage {
			return r, true
		}
	}
	return common.StageResult{}, false
}

// View assembles the plan of a run from its S05 and S06 outputs. Before S06
// has an output every array is empty and approval.state is null. An unknown
// run, or one of another project, returns ports.ErrNotFound.
func (p *Plans) View(ctx context.Context, projectID, runID string) (PlanView, error) {
	if _, err := p.run(ctx, projectID, runID); err != nil {
		return PlanView{}, err
	}
	results, err := p.deps.Runs.StageResults(ctx, projectID, runID)
	if err != nil {
		return PlanView{}, fmt.Errorf("approvals: stage results: %w", err)
	}
	var inv inventoryOutput
	if r, ok := stageOutput(results, common.StageS05); ok && len(r.Output) > 0 {
		if err := json.Unmarshal(r.Output, &inv); err != nil {
			return PlanView{}, fmt.Errorf("approvals: stage S05 output of run %s: %w", runID, err)
		}
	}
	var out planOutput
	if r, ok := stageOutput(results, common.StageS06); ok && len(r.Output) > 0 {
		if err := json.Unmarshal(r.Output, &out); err != nil {
			return PlanView{}, fmt.Errorf("approvals: stage S06 output of run %s: %w", runID, err)
		}
	}
	view := assemble(inv, out)
	pa, ok, err := p.deps.Store.Get(ctx, runID)
	if err != nil {
		return PlanView{}, fmt.Errorf("approvals: read plan approval: %w", err)
	}
	if ok {
		at := common.NewTimestamp(pa.DecidedAt)
		view.Approval = PlanApprovalView{State: &pa.State, Actor: &pa.Actor, DecidedAt: &at}
	}
	return view, nil
}

// inventoryOutput and planOutput are the parts of the S05 and S06 outputs the
// plan view reads. Decoding only these keeps a plan readable when a part it
// does not show, such as the step set, changes shape.
type inventoryOutput struct {
	Coverage      common.CoverageMap             `json:"coverage"`
	Applicability []common.ApplicabilityDecision `json:"applicability"`
}

type planOutput struct {
	Plan       common.TestPlan            `json:"plan"`
	Selections []common.StrategySelection `json:"selections"`
}

func assemble(inv inventoryOutput, out planOutput) PlanView {
	view := PlanView{
		Cases: []PlanCase{}, RTM: []common.RTMEntry{}, Gates: []PlanGate{},
		Applicability: append([]common.ApplicabilityDecision{}, inv.Applicability...),
		Selections:    append([]common.StrategySelection{}, out.Selections...),
	}
	coverage := map[string]common.CoverageEntry{}
	for _, e := range inv.Coverage.Entries {
		coverage[e.ACID] = e
	}
	selection := map[string]common.StrategySelection{}
	for _, s := range out.Selections {
		selection[s.CaseID] = s
	}
	for _, c := range out.Plan.Cases {
		pc := PlanCase{
			ID: c.ID, ACIDs: nonNil(c.ACIDs), Kind: c.Kind, Target: c.Target, Steps: nonNil(c.Steps),
			Expected: nonNil(c.Expected), SkillKey: c.SkillKey, AssetID: c.ReuseOf, Decision: c.Decision, Priority: c.Priority,
		}
		if s, ok := selection[c.ID]; ok {
			pc.StrategyKey = s.StrategyKey
			if pc.SkillKey == "" {
				pc.SkillKey = s.SkillKey
			}
		}
		for _, ac := range c.ACIDs {
			e, ok := coverage[ac]
			if !ok {
				continue
			}
			if pc.Decision == "" {
				pc.Decision = e.Decision
			}
			if pc.AssetID == "" {
				pc.AssetID = e.AssetID
			}
			if pc.SkillKey == "" {
				pc.SkillKey = e.SkillKey
			}
		}
		view.Cases = append(view.Cases, pc)
	}
	view.RTM = rtm(out.Plan)
	for _, ec := range out.Plan.ExitCriteria {
		view.Gates = append(view.Gates, PlanGate{Name: ec})
	}
	view.Estimates = out.Plan.Estimates
	if view.Estimates.Cases == 0 {
		view.Estimates.Cases = len(view.Cases)
	}
	return view
}

// rtm returns the traceability matrix of the plan: the entries S06 wrote, plus
// every criterion a case proves that the matrix does not name yet, so each
// criterion maps to at least one case.
func rtm(plan common.TestPlan) []common.RTMEntry {
	out := []common.RTMEntry{}
	at := map[string]int{}
	for _, e := range plan.RTM {
		if i, ok := at[e.ACID]; ok {
			out[i].CaseIDs = appendMissing(out[i].CaseIDs, e.CaseIDs...)
			continue
		}
		at[e.ACID] = len(out)
		out = append(out, common.RTMEntry{ACID: e.ACID, CaseIDs: appendMissing(nil, e.CaseIDs...)})
	}
	for _, c := range plan.Cases {
		for _, ac := range c.ACIDs {
			i, ok := at[ac]
			if !ok {
				at[ac] = len(out)
				out = append(out, common.RTMEntry{ACID: ac, CaseIDs: []string{c.ID}})
				continue
			}
			out[i].CaseIDs = appendMissing(out[i].CaseIDs, c.ID)
		}
	}
	return out
}

func appendMissing(dst []string, add ...string) []string {
	if dst == nil {
		dst = []string{}
	}
	for _, a := range add {
		found := false
		for _, d := range dst {
			if d == a {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, a)
		}
	}
	return dst
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return append([]string{}, in...)
}

// check refuses a decision that cannot be taken now: a rework without a
// reason, a plan already approved, a run that is not waiting for its plan. A
// stored rework does not refuse: the run went back to S06 or S03 and, once it
// awaits approval again, the reworked plan is decided anew.
func (p *Plans) check(ctx context.Context, projectID, runID string, d PlanDecision) (common.Run, error) {
	run, err := p.run(ctx, projectID, runID)
	if err != nil {
		return common.Run{}, err
	}
	if !d.Approve && strings.TrimSpace(d.Reason) == "" {
		return common.Run{}, ErrReasonRequired
	}
	if pa, ok, err := p.deps.Store.Get(ctx, runID); err != nil {
		return common.Run{}, fmt.Errorf("approvals: read plan approval: %w", err)
	} else if ok && pa.State != PlanRework {
		return common.Run{}, fmt.Errorf("%w: plan of run %s is %s", ports.ErrAlreadyDecided, runID, pa.State)
	}
	if run.Status != common.RunStatusAwaiting {
		return common.Run{}, fmt.Errorf("%w: run %s is %s, not awaiting plan approval", ports.ErrInvalidState, runID, run.Status)
	}
	results, err := p.deps.Runs.StageResults(ctx, projectID, runID)
	if err != nil {
		return common.Run{}, fmt.Errorf("approvals: stage results: %w", err)
	}
	s06, planned := stageOutput(results, common.StageS06)
	_, authored := stageOutput(results, common.StageS07)
	if !planned || s06.Status != common.StageStatusOk || authored {
		return common.Run{}, fmt.Errorf("%w: run %s is not awaiting plan approval", ports.ErrInvalidState, runID)
	}
	return run, nil
}

// Decide approves or sends back the plan of a run. The decision lands in the
// inbox as an approval of kind plan (an existing pending one, or a new one),
// whose handler stores qa_plan_approvals and resumes the run: from S07 on
// approval, from S06 (steps_rework) or S03 (replan) per pipeline.reworkMode on
// rework, with the reason as the instruction.
//
// Errors: ports.ErrNotFound (run), ErrReasonRequired (rework without a reason),
// ports.ErrAlreadyDecided (second decision) and ports.ErrInvalidState (the run
// is not waiting for its plan). An error that wraps ErrPublish means the
// decision is stored and applied and only an event was lost.
func (p *Plans) Decide(ctx context.Context, projectID, runID string, d PlanDecision) (PlanApproval, error) {
	d.Actor = strings.TrimSpace(d.Actor)
	if d.Actor == "" {
		return PlanApproval{}, invalid("actor is required")
	}
	if _, err := p.check(ctx, projectID, runID, d); err != nil {
		return PlanApproval{}, err
	}
	pending, err := p.deps.Approvals.List(ctx, projectID, Filter{Kind: common.ApprovalKindPlan, RunID: runID, State: common.ApprovalPending})
	if err != nil {
		return PlanApproval{}, err
	}
	var id string
	var errs []error
	if len(pending) > 0 {
		id = pending[0].ID
	} else {
		a, rerr := p.deps.Approvals.Request(ctx, common.ApprovalRequest{ProjectID: projectID, RunID: runID, Kind: common.ApprovalKindPlan, Subject: runID})
		if rerr != nil && !errors.Is(rerr, ErrPublish) {
			return PlanApproval{}, rerr
		}
		id = a.ID
		if rerr != nil {
			errs = append(errs, rerr)
		}
	}
	if _, err := p.deps.Approvals.Decide(ctx, id, common.ApprovalDecision{Approve: d.Approve, Actor: d.Actor, Reason: d.Reason}); err != nil {
		if !errors.Is(err, ErrPublish) {
			return PlanApproval{}, err
		}
		errs = append(errs, err)
	}
	pa, _, err := p.deps.Store.Get(ctx, runID)
	if err != nil {
		return PlanApproval{}, fmt.Errorf("approvals: read plan approval: %w", err)
	}
	return pa, errors.Join(errs...)
}

// Handle is the Handler of the plan kind: a rejection is a rework request.
func (p *Plans) Handle(ctx context.Context, d Decision) error {
	if d.RunID == "" {
		return invalid("a plan approval needs a run")
	}
	pd := PlanDecision{Approve: d.Approve, Actor: d.Actor, Reason: d.Reason}
	run, err := p.check(ctx, d.ProjectID, d.RunID, pd)
	if err != nil {
		return err
	}
	state, from, extra := PlanApproved, common.StageS07, map[string]any(nil)
	if !d.Approve {
		settings, serr := resolveSettings(ctx, p.deps.Settings, d.ProjectID)
		if serr != nil {
			return fmt.Errorf("approvals: read settings: %w", serr)
		}
		state, from = PlanRework, common.StageS06
		if settings.ReworkMode == common.RunModeReplan {
			from = common.StageS03
		}
		extra = map[string]any{"mode": string(settings.ReworkMode), "instruction": strings.TrimSpace(d.Reason)}
	}
	row := PlanApproval{RunID: d.RunID, State: state, Actor: d.Actor, DecidedAt: p.deps.Clock.Now()}
	if err := p.deps.Store.Decide(ctx, row); err != nil {
		return err
	}
	if err := p.deps.Resumer.Resume(ctx, run, from, d.Actor, extra); err != nil {
		if !errors.Is(err, ErrPublish) {
			if rerr := p.deps.Store.Reset(ctx, d.RunID); rerr != nil {
				err = errors.Join(err, fmt.Errorf("approvals: reset plan approval of %s: %w", d.RunID, rerr))
			}
			return err
		}
		l := log.FromCtx(ctx)
		l.Error().Err(err).Str("run_id", d.RunID).Msg("plan_resumed_event_publish_failed")
	}
	return nil
}
