package approvals

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// RiskRecorder appends an accepted risk to the verdict of a run. AcceptRisk is
// idempotent per acId: a repeat replaces the entry, so a retried decision never
// duplicates it.
type RiskRecorder interface {
	AcceptRisk(ctx context.Context, projectID, runID string, risk common.AcceptedRisk) error
}

// SkillAllower lets one run use a skill above the project cost ceiling. It
// writes the note on the run's strategy selection (qa_applicability), so the
// permission ends with the run.
type SkillAllower interface {
	AllowSkill(ctx context.Context, projectID, runID, skillKey, actor, reason string) error
}

// StrategyDecider applies a decision on a strategy proposal (strategies.Decide).
type StrategyDecider interface {
	Decide(ctx context.Context, projectID, proposalID string, approve bool, actor, reason string) error
}

// RouteRequestMarker marks a voice route request as sent to the platform team.
type RouteRequestMarker interface {
	MarkSent(ctx context.Context, projectID, requestID, actor string) error
}

// Effects are the collaborators of the built-in kind handlers. Register adds a
// handler for each kind whose collaborators are set.
type Effects struct {
	// Steps accepts a step set on approval of kind steps.
	Steps ports.Steps
	// Risks and Tracker record an accepted risk and comment on its ticket.
	Risks   RiskRecorder
	Tracker ports.Tracker
	// Skills and Resumer allow a costly skill for the run and resume it.
	Skills  SkillAllower
	Resumer Resumer
	// Strategies decides a strategy proposal.
	Strategies StrategyDecider
	// Memory confirms or retires a proposed memory entry.
	Memory ports.Memory
	// Routes marks a route request as sent.
	Routes RouteRequestMarker
}

// Register adds the handler of every kind e has the collaborators for. The plan
// kind is registered by Plans.Register.
func (e Effects) Register(reg *Registry) error {
	set := []struct {
		kind common.ApprovalKind
		ok   bool
		h    Handler
	}{
		{common.ApprovalKindSteps, e.Steps != nil, e.steps},
		{common.ApprovalKindRisk, e.Risks != nil, e.risk},
		{common.ApprovalKindCostlySkill, e.Skills != nil && e.Resumer.Runs != nil && e.Resumer.Bus != nil, e.costlySkill},
		{common.ApprovalKindStrategyProposal, e.Strategies != nil, e.strategy},
		{common.ApprovalKindMemory, e.Memory != nil, e.memory},
		{common.ApprovalKindRouteRequest, e.Routes != nil, e.route},
	}
	for _, s := range set {
		if !s.ok {
			continue
		}
		if err := reg.Register(s.kind, s.h); err != nil {
			return err
		}
	}
	return nil
}

// steps accepts the step set named by the subject.
func (e Effects) steps(ctx context.Context, d Decision) error {
	if !d.Approve {
		return nil
	}
	if _, err := e.Steps.Accept(ctx, d.Subject, d.Actor); err != nil {
		return fmt.Errorf("accept steps %s: %w", d.Subject, err)
	}
	return nil
}

// risk appends the accepted risk to the verdict and comments on the ticket named
// by payload.ticketRef. Accepting needs a reason; rejecting changes nothing.
func (e Effects) risk(ctx context.Context, d Decision) error {
	if !d.Approve {
		return nil
	}
	if d.Reason == "" {
		return ErrReasonRequired
	}
	if d.RunID == "" {
		return invalid("a risk approval needs a run")
	}
	risk := common.AcceptedRisk{ACID: d.Subject, Reason: d.Reason, Actor: d.Actor}
	if err := e.Risks.AcceptRisk(ctx, d.ProjectID, d.RunID, risk); err != nil {
		return fmt.Errorf("accept risk %s: %w", d.Subject, err)
	}
	var p struct {
		TicketRef string `json:"ticketRef"`
	}
	if len(d.Payload) > 0 {
		_ = json.Unmarshal(d.Payload, &p)
	}
	if e.Tracker == nil || p.TicketRef == "" {
		return nil
	}
	body := fmt.Sprintf("Risk on %s accepted by %s: %s", d.Subject, d.Actor, d.Reason)
	if _, err := e.Tracker.UpsertComment(ctx, p.TicketRef, "forge-qa:accepted-risk:"+d.Subject, body); err != nil {
		return fmt.Errorf("comment on %s: %w", p.TicketRef, err)
	}
	return nil
}

// costlySkill allows the skill named by the subject for the run only and
// resumes the run from payload.fromStage (S06 when absent).
func (e Effects) costlySkill(ctx context.Context, d Decision) error {
	if !d.Approve {
		return nil
	}
	if d.RunID == "" {
		return invalid("a costly skill approval needs a run")
	}
	from := common.StageS06
	var p struct {
		FromStage common.StageID `json:"fromStage"`
	}
	if len(d.Payload) > 0 && json.Unmarshal(d.Payload, &p) == nil && p.FromStage != "" {
		from = p.FromStage
	}
	if err := e.Skills.AllowSkill(ctx, d.ProjectID, d.RunID, d.Subject, d.Actor, d.Reason); err != nil {
		return fmt.Errorf("allow skill %s: %w", d.Subject, err)
	}
	run := common.Run{ID: d.RunID, ProjectID: d.ProjectID}
	return e.Resumer.Resume(ctx, run, from, d.Actor, map[string]any{"allowedSkill": d.Subject})
}

func (e Effects) strategy(ctx context.Context, d Decision) error {
	if err := e.Strategies.Decide(ctx, d.ProjectID, d.Subject, d.Approve, d.Actor, d.Reason); err != nil {
		return fmt.Errorf("decide strategy proposal %s: %w", d.Subject, err)
	}
	return nil
}

// memory confirms the proposed entry on approval and marks it stale on rejection.
func (e Effects) memory(ctx context.Context, d Decision) error {
	if d.Approve {
		if _, err := e.Memory.Confirm(ctx, d.Subject, d.Actor); err != nil {
			return fmt.Errorf("confirm memory %s: %w", d.Subject, err)
		}
		return nil
	}
	reason := strings.TrimSpace(d.Reason)
	if reason == "" {
		reason = "rejected by " + d.Actor
	}
	if err := e.Memory.MarkStale(ctx, d.Subject, reason); err != nil {
		return fmt.Errorf("retire memory %s: %w", d.Subject, err)
	}
	return nil
}

func (e Effects) route(ctx context.Context, d Decision) error {
	if !d.Approve {
		return nil
	}
	if err := e.Routes.MarkSent(ctx, d.ProjectID, d.Subject, d.Actor); err != nil {
		return fmt.Errorf("mark route request %s sent: %w", d.Subject, err)
	}
	return nil
}
