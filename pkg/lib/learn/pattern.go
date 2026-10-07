package learn

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// detectPatterns looks for the same template change in many runs. Changes to
// one template of one skill whose diffs are at least SimilarityMin alike, in at
// least MinPatternRuns distinct runs, become one patch proposal for that
// template. When a template has several such groups the largest one wins, so
// the signature stays stable as evidence grows.
func (e *Engine) detectPatterns(ctx context.Context, projectID string) (Report, error) {
	all, err := e.deps.Source.AuthoringDiffs(ctx, projectID)
	if err != nil {
		return Report{}, fmt.Errorf("learn: read authoring diffs of %s: %w", projectID, err)
	}
	byTemplate := map[string][]AuthoringDiff{}
	var keys []string
	for _, d := range all {
		if d.RunID == "" || d.SkillKey == "" || d.TemplatePath == "" || strings.TrimSpace(d.Diff) == "" {
			continue
		}
		k := d.SkillKey + "\x00" + d.TemplatePath
		if _, ok := byTemplate[k]; !ok {
			keys = append(keys, k)
		}
		byTemplate[k] = append(byTemplate[k], d)
	}
	sort.Strings(keys)

	var rep Report
	var errs []error
	for _, k := range keys {
		diffs := byTemplate[k]
		sort.SliceStable(diffs, func(i, j int) bool {
			if diffs[i].RunID != diffs[j].RunID {
				return diffs[i].RunID < diffs[j].RunID
			}
			return diffs[i].CaseID < diffs[j].CaseID
		})
		texts := make([]string, len(diffs))
		for i, d := range diffs {
			texts[i] = d.Diff
		}
		sim := e.similarities(ctx, texts)
		var best []int
		bestRuns := 0
		for _, group := range clusters(sim, e.opts.SimilarityMin) {
			runs := map[string]bool{}
			for _, i := range group {
				runs[diffs[i].RunID] = true
			}
			if len(runs) >= e.opts.MinPatternRuns && len(runs) > bestRuns {
				best, bestRuns = group, len(runs)
			}
		}
		if best == nil {
			continue
		}
		exemplar := diffs[medoid(sim, best)]
		var ev []Evidence
		for _, i := range best {
			if len(ev) < maxEvidence {
				ev = append(ev, Evidence{RunID: diffs[i].RunID, CaseID: diffs[i].CaseID, Excerpt: diffs[i].Diff})
			}
		}
		runs := bestRuns
		r, err := e.submit(ctx, projectID, KindPattern, "pattern:"+exemplar.SkillKey+":"+exemplar.TemplatePath, ev, func() (Draft, error) {
			return Draft{
				Summary:  fmt.Sprintf("Authors changed %s of %s the same way in %d runs; patch the template.", exemplar.TemplatePath, exemplar.SkillKey, runs),
				SkillKey: exemplar.SkillKey,
				TemplatePatch: &TemplatePatch{
					SkillKey: exemplar.SkillKey, Path: exemplar.TemplatePath, Diff: exemplar.Diff, Content: exemplar.Content,
				},
				Facts: map[string]string{"runs": fmt.Sprint(runs)},
			}, nil
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		rep.add(r)
	}
	return rep, joinErrors(errs)
}
