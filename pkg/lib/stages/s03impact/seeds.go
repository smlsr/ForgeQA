package s03impact

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Seeds are the starting points found in the ticket text.
type Seeds struct {
	Files     []string `json:"files,omitempty"`
	Symbols   []string `json:"symbols,omitempty"`
	Endpoints []string `json:"endpoints,omitempty"`
	Tables    []string `json:"tables,omitempty"`
}

// Count is the number of distinct seeds.
func (s Seeds) Count() int { return len(s.Files) + len(s.Symbols) + len(s.Endpoints) + len(s.Tables) }

// minRegexSeeds is the number of seeds from regular expressions at which the
// model extraction step is skipped.
const minRegexSeeds = 5

var (
	reSeedFile     = regexp.MustCompile("(?:^|[\\s`'\"(])((?:[\\w.-]+/)*[\\w.-]+\\.(?:go|ts|tsx|js|jsx|mjs|py|java|yaml|yml|json|sql|proto|graphql|gql|tf|env|example))\\b")
	reSeedEndpoint = regexp.MustCompile(`\b(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+(/[\w{}/:.\-]*)`)
	reSeedBarePath = regexp.MustCompile("(?:^|[\\s`'\"(])(/(?:api|v\\d+|internal|admin)(?:/[\\w{}:.\\-]+)+)")
	reSeedTableA   = regexp.MustCompile("(?i)\\btables?\\s+[`\"']?([a-z_][a-z0-9_]*)")
	reSeedTableB   = regexp.MustCompile("(?i)\\b([a-z_][a-z0-9_]*)\\s+table\\b")
	reSeedTableC   = regexp.MustCompile(`\bqa_[a-z0-9_]+\b`)
	reSeedSQL      = regexp.MustCompile(`(?i)\b(?:insert\s+into|update|delete\s+from|join)\s+([a-z_][a-z0-9_]*)`)
	reSeedCamel    = regexp.MustCompile(`\b[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]*)+\b`)
	reSeedSnake    = regexp.MustCompile(`\b[a-z][a-z0-9]*(?:_[a-z0-9]+)+\b`)
	reSeedCall     = regexp.MustCompile(`\b([A-Za-z_][\w]*(?:\.[A-Za-z_]\w*)*)\(\)`)
	reSeedTick     = regexp.MustCompile("`([A-Za-z_][\\w.]*)`")
)

var tableStopwords = map[string]bool{"the": true, "a": true, "an": true, "this": true, "that": true, "each": true, "every": true, "new": true, "existing": true, "same": true, "in": true, "of": true, "to": true, "and": true, "or": true, "with": true, "is": true, "if": true, "has": true, "no": true, "one": true, "any": true, "its": true, "for": true, "on": true, "by": true}

// ticketText joins the free text of a ticket that can name code.
func ticketText(t *common.Ticket) string {
	if t == nil {
		return ""
	}
	parts := []string{t.Summary, t.Why, t.What, t.Notes}
	for _, ac := range t.AcceptanceCriteria {
		parts = append(parts, ac.Text)
	}
	if t.TechnicalDetails != nil {
		parts = append(parts, strings.Join(t.TechnicalDetails.Services, "\n"))
	}
	return strings.Join(parts, "\n")
}

