package learn

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	reDQuote = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	reSQuote = regexp.MustCompile(`'(?:[^'\\]|\\.)*'`)
	reBQuote = regexp.MustCompile("`[^`]*`")
	reNumber = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
	reIdent  = regexp.MustCompile(`([A-Za-z_])\d+\b`)
)

// templateLines reduces a template to its structure: one entry per distinct
// non-empty line with string literals and numbers replaced by placeholders.
func templateLines(t string) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range strings.Split(t, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		l = reDQuote.ReplaceAllString(l, `"_"`)
		l = reSQuote.ReplaceAllString(l, `'_'`)
		l = reBQuote.ReplaceAllString(l, "`_`")
		l = reIdent.ReplaceAllString(l, "${1}N")
		l = reNumber.ReplaceAllString(l, "N")
		l = reSpace.ReplaceAllString(l, " ")
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out
}

func jaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	set := map[string]bool{}
	for _, x := range a {
		set[x] = true
	}
	inter := 0
	union := len(set)
	seen := map[string]bool{}
	for _, x := range b {
		if seen[x] {
			continue
		}
		seen[x] = true
		if set[x] {
			inter++
		} else {
			union++
		}
	}
	return float64(inter) / float64(union)
}

type authoredStructure struct {
	a     Authored
	lines []string
}

// detectPatterns proposes a template patch for a skill when at least
// PatternMinRuns runs authored templates with the same structure.
func (e *Engine) detectPatterns(ctx context.Context, projectID string) ([]Proposal, error) {
	all, err := e.d.Store.Authored(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("learn: read authored templates: %w", err)
	}
	bySkill := map[string][]authoredStructure{}
	var skills []string
	for _, a := range all {
		if _, ok := bySkill[a.SkillKey]; !ok {
			skills = append(skills, a.SkillKey)
		}
		bySkill[a.SkillKey] = append(bySkill[a.SkillKey], authoredStructure{a, templateLines(a.Template)})
	}
	slices.Sort(skills)
	var created []Proposal
	var errs []error
	for _, skill := range skills {
		for _, cluster := range clusterTemplates(bySkill[skill], e.cfg.PatternSimilarity) {
			if distinctRuns(cluster, func(s authoredStructure) string { return s.a.RunID }) < e.cfg.PatternMinRuns {
				continue
			}
			ev := make([]Evidence, 0, len(cluster))
			for _, s := range cluster {
				ev = append(ev, Evidence{RunID: s.a.RunID, CaseID: s.a.CaseID, Excerpt: excerpt(s.a.Path + ": " + strings.Join(s.lines[:min(3, len(s.lines))], " | "))})
			}
			shared := sharedLines(cluster)
			if len(shared) == 0 {
				continue
			}
			content := strings.Join(shared, "\n") + "\n"
			target := "skills/" + skill + "/templates/" + path.Base(cluster[0].a.Path) + ".tmpl"
			d := Draft{
				Signature:     "pattern:" + skill + ":" + shortHash(content),
				Summary:       fmt.Sprintf("%d runs author the same %s template structure", len(cluster), skill),
				SkillKey:      skill,
				TemplatePatch: &TemplatePatch{SkillKey: skill, Path: target, Content: content},
			}
			p, err := e.create(ctx, projectID, KindPattern, ev, d)
			if p != nil {
				created = append(created, *p)
			}
			if err != nil {
				errs = append(errs, err)
			}
		}
	}
	return created, errors.Join(errs...)
}

// clusterTemplates groups templates whose structure overlaps the seed's by at
// least threshold, keeping one template per run in a cluster.
func clusterTemplates(items []authoredStructure, threshold float64) [][]authoredStructure {
	used := make([]bool, len(items))
	var out [][]authoredStructure
	for i := range items {
		if used[i] {
			continue
		}
		used[i] = true
		cluster := []authoredStructure{items[i]}
		runs := map[string]bool{items[i].a.RunID: true}
		for j := i + 1; j < len(items); j++ {
			if used[j] || runs[items[j].a.RunID] || jaccard(items[i].lines, items[j].lines) < threshold {
				continue
			}
			used[j] = true
			runs[items[j].a.RunID] = true
			cluster = append(cluster, items[j])
		}
		out = append(out, cluster)
	}
	return out
}

// sharedLines are the lines every template of the cluster has, in the order of
// the first one.
func sharedLines(cluster []authoredStructure) []string {
	var out []string
	for _, l := range cluster[0].lines {
		all := true
		for _, s := range cluster[1:] {
			if !slices.Contains(s.lines, l) {
				all = false
				break
			}
		}
		if all {
			out = append(out, l)
		}
	}
	return out
}
