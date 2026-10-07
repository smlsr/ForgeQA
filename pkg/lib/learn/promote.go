package learn

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// PromoteSkills decides every experimental skill of a project from its results.
// A skill whose flake rate is above its demoteOnFlakeRate, over at least
// MinRunsBeforeDemote runs, goes back to proposed and is disabled. A skill with
// promoteAfterGreenRuns green runs and a flake rate below the limit becomes
// approved for the project. The thresholds come from the skill's learning
// block, then the project's learning config, then the defaults. Each change is
// recorded in the MEMORY strategies section. An engine without a Registry has
// no skills to manage and returns nothing.
func (e *Engine) PromoteSkills(ctx context.Context, projectID string) ([]Promotion, error) {
	if e.deps.Registry == nil {
		return nil, nil
	}
	skills, err := e.deps.Registry.Experimental(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("learn: list experimental skills of %s: %w", projectID, err)
	}
	var out []Promotion
	var errs []error
	for _, m := range skills {
		if m.Maturity != common.MaturityExperimental {
			continue
		}
		res, err := e.deps.Source.SkillOutcomes(ctx, projectID, m.Key)
		if err != nil {
			errs = append(errs, fmt.Errorf("learn: results of %s in %s: %w", m.Key, projectID, err))
			continue
		}
		need, limit := e.thresholds(ctx, projectID, m)
		rate := res.FlakeRate()
		p := Promotion{ProjectID: projectID, SkillKey: m.Key, From: common.MaturityExperimental, GreenRuns: res.GreenRuns, FlakeRate: rate}
		var body string
		switch {
		case res.Runs >= e.opts.MinRunsBeforeDemote && rate > limit:
			p.To = common.MaturityProposed
			if err := e.deps.Registry.SetMaturity(ctx, projectID, m.Key, p.To, false); err != nil {
				errs = append(errs, fmt.Errorf("learn: demote %s in %s: %w", m.Key, projectID, err))
				continue
			}
			body = fmt.Sprintf("Skill `%s` demoted to proposed and disabled: flake rate %.2f over %d runs is above %.2f.", m.Key, rate, res.Runs, limit)
		case res.GreenRuns >= need && rate < limit:
			p.To = common.MaturityApproved
			if err := e.deps.Registry.SetMaturity(ctx, projectID, m.Key, p.To, true); err != nil {
				errs = append(errs, fmt.Errorf("learn: promote %s in %s: %w", m.Key, projectID, err))
				continue
			}
			body = fmt.Sprintf("Skill `%s` promoted to approved: %d green runs (needs %d), flake rate %.2f.", m.Key, res.GreenRuns, need, rate)
		default:
			continue
		}
		e.recordDecision(ctx, projectID, body, common.MemorySource{Kind: common.MemorySourceKindRunLearning, Actor: "learner"}, "")
		out = append(out, p)
	}
	return out, joinErrors(errs)
}