// ExtractSeeds finds file paths, API endpoints, table names and identifiers in prose.
func ExtractSeeds(text string) Seeds {
	var s Seeds
	set := func(dst *[]string, v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}
		for _, x := range *dst {
			if x == v {
				return
			}
		}
		*dst = append(*dst, v)
	}
	for _, m := range reSeedFile.FindAllStringSubmatch(text, -1) {
		set(&s.Files, strings.TrimPrefix(m[1], "./"))
	}
	for _, m := range reSeedEndpoint.FindAllStringSubmatch(text, -1) {
		set(&s.Endpoints, m[1]+" "+strings.TrimRight(m[2], ".,;:"))
	}
	for _, m := range reSeedBarePath.FindAllStringSubmatch(text, -1) {
		set(&s.Endpoints, strings.TrimRight(m[1], ".,;:"))
	}
	for _, re := range []*regexp.Regexp{reSeedTableA, reSeedTableB, reSeedSQL} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if !tableStopwords[strings.ToLower(m[1])] {
				set(&s.Tables, strings.ToLower(m[1]))
			}
		}
	}
	for _, m := range reSeedTableC.FindAllString(text, -1) {
		set(&s.Tables, m)
	}
	fileLike := func(v string) bool {
		return strings.Contains(v, "/") || strings.Contains(v, ".") && reSeedFile.MatchString(" "+v)
	}
	for _, m := range reSeedTick.FindAllStringSubmatch(text, -1) {
		if !fileLike(m[1]) {
			set(&s.Symbols, m[1])
		}
	}
	for _, m := range reSeedCall.FindAllStringSubmatch(text, -1) {
		set(&s.Symbols, m[1])
	}
	for _, m := range reSeedCamel.FindAllString(text, -1) {
		set(&s.Symbols, m)
	}
	for _, m := range reSeedSnake.FindAllString(text, -1) {
		if !strings.HasPrefix(m, "qa_") {
			set(&s.Symbols, m)
		}
	}
	sort.Strings(s.Files)
	sort.Strings(s.Symbols)
	sort.Strings(s.Endpoints)
	sort.Strings(s.Tables)
	return s
}

const seedSchema = `{"type":"object","properties":{"files":{"type":"array","items":{"type":"string"}},"symbols":{"type":"array","items":{"type":"string"}},"endpoints":{"type":"array","items":{"type":"string"}},"tables":{"type":"array","items":{"type":"string"}}}}`

const seedSystem = "You read a software ticket and list what it names in the code: file paths, symbols (functions, classes, types), HTTP endpoints as 'METHOD /path', and database tables. List only what the text states or clearly implies. Answer JSON with keys files, symbols, endpoints, tables."

// modelSeeds asks qa-planner for seeds when the text is prose. It returns the
// seeds and the cost. A model that cannot answer yields no seeds and no error:
// the regular-expression seeds stand. Only a budget stop is an error.
func modelSeeds(ctx context.Context, m ports.Models, runID, text string) (Seeds, int64, error) {
	schema := seedSchema
	resp, err := m.Complete(ctx, common.ModelRequest{
		Logical: "qa-planner", System: seedSystem, JSONSchema: &schema, MaxTokens: 600,
		Messages: []common.ModelMessage{{Role: "user", Content: text}},
		RunID:    runID, Stage: common.StageS03,
	})
	if err != nil {
		if isBudget(err) {
			return Seeds{}, 0, fmt.Errorf("s03impact: seed extraction: %w", err)
		}
		return Seeds{}, 0, nil
	}
	var s Seeds
	raw := resp.JSON
	if len(raw) == 0 {
		raw = json.RawMessage(resp.Text)
	}
	if json.Unmarshal(raw, &s) != nil {
		return Seeds{}, resp.CostUsdMicros, nil
	}
	capList := func(in []string) []string {
		if len(in) > 20 {
			in = in[:20]
		}
		return in
	}
	return Seeds{Files: capList(s.Files), Symbols: capList(s.Symbols), Endpoints: capList(s.Endpoints), Tables: capList(s.Tables)}, resp.CostUsdMicros, nil
}

func merge(a, b Seeds) Seeds {
	join := func(x, y []string) []string {
		seen := map[string]bool{}
		var out []string
		for _, v := range append(append([]string(nil), x...), y...) {
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		sort.Strings(out)
		return out
	}
	return Seeds{Files: join(a.Files, b.Files), Symbols: join(a.Symbols, b.Symbols), Endpoints: join(a.Endpoints, b.Endpoints), Tables: join(a.Tables, b.Tables)}
}
