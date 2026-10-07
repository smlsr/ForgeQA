package learn

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// ProposeGap implements strategies.Learner: S06 hands over a case no skill fits
// as soon as it finds one, before the run has finished.
func (e *Engine) ProposeGap(ctx context.Context, g strategies.Gap) error {
	_, err := e.proposeGap(ctx, "", g)
	return err
}

// proposeGap records a gap. All gaps of one test kind in a project share one
// open proposal; each case adds evidence to it.
func (e *Engine) proposeGap(ctx context.Context, runID string, g strategies.Gap) (Report, error) {
	switch {
	case g.ProjectID == "":
		return Report{}, invalid("gap needs a project id")
	case g.CaseID == "":
		return Report{}, invalid("gap needs a case id")
	case g.Kind == "":
		return Report{}, invalid("gap needs a test kind")
	}
	ev := []Evidence{{RunID: runID, CaseID: g.CaseID, Excerpt: gapExcerpt(g)}}
	return e.submit(ctx, g.ProjectID, KindGap, "gap:"+string(g.Kind), ev, func() (Draft, error) {
		return e.gapDraft(ctx, g)
	})
}

func gapExcerpt(g strategies.Gap) string {
	s := fmt.Sprintf("case %s needs kind %s; no skill fits", g.CaseID, g.Kind)
	if len(g.Reasons) > 0 {
		s += ": " + strings.Join(g.Reasons, "; ")
	}
	return s
}

// gapDraft suggests enabling, and pinning for the kind, the best catalog skill
// that proves the kind and is not enabled in the project. Without one it says
// why the enabled skills lost, or outlines the skill that is missing.
func (e *Engine) gapDraft(ctx context.Context, g strategies.Gap) (Draft, error) {
	d := Draft{Facts: map[string]string{
		"neededKinds": string(g.Kind),
		"acIds":       strings.Join(g.ACIDs, ","),
		"reasons":     strings.Join(g.Reasons, "; "),
	}}
	var why []string
	for _, a := range g.Alternatives {
		why = append(why, a.SkillKey+": "+a.WhyNot)
	}
	if len(why) > 0 {
		d.Facts["alternatives"] = strings.Join(why, "; ")
	}

	cands, err := e.enableCandidates(ctx, g.ProjectID, g.Kind)
	if err != nil {
		return Draft{}, err
	}
	if len(cands) == 0 {
		d.Summary = fmt.Sprintf("No skill in the catalog proves %s and is free to enable.", g.Kind)
		if len(why) > 0 {
			d.Summary += " Enabled skills were excluded: " + strings.Join(why, "; ") + "."
		} else {
			d.SkillOutline = fmt.Sprintf("A skill that proves %s cases: when to use it, how to author, what to assert.", g.Kind)
		}
		return d, nil
	}
	best := cands[0]
	body := common.StrategyBody{
		Key:    fmt.Sprintf("pin-%s-%s", g.Kind, best.Key),
		Title:  fmt.Sprintf("Use %s for %s cases", best.Key, g.Kind),
		Status: common.StrategyStatusDraft,
		Pins:   []common.StrategyPin{{Kind: g.Kind, SkillKey: best.Key}},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return Draft{}, fmt.Errorf("learn: encode strategy: %w", err)
	}
	if err := jsonschema.Validate("strategy", raw); err != nil {
		return Draft{}, fmt.Errorf("learn: gap strategy for %s: %w", g.Kind, err)
	}
	d.EnableSkill, d.StrategyBody, d.SkillKey = best.Key, &body, best.Key
	d.Summary = fmt.Sprintf("Enable %s and pin it for %s cases.", best.Key, g.Kind)
	return d, nil
}

var maturityRank = map[common.Maturity]int{
	common.MaturityApproved: 0, common.MaturityExperimental: 1, common.MaturityProposed: 2,
}

// enableCandidates are the catalog skills that prove kind, are not deprecated
// and are not enabled for the project, best maturity first.
func (e *Engine) enableCandidates(ctx context.Context, projectID string, kind common.TestKind) ([]common.SkillManifest, error) {
	catalog, err := e.deps.Source.Catalog(ctx)
	if err != nil {
		return nil, fmt.Errorf("learn: read skill catalog: %w", err)
	}
	var out []common.SkillManifest
	for _, m := range catalog {
		if m.Maturity == common.MaturityDeprecated || !provesKind(m, kind) {
			continue
		}
		if e.deps.Skills != nil {
			on, err := e.deps.Skills.Enabled(ctx, projectID, m.Key)
			if err != nil {
				return nil, fmt.Errorf("learn: is %s enabled in %s: %w", m.Key, projectID, err)
			}
			if on {
				continue
			}
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ri, rj := maturityRank[out[i].Maturity], maturityRank[out[j].Maturity]; ri != rj {
			return ri < rj
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}

func provesKind(m common.SkillManifest, kind common.TestKind) bool {
	for _, k := range m.Proves {
		if k == kind {
			return true
		}
	}
	return false
}
