// Package s07authoring is stage S07: it turns the S06 plan into authoring
// tickets for S08. Each ticket names the cases to author, the exact files the
// author may write, the done criteria and how the work is verified. With
// authoring.target=inline the tickets travel in the stage output; with
// jira_subtasks they are also created as idempotent Jira sub-tasks.
package s07authoring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
)

// BundleName is the bundle file of the authoring tickets.
const BundleName = "07-authoring-ticket.json"

// Jira sub-task values.
const (
	// ForgeMode is the Forge Mode of an authoring sub-task.
	ForgeMode = "test-coverage"
	// LinkType links the ticket under test to its authoring sub-task.
	LinkType = "is tested by"
)

// Labels every authoring sub-task carries.
var Labels = []string{"agent:test-coverage", "qa:authoring"}

// Options wire the stage. The zero value is valid.
type Options struct {
	// RepoRoot is the checkout the write scope is judged against. Empty means
	// the working directory.
	RepoRoot string
}

// Stage is stage S07. It implements pipeline.Stage.
type Stage struct{ opts Options }

var _ pipeline.Stage = (*Stage)(nil)

// New returns the S07 stage.
func New(opts Options) *Stage { return &Stage{opts: opts} }

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS07 }

// Run implements pipeline.Stage. A path outside the write scope or a case with
// an unknown skill ends the stage with status fail and a reason; nothing is
// created in the tracker then.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	run := rc.Run
	var plan common.PlanOutput
	if err := rc.DecodeOutput(common.StageS06, &plan); err != nil {
		return pipeline.StageOutput{}, fmt.Errorf("s07authoring: %w", err)
	}
	if rc.Adapters.Skills == nil {
		return pipeline.StageOutput{}, errors.New("s07authoring: the skills port is required")
	}
	skills, err := rc.Adapters.Skills.ForProject(ctx, run.ProjectID)
	if err != nil {
		return pipeline.StageOutput{}, fmt.Errorf("s07authoring: skills of project %s: %w", run.ProjectID, err)
	}

	cfg := rc.Project
	if cfg == nil {
		cfg = &common.ProjectConfig{}
	}
	target, maxCases := common.AuthoringTargetInline, DefaultMaxCasesPerTicket
	if a := cfg.Authoring; a != nil {
		if a.Target != "" {
			target = a.Target
		}
		if a.MaxCasesPerTicket > 0 {
			maxCases = a.MaxCasesPerTicket
		}
	}

	res, err := Build(Input{
		RunID: run.ID, TicketRef: run.TicketRef, Plan: plan.Plan, StepsRevision: plan.Steps.Revision,
		Selections: plan.Selections, Skills: skills, WriteScope: cfg.WriteScope,
		RepoRoot: s.opts.RepoRoot, Layout: ParseLayout(rc.Memory), MaxCases: maxCases,
	})
	var be *Error
	if errors.As(err, &be) {
		rc.Logger.Warn().Str("reason", be.Reason).Str("path", be.Path).Str("case", be.CaseID).Str("skill", be.SkillKey).Msg("s07 authoring tickets refused")
		return pipeline.StageOutput{Status: common.StageStatusFail, Reason: be.Reason, Output: map[string]any{
			"reason": be.Reason, "path": be.Path, "caseId": be.CaseID, "skillKey": be.SkillKey, "detail": be.Detail,
		}}, nil
	}
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	for _, sk := range res.Skipped {
		rc.Logger.Info().Str("case", sk.CaseID).Str("reason", sk.Reason).Msg("s07 case needs no authoring ticket")
	}

	out := common.AuthoringTicketsOutput{Tickets: res.Tickets}
	if out.Tickets == nil {
		out.Tickets = []common.TestAuthoringTicket{}
	}
	if rc.Adapters.BundleWriter != nil {
		raw, err := json.Marshal(out)
		if err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s07authoring: marshal tickets: %w", err)
		}
		if _, err := rc.Adapters.BundleWriter.PutStage(ctx, run.ID, BundleName, raw); err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s07authoring: write %s: %w", BundleName, err)
		}
	}
	if target == common.AuthoringTargetJiraSubtasks {
		if err := publish(ctx, rc, cfg, out.Tickets); err != nil {
			return pipeline.StageOutput{}, err
		}
	}
	rc.Logger.Info().Int("tickets", len(out.Tickets)).Int("skipped", len(res.Skipped)).Str("target", string(target)).Msg("s07 authoring tickets rendered")
	return pipeline.StageOutput{Output: out}, nil
}

// publish creates one Jira sub-task per ticket under the ticket under test.
// The sub-task is keyed by forgeTaskId (the authoring ticket id), so a second
// run reuses it; its description is refreshed so a re-planned run is not stale.
func publish(ctx context.Context, rc *pipeline.RunContext, cfg *common.ProjectConfig, tickets []common.TestAuthoringTicket) error {
	tr := rc.Adapters.Tracker
	if tr == nil {
		return errors.New("s07authoring: authoring.target is jira_subtasks but the tracker port is not wired")
	}
	parent := rc.Run.TicketRef
	if rc.Ticket != nil && rc.Ticket.Key != "" {
		parent = rc.Ticket.Key
	}
	for _, t := range tickets {
		md, err := RenderMarkdown(t)
		if err != nil {
			return err
		}
		fields := subtaskFields(rc, cfg, t, parent, md)
		key, err := tr.CreateSubtask(ctx, parent, fields)
		if err != nil {
			return fmt.Errorf("s07authoring: create sub-task %s under %s: %w", t.ID, parent, err)
		}
		if err := tr.UpdateDescription(ctx, key, md); err != nil {
			return fmt.Errorf("s07authoring: describe sub-task %s: %w", key, err)
		}
	}
	return nil
}

func subtaskFields(rc *pipeline.RunContext, cfg *common.ProjectConfig, t common.TestAuthoringTicket, parent, description string) map[string]any {
	field := func(logical string) string {
		if cfg.Jira != nil {
			if id := cfg.Jira.Fields[logical]; id != "" {
				return id
			}
		}
		return logical
	}
	summary := "Author tests " + t.ID
	if rc.Ticket != nil && rc.Ticket.Summary != "" {
		summary += ": " + rc.Ticket.Summary
	}
	fields := map[string]any{
		"summary":          strings.TrimSpace(summary),
		"description":      description,
		"labels":           append([]string(nil), Labels...),
		"forgeTaskId":      t.ID,
		field("forgeMode"): ForgeMode,
		"issueLinks":       []map[string]string{{"type": LinkType, "key": parent}},
	}
	if rc.Ticket != nil && rc.Ticket.ForgeRepo != nil && *rc.Ticket.ForgeRepo != "" {
		fields[field("forgeRepo")] = *rc.Ticket.ForgeRepo
	}
	if usd := budgetUSD(rc, cfg); usd > 0 {
		fields[field("forgeBudget")] = usd
	}
	return fields
}

func budgetUSD(rc *pipeline.RunContext, cfg *common.ProjectConfig) float64 {
	if rc.Run.BudgetUsdMicros > 0 {
		return float64(rc.Run.BudgetUsdMicros) / 1e6
	}
	if cfg.Budget != nil {
		return cfg.Budget.PerRunUsd
	}
	return 0
}
