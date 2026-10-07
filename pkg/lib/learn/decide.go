package learn

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// StartReview moves a proposed proposal to in_review and names the reviewer.
// A proposal in any other state is returned unchanged.
func (e *Engine) StartReview(ctx context.Context, projectID, id, reviewer string) (Proposal, error) {
	if strings.TrimSpace(reviewer) == "" {
		return Proposal{}, invalid("a reviewer is required")
	}
	p, err := e.deps.Store.Get(ctx, projectID, id)
	if err != nil {
		return Proposal{}, err
	}
	if p.Status != StatusProposed {
		return p, nil
	}
	p.Status, p.Reviewer = StatusInReview, reviewer
	if err := e.deps.Store.Save(ctx, p); err != nil {
		return Proposal{}, fmt.Errorf("learn: save proposal %s: %w", id, err)
	}
	return p, nil
}

// Decide applies a reviewer's decision on a proposal of the project (A-016 calls it). Approve makes the
// change: it installs the drafted skill as experimental, enables a skill and
// writes the drafted strategy as a config revision, opens the pull request of a
// template patch, and adds the drafted MEMORY entry. Reject and request_changes
// need a comment and change nothing else. The decision is recorded in the MEMORY
// strategies section. The effects run before the status is saved, so a failed
// effect leaves the proposal open and the call can be repeated; an
// already-decided proposal returns ErrConflict. The API publishes strategy.decided.
func (e *Engine) Decide(ctx context.Context, projectID, id string, d Decision) (Proposal, error) {
	if strings.TrimSpace(d.Actor) == "" {
		return Proposal{}, invalid("a decision needs an actor")
	}
	switch d.Action {
	case ActionApprove:
	case ActionReject, ActionRequestChanges:
		if strings.TrimSpace(d.Comment) == "" {
			return Proposal{}, invalid("%s needs a comment", d.Action)
		}
	default:
		return Proposal{}, invalid("unknown action %q", d.Action)
	}
	l := e.projectLock(projectID)
	l.Lock()
	defer l.Unlock()
	p, err := e.deps.Store.Get(ctx, projectID, id)
	if err != nil {
		return Proposal{}, err
	}
	if !p.Status.Open() {
		return Proposal{}, fmt.Errorf("%w: proposal %s is already %s", ports.ErrConflict, id, p.Status)
	}

	switch d.Action {
	case ActionApprove:
		if err := e.apply(ctx, p, d.Actor); err != nil {
			return Proposal{}, err
		}
		p.Status = StatusApproved
	case ActionReject:
		p.Status = StatusRejected
	case ActionRequestChanges:
		p.Status = StatusChangesRequested
	}
	now := e.opts.Clock.Now().UTC()
	p.Reviewer, p.ReviewComment, p.DecidedAt = d.Actor, strings.TrimSpace(d.Comment), &now
	if err := e.deps.Store.Save(ctx, p); err != nil {
		return Proposal{}, fmt.Errorf("learn: save decision on %s: %w", id, err)
	}
	if d.Action != ActionRequestChanges {
		e.recordDecision(ctx, p.ProjectID, decisionText(p, d), common.MemorySource{Kind: common.MemorySourceKindHuman, Actor: d.Actor}, d.Actor)
	}
	return p.clone(), nil
}

func decisionText(p Proposal, d Decision) string {
	what := p.Draft.Summary
	if what == "" {
		what = string(p.Kind) + " proposal " + p.ID
	}
	verb := "approved"
	if d.Action == ActionReject {
		verb = "rejected"
	}
	s := fmt.Sprintf("Strategy proposal %s %s by %s: %s", p.Kind, verb, d.Actor, what)
	if c := strings.TrimSpace(d.Comment); c != "" {
		s += " Comment: " + c
	}
	return s
}

// apply makes the change a draft describes. Each part is skipped when the draft
// does not carry it.
func (e *Engine) apply(ctx context.Context, p Proposal, actor string) error {
	dr := p.Draft
	if dr.Memory != nil {
		if e.deps.Memory == nil {
			return notConfigured("Memory")
		}
		entry, err := e.deps.Memory.Propose(ctx, common.MemoryEntry{
			ProjectID: p.ProjectID, Section: dr.Memory.Section, Body: dr.Memory.Body,
			Source: &common.MemorySource{Kind: common.MemorySourceKindHuman, Actor: actor},
		})
		if err != nil {
			return fmt.Errorf("learn: add MEMORY entry: %w", err)
		}
		if _, err := e.deps.Memory.Confirm(ctx, entry.ID, actor); err != nil {
			return fmt.Errorf("learn: confirm MEMORY entry %s: %w", entry.ID, err)
		}
	}
	if dr.SkillZipKey != "" {
		if e.deps.Registry == nil {
			return notConfigured("Registry")
		}
		if _, err := e.deps.Registry.InstallExperimental(ctx, p.ProjectID, dr.SkillZipKey); err != nil {
			return fmt.Errorf("learn: install %s: %w", dr.SkillZipKey, err)
		}
	}
	if dr.EnableSkill != "" {
		if e.deps.Registry == nil {
			return notConfigured("Registry")
		}
		if err := e.deps.Registry.Enable(ctx, p.ProjectID, dr.EnableSkill); err != nil {
			return fmt.Errorf("learn: enable %s: %w", dr.EnableSkill, err)
		}
	}
	if dr.StrategyBody != nil {
		if e.deps.Strategies == nil {
			return notConfigured("Strategies")
		}
		body := *dr.StrategyBody
		body.Status = common.StrategyStatusActive
		if _, err := e.deps.Strategies.ReviseStrategy(ctx, p.ProjectID, body, actor); err != nil {
			return fmt.Errorf("learn: revise strategy %s: %w", body.Key, err)
		}
	}
	if dr.TemplatePatch != nil {
		if err := e.openTemplatePR(ctx, p, *dr.TemplatePatch); err != nil {
			return err
		}
	}
	return nil
}

// TemplateBranch is the branch a template patch pull request is made from.
func TemplateBranch(proposalID string) string { return "forge-qa/learn-" + proposalID }

// openTemplatePR commits the patched template to a project-scoped copy of the
// skill under skills/ on its own branch and opens a pull request.
func (e *Engine) openTemplatePR(ctx context.Context, p Proposal, t TemplatePatch) error {
	if e.deps.Scm == nil || e.deps.Repo == nil {
		return notConfigured("Scm and Repo")
	}
	target := "skills/" + t.SkillKey + "/" + strings.TrimPrefix(t.Path, "/")
	branch := TemplateBranch(p.ID)
	if err := e.deps.Scm.CreateBranch(ctx, branch, e.opts.BaseRef); err != nil {
		return fmt.Errorf("learn: create branch %s: %w", branch, err)
	}
	msg := fmt.Sprintf("Patch %s of %s from %d runs\n\nForge-QA proposal %s", t.Path, t.SkillKey, len(p.Evidence), p.ID)
	if err := e.deps.Repo.PutFile(ctx, branch, target, []byte(t.Content), msg); err != nil {
		return fmt.Errorf("learn: write %s: %w", target, err)
	}
	body := fmt.Sprintf("Authors changed `%s` of the skill `%s` the same way in %d runs.\n\n```diff\n%s\n```\n\nProposal %s.", t.Path, t.SkillKey, len(p.Evidence), t.Diff, p.ID)
	if _, err := e.deps.Scm.OpenPR(ctx, branch, e.opts.BaseRef, fmt.Sprintf("Patch %s template %s", t.SkillKey, t.Path), body); err != nil {
		return fmt.Errorf("learn: open pull request: %w", err)
	}
	return nil
}
