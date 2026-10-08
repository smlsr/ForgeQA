package s03impact

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/rs/zerolog"
	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Confidence of an area tag by source. A tag below [AppliedThreshold] is only proposed.
const (
	RuleConfidence     = 1.0
	KeywordConfidence  = 0.7
	AppliedThreshold   = 0.6
	LabelPrefix        = "area:"
	areaSystemPrompt   = "You tag a software ticket with product areas. Use only the area slugs listed. Answer JSON {\"tags\":[{\"area\":\"<slug>\",\"confidence\":<0 to 1>}]} with a tag only when the ticket or its impact touches that area."
	areaResponseSchema = `{"type":"object","properties":{"tags":{"type":"array","items":{"type":"object","properties":{"area":{"type":"string"},"confidence":{"type":"number"}},"required":["area","confidence"]}}},"required":["tags"]}`
	maxImpactInPrompt  = 40
	areasConfigPath    = ".forge/qa/areas.yaml"
)

// AreaRule is the deterministic rule set of one area (the rules column of qa_areas).
type AreaRule struct {
	Slug           string
	Title          string
	PathGlobs      []string
	SymbolPrefixes []string
	OpenAPITags    []string
	Keywords       []string
	// Component is the tracker component set when the area is applied. Empty
	// means none.
	Component string
}

func strList(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// foldRule adds the keys of one rule object to r. It accepts path, paths and
// pathGlobs for globs, so both the examples and the qa_areas column parse.
func foldRule(v any, r *AreaRule) {
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			foldRule(x, r)
		}
	case map[string]any:
		for k, x := range t {
			switch strings.ToLower(k) {
			case "path", "paths", "pathglobs", "glob", "globs":
				r.PathGlobs = append(r.PathGlobs, strList(x)...)
			case "symbolprefixes", "symbolprefix", "symbols":
				r.SymbolPrefixes = append(r.SymbolPrefixes, strList(x)...)
			case "openapitags", "openapitag", "tags":
				r.OpenAPITags = append(r.OpenAPITags, strList(x)...)
			case "keywords", "keyword":
				r.Keywords = append(r.Keywords, strList(x)...)
			}
		}
	}
}

// RuleFromJSON builds the rule of an area from the JSON of qa_areas.rules.
func RuleFromJSON(slug, title string, rules json.RawMessage) (AreaRule, error) {
	r := AreaRule{Slug: slug, Title: title}
	if len(rules) == 0 {
		return r, nil
	}
	var v any
	if err := json.Unmarshal(rules, &v); err != nil {
		return r, fmt.Errorf("s03impact: area %s rules: %w", slug, err)
	}
	foldRule(normalize(v), &r)
	return r, nil
}

