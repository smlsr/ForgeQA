package learn

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Decision is a reviewer's answer to a proposal.
type Decision string

// Declared decisions.
const (
	DecisionApprove        Decision = "approve"
	DecisionReject         Decision = "reject"
	DecisionRequestChanges Decision = "request_changes"
)

// DecideRequest is what the API (A-016) passes when a person decides.
type DecideRequest struct {
	ProposalID string
	Actor      string
	Decision   Decision
	Comment    string
}

// Decide applies a decision. Approving runs the effects of the draft: install
// the skill folder as an experimental project skill, enable the suggested skill,
// write the strategy body as a configuration revision, open the template patch
// and confirm the suggested MEMORY entries. Rejecting and requesting changes
// need a comment and change nothing else. Every decision is recorded in MEMORY
// section strategies with the actor. A proposal that is already approved or
// rejected returns ports.ErrAlreadyDecided. Each effect is
// checkpointed in Draft.Applied, and the MEMORY entry is written before the
// decided status is saved, so when anything fails the proposal stays open and
// repeating the decision skips what is done, never duplicates it and never ends
// decided without its audit entry.
func (e *Engine) Decide(ctx context.Context, req DecideRequest) (Proposal, error) {
	if req.Actor == "" {
		return Proposal{}, fmt.Errorf("%w: learn: an actor is required", ports.ErrInvalid)
	}
	p, err := e.d.Store.Get(ctx, req.ProposalID)
	if err != nil {
		return Proposal{}, err
	}
	if !p.Status.Open() {
		return p, fmt.Errorf("%w: proposal %s is %s", ports.ErrAlreadyDecided, p.ID, p.Status)
	}
	var next Status
	switch req.Decision {
	case DecisionApprove:
		next = StatusApproved
	case DecisionReject:
		next = StatusRejected
	case DecisionRequestChanges:
		next = StatusChangesRequested
	default:
		return p, fmt.Errorf("%w: learn: unknown decision %q", ports.ErrInvalid, req.Decision)
	}
	if next != StatusApproved && strings.TrimSpace(req.Comment) == "" {
		return p, fmt.Errorf("%w: learn: %s needs a comment", ports.ErrInvalid, req.Decision)
	}
	if next == StatusApproved {
		if err := e.applyDraft(ctx, &p, req.Actor); err != nil {
			return p, err
		}
	}
	now := e.d.Clock.Now().UTC()
	body := fmt.Sprintf("Proposal %s (%s) %s by %s: %s", p.ID, p.Kind, strings.ReplaceAll(string(next), "_", " "), req.Actor, p.Draft.Summary)
	if comment := strings.TrimSpace(req.Comment); comment != "" {
		body += " Comment: " + comment
	}
	if err := e.step(ctx, &p, "audit:"+string(next), func() error {
		return e.recordDecision(ctx, p.ProjectID, "", req.Actor, body)
	}); err != nil {
		return p, err
	}
	p.Status, p.Reviewer, p.ReviewComment, p.DecidedAt = next, req.Actor, strings.TrimSpace(req.Comment), &now
	if err := e.d.Store.Save(ctx, p); err != nil {
		return p, fmt.Errorf("learn: save decision: %w", err)
	}
	return p, nil
}

// step runs one effect of a decision unless an earlier attempt already did, and
// then saves the proposal, still open, with the step listed in Draft.Applied. A
// repeated decision therefore skips what was done and never installs, enables,
// revises or confirms twice. The decided status is saved last, after the MEMORY
// audit entry, so a decided proposal always has its audit entry.
func (e *Engine) step(ctx context.Context, p *Proposal, name string, do func() error) error {
	if slices.Contains(p.Draft.Applied, name) {
		return nil
	}
	if err := do(); err != nil {
		return err
	}
	p.Draft.Applied = append(p.Draft.Applied, name)
	if err := e.d.Store.Save(ctx, *p); err != nil {
		return fmt.Errorf("learn: save progress after %s: %w", name, err)
	}
	return nil
}

func (e *Engine) applyDraft(ctx context.Context, p *Proposal, actor string) error {
	d := p.Draft
	if d.SkillFolderZipKey != "" {
		if e.d.Registry == nil {
			return missing("Registry")
		}
		if err := e.step(ctx, p, "install", func() error {
			if _, err := e.d.Registry.InstallExperimental(ctx, p.ProjectID, d.SkillFolderZipKey); err != nil {
				return fmt.Errorf("learn: install %s: %w", d.SkillFolderZipKey, err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if d.EnableSkill != "" {
		if e.d.Registry == nil {
			return missing("Registry")
		}
		if err := e.step(ctx, p, "enable", func() error {
			if err := e.d.Registry.SetEnabled(ctx, p.ProjectID, d.EnableSkill, true); err != nil {
				return fmt.Errorf("learn: enable %s: %w", d.EnableSkill, err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if d.StrategyBody != nil {
		if e.d.Strategies == nil {
			return missing("Strategies")
		}
		if err := e.step(ctx, p, "strategy", func() error {
			if err := e.d.Strategies.ApplyStrategy(ctx, p.ProjectID, *d.StrategyBody, actor); err != nil {
				return fmt.Errorf("learn: apply strategy %s: %w", d.StrategyBody.Key, err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if d.TemplatePatch != nil {
		if e.d.Patcher == nil {
			return missing("TemplatePatcher")
		}
		if err := e.step(ctx, p, "patch", func() error {
			if _, err := e.d.Patcher.OpenTemplatePatch(ctx, p.ProjectID, *d.TemplatePatch, actor); err != nil {
				return fmt.Errorf("learn: open template patch %s: %w", d.TemplatePatch.Path, err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return e.confirmMemory(ctx, p, actor)
}

func (e *Engine) confirmMemory(ctx context.Context, p *Proposal, actor string) error {
	if len(p.Draft.Memory) == 0 {
		return nil
	}
	if e.d.Memory == nil {
		return missing("Memory")
	}
	for i, m := range p.Draft.Memory {
		if err := e.step(ctx, p, fmt.Sprintf("memory:%d", i), func() error {
			entry, err := e.d.Memory.Propose(ctx, memoryEntry(*p, m, actor))
			if err != nil {
				return fmt.Errorf("learn: propose memory entry: %w", err)
			}
			if _, err := e.d.Memory.Confirm(ctx, entry.ID, actor); err != nil {
				return fmt.Errorf("learn: confirm memory entry: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func memoryEntry(p Proposal, m MemorySuggestion, actor string) common.MemoryEntry {
	return common.MemoryEntry{
		ProjectID: p.ProjectID, Section: m.Section, Body: m.Body, Confidence: 1,
		Source: &common.MemorySource{Kind: common.MemorySourceKindRunLearning, Actor: actor},
	}
}
