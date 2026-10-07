package s06plan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Stage is stage S06. It implements pipeline.Stage.
type Stage struct {
	opts Options
	// requested keeps the id of a plan approval whose id could not be saved, per
	// run, so a retried stage awaits it instead of requesting a second one.
	mu        sync.Mutex
	requested map[string]string
}

var _ pipeline.Stage = (*Stage)(nil)

// New returns the S06 stage.
func New(opts Options) (*Stage, error) {
	if opts.Plans == nil {
		return nil, errors.New("s06plan: a plan store is required")
	}
	return &Stage{opts: opts, requested: map[string]string{}}, nil
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS06 }

// Run implements pipeline.Stage.
//
// The plan is generated once per run and saved. A run resumed after the plan
// approval finds it there and plans nothing again; so does a retried stage.
// A run in replan mode generates a new plan the first time it comes through.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	run := rc.Run
	if s.models(rc) == nil {
		return pipeline.StageOutput{}, errors.New("s06plan: the models port is required")
	}
	saved, err := s.opts.Plans.Load(ctx, run.ProjectID, run.ID)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	var cost int64
	if saved == nil || (run.Mode == common.RunModeReplan && saved.Mode != common.RunModeReplan) {
		if saved, err = s.generateAndSave(ctx, rc); err != nil {
			return pipeline.StageOutput{}, err
		}
		cost = saved.CostUsdMicros
	}
	if !saved.Done {
		if cost == 0 {
			cost = saved.CostUsdMicros
		}
		if err := s.persist(ctx, rc, saved.Output); err != nil {
			return pipeline.StageOutput{CostUSDMicros: cost}, err
		}
		saved.Done = true
		if err := s.opts.Plans.Save(ctx, run.ProjectID, run.ID, *saved); err != nil {
			return pipeline.StageOutput{CostUSDMicros: cost}, err
		}
	}
	if rc.Project != nil && rc.Project.Pipeline != nil && rc.Project.Pipeline.PlanApproval {
		out, err := s.approval(ctx, rc, saved, cost)
		if err != nil || out.Status != "" {
			return out, err
		}
	}
	rc.Logger.Info().Int("cases", len(saved.Output.Plan.Cases)).Int("rtm_incomplete", len(saved.Output.RTMIncomplete)).
		Int("selection_gaps", countGaps(saved.Output.Selections)).Msg("s06 plan ready")
	return pipeline.StageOutput{Output: saved.Output, CostUSDMicros: cost}, nil
}

// generateAndSave plans the ticket and saves the plan before any side effect.
func (s *Stage) generateAndSave(ctx context.Context, rc *pipeline.RunContext) (*Saved, error) {
	g, err := s.gather(ctx, rc)
	if err != nil {
		return nil, err
	}
	gen, err := s.generate(ctx, rc, g)
	if err != nil {
		return nil, err
	}
	out, err := s.finish(ctx, rc, g, gen)
	if err != nil {
		return nil, err
	}
	cost := gen.cost
	if s.opts.Steps != nil {
		set, c, err := s.opts.Steps.Generate(ctx, rc, out.Plan, g.in.CodeBrief)
		if err != nil {
			return nil, fmt.Errorf("s06plan: steps: %w", err)
		}
		out.Steps, cost = set, cost+c
	} else {
		out.Steps = provisionalSteps(rc.Run, out.Plan.Cases)
	}
	s.forgetRequested(rc.Run.ID)
	saved := &Saved{Output: out, CostUsdMicros: cost, Mode: rc.Run.Mode}
	if err := s.opts.Plans.Save(ctx, rc.Run.ProjectID, rc.Run.ID, *saved); err != nil {
		return nil, err
	}
	return saved, nil
}

