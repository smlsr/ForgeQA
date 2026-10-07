package learn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

var costRank = map[common.CostClass]int{common.CostClassLow: 0, common.CostClassMedium: 1, common.CostClassHigh: 2}

// detectGaps proposes, per test kind, a skill to enable or pin for the cases
// the selector could not cover. All gaps of one kind in a project share one open
// proposal; later runs add evidence to it.
func (e *Engine) detectGaps(ctx context.Context, rf RunFinished) ([]Proposal, error) {
	cases := map[string]common.TestCase{}
	for _, c := range rf.Cases {
		cases[c.ID] = c
	}
	byKind := map[common.TestKind][]Evidence{}
	for _, s := range rf.Selections {
		if !s.Gap {
			continue
		}
		c, ok := cases[s.CaseID]
		if !ok || c.Kind == "" {
			continue
		}
		byKind[c.Kind] = append(byKind[c.Kind], Evidence{
			RunID: rf.Run.ID, CaseID: c.ID,
			Excerpt: excerpt(fmt.Sprintf("no skill fits %s case %s: %s", c.Kind, c.ID, c.Target)),
		})
	}
	kinds := make([]common.TestKind, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)

	var created []Proposal
	var errs []error
	for _, kind := range kinds {
		d, err := e.gapDraft(ctx, rf.Run.ProjectID, kind, rf.Facts)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		p, err := e.create(ctx, rf.Run.ProjectID, KindGap, byKind[kind], d)
		if p != nil {
			created = append(created, *p)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return created, errors.Join(errs...)
}

// gapDraft suggests the cheapest catalog skill that proves kind and the
// strategy that pins it. With no catalog skill the draft says so, and a person
// can ask for a new skill with a human proposal.
func (e *Engine) gapDraft(ctx context.Context, projectID string, kind common.TestKind, facts common.SelectionFacts) (Draft, error) {
	d := Draft{
		Signature:   "gap:" + string(kind),
		Summary:     fmt.Sprintf("Selection gap for %s tests", kind),
		NeededKinds: []common.TestKind{kind},
		Impact:      facts.Signals,
	}
	if e.d.Catalog == nil {
		d.Note = fmt.Sprintf("No catalog is configured; enable a skill that proves %s or propose one.", kind)
		return d, nil
	}
	cands, err := e.d.Catalog.ForKind(ctx, kind)
	if err != nil {
		return Draft{}, fmt.Errorf("learn: catalog for %s: %w", kind, err)
	}
	cands = slices.DeleteFunc(slices.Clone(cands), func(m common.SkillManifest) bool { return m.Maturity == common.MaturityDeprecated })
	if len(cands) == 0 {
		d.Note = fmt.Sprintf("No catalog skill proves %s; propose a new skill.", kind)
		return d, nil
	}
	slices.SortFunc(cands, func(a, b common.SkillManifest) int {
		if c := costRank[a.Applicability.CostClass] - costRank[b.Applicability.CostClass]; c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	pick := cands[0]
	if e.d.Skills != nil {
		for _, m := range cands {
			on, err := e.d.Skills.Enabled(ctx, projectID, m.Key)
			if err != nil {
				return Draft{}, fmt.Errorf("learn: skill %s enabled: %w", m.Key, err)
			}
			if !on {
				pick = m
				d.EnableSkill = m.Key
				break
			}
		}
	}
	d.SkillKey = pick.Key
	body := common.StrategyBody{
		Key:    "learned-" + string(kind),
		Title:  fmt.Sprintf("Use %s for %s tests", pick.Key, kind),
		Status: common.StrategyStatusDraft,
		Pins:   []common.StrategyPin{{Kind: kind, SkillKey: pick.Key}},
	}
	if err := validate("strategy", body); err != nil {
		return Draft{}, err
	}
	d.StrategyBody = &body
	d.Note = fmt.Sprintf("Pin %s for %s cases", pick.Key, kind)
	if d.EnableSkill != "" {
		d.Note += " and enable it for the project"
	}
	return d, nil
}

// validate checks v against the named schema in schemas/.
func validate(schema string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("learn: encode %s: %w", schema, err)
	}
	if err := jsonschema.Validate(schema, raw); err != nil {
		return fmt.Errorf("learn: draft is not a valid %s: %w", schema, err)
	}
	return nil
}
