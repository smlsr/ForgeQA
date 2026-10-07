package learn

import (
	"context"
	"errors"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// SkillChange is one maturity change Promote made.
type SkillChange struct {
	SkillKey string
	From     common.Maturity
	To       common.Maturity
	Reason   string
}

// thresholds resolves learning.promoteAfterGreenRuns and
// learning.demoteOnFlakeRate: the project configuration first, then the
// skill's own learning block, then the engine defaults.
func (e *Engine) thresholds(ctx context.Context, projectID string, s InstalledSkill) (int, float64, error) {
	promote, demote := 0, 0.0
	if e.d.Config != nil {
		cfg, _, err := e.d.Config.Effective(ctx, projectID)
		if err != nil && !errors.Is(err, ports.ErrNotFound) {
			return 0, 0, fmt.Errorf("learn: read project configuration: %w", err)
		}
		if err == nil && cfg.Learning != nil {
			promote, demote = cfg.Learning.PromoteAfterGreenRuns, cfg.Learning.DemoteOnFlakeRate
		}
	}
	if s.Learning != nil {
		if promote <= 0 {
			promote = s.Learning.PromoteAfterGreenRuns
		}
		if demote <= 0 {
			demote = s.Learning.DemoteOnFlakeRate
		}
	}
	if promote <= 0 {
		promote = e.cfg.PromoteAfterGreenRuns
	}
	if demote <= 0 {
		demote = e.cfg.DemoteOnFlakeRate
	}
	return promote, demote, nil
}

// Promote evaluates the project's learned skills. An experimental skill with
// at least learning.promoteAfterGreenRuns green runs and a flake rate below
// learning.demoteOnFlakeRate becomes approved for the project. An experimental
// skill, or one this learner promoted, whose flake rate (over at least
// DemoteMinRuns runs) is above learning.demoteOnFlakeRate goes back to proposed
// and is disabled. Both are recorded in MEMORY section strategies. The skill's
// counters restart after a change, so a person who re-enables a demoted skill
// gives it a fresh record.
func (e *Engine) Promote(ctx context.Context, projectID string) ([]SkillChange, error) {
	if e.d.Registry == nil {
		return nil, missing("Registry")
	}
	installed, err := e.d.Registry.Installed(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("learn: list installed skills: %w", err)
	}
	var changes []SkillChange
	for _, s := range installed {
		experimental := s.Maturity == common.MaturityExperimental
		promoted := s.Maturity == common.MaturityApproved && s.Origin == OriginLearned
		if !experimental && !promoted {
			continue
		}
		stats, err := e.d.Store.SkillStats(ctx, projectID, s.Key)
		if err != nil {
			return changes, fmt.Errorf("learn: stats of %s: %w", s.Key, err)
		}
		promoteAfter, demoteAt, err := e.thresholds(ctx, projectID, s)
		if err != nil {
			return changes, err
		}
		rate := stats.FlakeRate()
		var ch *SkillChange
		switch {
		case stats.Runs >= e.cfg.DemoteMinRuns && rate > demoteAt:
			ch = &SkillChange{SkillKey: s.Key, From: s.Maturity, To: common.MaturityProposed,
				Reason: fmt.Sprintf("demoted and disabled: flake rate %.2f over %d runs is above %.2f", rate, stats.Runs, demoteAt)}
		case experimental && stats.Green >= promoteAfter && rate < demoteAt:
			ch = &SkillChange{SkillKey: s.Key, From: s.Maturity, To: common.MaturityApproved,
				Reason: fmt.Sprintf("promoted to approved: %d green runs, flake rate %.2f", stats.Green, rate)}
		}
		if ch == nil {
			continue
		}
		if err := e.applyChange(ctx, projectID, *ch); err != nil {
			return changes, err
		}
		changes = append(changes, *ch)
	}
	return changes, nil
}

func (e *Engine) applyChange(ctx context.Context, projectID string, ch SkillChange) error {
	// A demotion disables first: if that fails the skill keeps its maturity and
	// the next Promote retries, so a demoted skill is never left enabled.
	if ch.To == common.MaturityProposed {
		if err := e.d.Registry.SetEnabled(ctx, projectID, ch.SkillKey, false); err != nil {
			return fmt.Errorf("learn: disable %s: %w", ch.SkillKey, err)
		}
	}
	if err := e.d.Registry.SetMaturity(ctx, projectID, ch.SkillKey, ch.To); err != nil {
		return fmt.Errorf("learn: set maturity of %s: %w", ch.SkillKey, err)
	}
	if err := e.d.Store.ResetSkillStats(ctx, projectID, ch.SkillKey); err != nil {
		return fmt.Errorf("learn: reset stats of %s: %w", ch.SkillKey, err)
	}
	return e.recordDecision(ctx, projectID, "", "system", fmt.Sprintf("Skill `%s` %s.", ch.SkillKey, ch.Reason))
}