// persist writes the bundle file, qa_run_cases and the tracker. All three are idempotent.
func (s *Stage) persist(ctx context.Context, rc *pipeline.RunContext, out Output) error {
	run := rc.Run
	if rc.Adapters.BundleWriter != nil {
		raw, err := json.Marshal(out)
		if err != nil {
			return fmt.Errorf("s06plan: marshal plan: %w", err)
		}
		if _, err := rc.Adapters.BundleWriter.PutStage(ctx, run.ID, BundleName, raw); err != nil {
			return fmt.Errorf("s06plan: write %s: %w", BundleName, err)
		}
	}
	if s.opts.Cases != nil {
		if err := s.opts.Cases.SaveCases(ctx, run.ProjectID, run.ID, caseRows(rc.Ticket, out.Plan.Cases)); err != nil {
			return err
		}
	}
	return publish(ctx, rc, out)
}

// caseRows lists one row per criterion and case; NFR ids have no qa_run_cases row.
func caseRows(t *common.Ticket, cases []common.TestCase) []CaseRow {
	isAC := map[string]bool{}
	for _, ac := range t.AcceptanceCriteria {
		isAC[ac.ID] = true
	}
	var rows []CaseRow
	for _, c := range cases {
		for _, id := range c.ACIDs {
			if isAC[id] {
				rows = append(rows, CaseRow{ACID: id, CaseID: c.ID, SkillKey: c.SkillKey, AssetID: c.ReuseOf, Decision: c.Decision})
			}
		}
	}
	return rows
}

// approval requests the plan approval once and parks the run until it is decided.
// A non-empty status of the returned output ends the stage.
func (s *Stage) approval(ctx context.Context, rc *pipeline.RunContext, saved *Saved, cost int64) (pipeline.StageOutput, error) {
	run := rc.Run
	if rc.Adapters.Approvals == nil {
		return pipeline.StageOutput{}, errors.New("s06plan: pipeline.planApproval is on but the approvals port is missing")
	}
	if saved.ApprovalID == "" {
		saved.ApprovalID = s.requestedID(run.ID)
	}
	if saved.ApprovalID == "" {
		payload, err := json.Marshal(map[string]any{
			"runId": run.ID, "ticketRef": run.TicketRef, "pass": run.Pass,
			"cases": len(saved.Output.Plan.Cases), "rtmIncomplete": saved.Output.RTMIncomplete,
		})
		if err != nil {
			return pipeline.StageOutput{}, err
		}
		a, err := rc.Adapters.Approvals.Request(ctx, common.ApprovalRequest{
			ProjectID: run.ProjectID, RunID: run.ID, Kind: common.ApprovalKindPlan, Subject: run.ID,
			Payload: payload, RequestedBy: "pkg/lib/stages/s06plan",
		})
		if err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s06plan: request plan approval: %w", err)
		}
		saved.ApprovalID = a.ID
		s.rememberRequested(run.ID, a.ID)
	}
	if s.requestedID(run.ID) != "" {
		if err := s.opts.Plans.Save(ctx, run.ProjectID, run.ID, *saved); err != nil {
			return pipeline.StageOutput{}, err
		}
		s.forgetRequested(run.ID)
	}
	a, err := rc.Adapters.Approvals.Await(ctx, saved.ApprovalID)
	switch {
	case errors.Is(err, ports.ErrAwaiting):
		return pipeline.StageOutput{CostUSDMicros: cost}, pipeline.ErrAwaiting{Reason: pipeline.ReasonPlanApproval, ApprovalID: saved.ApprovalID}
	case err != nil:
		return pipeline.StageOutput{}, fmt.Errorf("s06plan: await plan approval %s: %w", saved.ApprovalID, err)
	case a.State == common.ApprovalApproved:
		return pipeline.StageOutput{}, nil
	default:
		return pipeline.StageOutput{
			Status: common.StageStatusFail, Reason: ReasonPlanRejected, CostUSDMicros: cost,
			Output: map[string]any{"reason": ReasonPlanRejected, "approvalId": a.ID, "state": string(a.State)},
		}, nil
	}
}

func (s *Stage) requestedID(runID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requested[runID]
}

func (s *Stage) rememberRequested(runID, approvalID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requested[runID] = approvalID
}

func (s *Stage) forgetRequested(runID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.requested, runID)
}

func countGaps(sels []common.StrategySelection) int {
	n := 0
	for _, s := range sels {
		if s.Gap {
			n++
		}
	}
	return n
}
