package scenario

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Cost classes of a route, cheapest first.
const (
	CostLow    = "low"
	CostMedium = "medium"
	CostHigh   = "high"
)

// Route is one row of the route catalog (voice.yaml routes[], V-005
// qa_voice_routes). Dest is the route user, for example 12345-deepl.
type Route struct {
	Dest             string   `json:"dest"`
	Features         []string `json:"features"`
	Languages        []string `json:"languages"`
	Vendors          []string `json:"vendors,omitempty"`
	RequiredSecrets  []string `json:"requiredSecrets,omitempty"`
	EnabledIn        []string `json:"enabledIn,omitempty"`
	CostClass        string   `json:"costClass"`
	GreetingLeadInMs int      `json:"greetingLeadInMs,omitempty"`
	Notes            string   `json:"notes,omitempty"`
}

// Need is what a voice case requires of a route.
type Need struct {
	Features  []string
	Languages []string
}

// SelectOptions narrows the catalog.
type SelectOptions struct {
	// Env is the environment the run happens in: ci, local or staging. Empty means ci.
	Env string
	// AllowCostly admits routes of cost class high.
	AllowCostly bool
}

// DefaultLeadInMs is the lead-in when the route does not name one.
const DefaultLeadInMs = 3000

func costRank(c string) int {
	switch c {
	case CostLow:
		return 0
	case CostMedium:
		return 1
	default:
		return 2
	}
}

func lowerSet(in []string) map[string]bool {
	out := map[string]bool{}
	for _, s := range in {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out[s] = true
		}
	}
	return out
}

func langSet(in []string) map[string]bool {
	out := map[string]bool{}
	for _, s := range in {
		if p := primaryLang(s); p != "" {
			out[p] = true
		} else if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out[s] = true
		}
	}
	return out
}

func (r Route) offers(need Need, env string) bool {
	if len(r.EnabledIn) > 0 {
		ok := false
		for _, e := range r.EnabledIn {
			if strings.EqualFold(e, env) {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	have := lowerSet(r.Features)
	for _, f := range need.Features {
		if !have[strings.ToLower(f)] {
			return false
		}
	}
	langs := langSet(r.Languages)
	for _, l := range need.Languages {
		if !langs[l] {
			return false
		}
	}
	return true
}

// SelectRoute picks the cheapest enabled route that offers every needed feature
// and language: lowest cost class, then fewest surplus features, then dest. It
// returns the route and the reason it was chosen. When no route fits it returns
// an error wrapping ports.ErrNoRoute whose text says why, including routes that
// were skipped only for cost.
func SelectRoute(routes []Route, need Need, opts SelectOptions) (Route, string, error) {
	env := opts.Env
	if env == "" {
		env = "ci"
	}
	var fit []Route
	costlySkipped := 0
	for _, r := range routes {
		if !r.offers(need, env) {
			continue
		}
		if r.CostClass == CostHigh && !opts.AllowCostly {
			costlySkipped++
			continue
		}
		fit = append(fit, r)
	}
	if len(fit) == 0 {
		msg := fmt.Sprintf("no route enabled in %s offers features [%s] and languages [%s]",
			env, strings.Join(need.Features, ", "), strings.Join(need.Languages, ", "))
		if costlySkipped > 0 {
			msg += fmt.Sprintf("; %d high-cost route(s) fit but need allow-costly or an approver", costlySkipped)
		}
		return Route{}, msg, fmt.Errorf("%w: %s", ports.ErrNoRoute, msg)
	}
	sort.SliceStable(fit, func(i, j int) bool {
		a, b := fit[i], fit[j]
		if ra, rb := costRank(a.CostClass), costRank(b.CostClass); ra != rb {
			return ra < rb
		}
		if len(a.Features) != len(b.Features) {
			return len(a.Features) < len(b.Features)
		}
		return a.Dest < b.Dest
	})
	best := fit[0]
	reason := fmt.Sprintf("route %s offers features [%s] and languages [%s]; cost %s; %d of %d routes fit",
		best.Dest, joinOrNone(need.Features), joinOrNone(need.Languages), best.CostClass, len(fit), len(routes))
	return best, reason, nil
}

func joinOrNone(in []string) string {
	if len(in) == 0 {
		return "none"
	}
	return strings.Join(in, ", ")
}

// featureRules maps wording in a ticket, its steps or its expected results to
// the route feature it implies. Detection is deterministic so route choice does
// not drift between runs.
var featureRules = []struct {
	feature string
	re      *regexp.Regexp
}{
	{"translation", regexp.MustCompile(`(?i)translat|bilingual|interpret`)},
	{"numbers", amountMention},
	{"glossary", regexp.MustCompile(`(?i)glossary|terminolog`)},
	{"dlp", regexp.MustCompile(`(?i)\bdlp\b|redact`)},
	{"ignoretags", regexp.MustCompile(`(?i)ignore[ -]?tags?|acronym`)},
	{"empathy_scoring", regexp.MustCompile(`(?i)empath`)},
	{"qa_scoring", regexp.MustCompile(`(?i)\bqa[ _-]scor`)},
	{"translation_scoring", regexp.MustCompile(`(?i)translation[ _-]scor`)},
}

var amountMention = regexp.MustCompile(`(?i)\d+[.,]\d{2}\b|\bamounts?\b|\bcurrency\b`)

// DetectFeatures returns the route features the texts imply, sorted.
func DetectFeatures(texts ...string) []string {
	set := map[string]bool{}
	for _, text := range texts {
		for _, rule := range featureRules {
			if rule.re.MatchString(text) {
				set[rule.feature] = true
			}
		}
	}
	return sortedKeys(set)
}

func mergeSorted(a, b []string) []string {
	set := map[string]bool{}
	for _, s := range a {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			set[s] = true
		}
	}
	for _, s := range b {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			set[s] = true
		}
	}
	return sortedKeys(set)
}