// ParseAreaRules reads .forge/qa/areas.yaml.
func ParseAreaRules(data []byte) ([]AreaRule, error) {
	var doc struct {
		Areas []struct {
			Slug      string `yaml:"slug"`
			Title     string `yaml:"title"`
			Component string `yaml:"component"`
			Rules     any    `yaml:"rules"`
		} `yaml:"areas"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("s03impact: parse areas.yaml: %w", err)
	}
	var out []AreaRule
	for _, a := range doc.Areas {
		if a.Slug == "" {
			continue
		}
		r := AreaRule{Slug: a.Slug, Title: a.Title, Component: a.Component}
		foldRule(normalize(a.Rules), &r)
		out = append(out, r)
	}
	return out, nil
}

// areaFacts is what the rules look at.
type areaFacts struct {
	Paths   []string
	Symbols []string
	Tags    []string
	Text    string
}

func (r AreaRule) matches(f areaFacts) (ok bool, conf float64) {
	for _, p := range f.Paths {
		if matchAny(r.PathGlobs, p) {
			return true, RuleConfidence
		}
	}
	for _, s := range f.Symbols {
		for _, pre := range r.SymbolPrefixes {
			if pre != "" && strings.HasPrefix(s, pre) {
				return true, RuleConfidence
			}
		}
	}
	for _, t := range f.Tags {
		for _, want := range r.OpenAPITags {
			if strings.EqualFold(t, want) {
				return true, RuleConfidence
			}
		}
	}
	low := strings.ToLower(f.Text)
	for _, kw := range r.Keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		if regexp.MustCompile(`(?:^|[^\pL\pN_])` + regexp.QuoteMeta(strings.ToLower(kw)) + `(?:$|[^\pL\pN_])`).MatchString(low) {
			return true, KeywordConfidence
		}
	}
	return false, 0
}

// tagByRules applies every rule that matches and reports which areas were left over.
func tagByRules(rules []AreaRule, f areaFacts) (tags common.AreaTags, unmatched []AreaRule) {
	for _, r := range rules {
		ok, conf := r.matches(f)
		if !ok {
			unmatched = append(unmatched, r)
			continue
		}
		tag := common.AreaTag{Area: r.Slug, Confidence: conf, Source: common.DecisionSourceRule}
		tags.Applied = append(tags.Applied, tag)
	}
	return tags, unmatched
}

// tagByModel asks qa-planner about the areas no rule matched. A tag at or above
// AppliedThreshold is applied; a lower one is proposed. Slugs the model invents
// are dropped. A model that fails changes nothing; only a budget stop is an error.
func tagByModel(ctx context.Context, m ports.Models, runID, ticket string, impact common.ImpactSet, left []AreaRule) (applied, proposed []common.AreaTag, cost int64, err error) {
	if m == nil || len(left) == 0 {
		return nil, nil, 0, nil
	}
	var b strings.Builder
	b.WriteString("Areas:\n")
	known := map[string]bool{}
	for _, a := range left {
		known[a.Slug] = true
		fmt.Fprintf(&b, "- %s: %s\n", a.Slug, a.Title)
	}
	b.WriteString("\nTicket:\n" + ticket + "\n\nImpacted files:\n")
	for i, f := range impact.Files {
		if i >= maxImpactInPrompt {
			break
		}
		b.WriteString("- " + f + "\n")
	}
	b.WriteString("\nImpacted symbols:\n")
	for i, s := range impact.Symbols {
		if i >= maxImpactInPrompt {
			break
		}
		b.WriteString("- " + s + "\n")
	}
	schema := areaResponseSchema
	resp, err := m.Complete(ctx, common.ModelRequest{
		Logical: "qa-planner", System: areaSystemPrompt, JSONSchema: &schema, MaxTokens: 400,
		Messages: []common.ModelMessage{{Role: "user", Content: b.String()}},
		RunID:    runID, Stage: common.StageS03,
	})
	if err != nil {
		if isBudget(err) {
			return nil, nil, 0, fmt.Errorf("s03impact: area tagging: %w", err)
		}
		return nil, nil, 0, nil
	}
	raw := resp.JSON
	if len(raw) == 0 {
		raw = json.RawMessage(resp.Text)
	}
	var out struct {
		Tags []struct {
			Area       string  `json:"area"`
			Confidence float64 `json:"confidence"`
		} `json:"tags"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return nil, nil, resp.CostUsdMicros, nil
	}
	seen := map[string]bool{}
	for _, t := range out.Tags {
		if !known[t.Area] || seen[t.Area] {
			continue
		}
		seen[t.Area] = true
		conf := min(max(t.Confidence, 0), 1)
		tag := common.AreaTag{Area: t.Area, Confidence: conf, Source: common.DecisionSourceModel}
		if conf >= AppliedThreshold {
			applied = append(applied, tag)
		} else {
			proposed = append(proposed, tag)
		}
	}
	return applied, proposed, resp.CostUsdMicros, nil
}

func sortTags(t []common.AreaTag) {
	sort.Slice(t, func(i, j int) bool { return t[i].Area < t[j].Area })
}

// writeLabels adds area:<slug> labels to the ticket and sets configured
// components. Labels are only added, never removed. A dry run logs what it would write.
func writeLabels(ctx context.Context, tr ports.Tracker, key string, applied []common.AreaTag, components map[string]string, dryRun bool, log zerolog.Logger) error {
	if tr == nil || key == "" || len(applied) == 0 {
		return nil
	}
	var labels, comps []string
	for _, t := range applied {
		labels = append(labels, LabelPrefix+t.Area)
		if c := components[t.Area]; c != "" {
			comps = append(comps, c)
		}
	}
	sort.Strings(labels)
	comps = sortedUnique(comps)
	if dryRun {
		log.Info().Str("ticket", key).Strs("add_labels", labels).Strs("components", comps).Msg("s03 would write area labels")
		return nil
	}
	if err := tr.SetLabels(ctx, key, labels, nil); err != nil {
		return fmt.Errorf("s03impact: label %s: %w", key, err)
	}
	if len(comps) > 0 {
		if err := tr.SetFields(ctx, key, map[string]any{"components": comps}); err != nil {
			return fmt.Errorf("s03impact: components of %s: %w", key, err)
		}
	}
	return nil
}
