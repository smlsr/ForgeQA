package strategies

import (
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Signal keys the engine understands beyond the generic equality match.
const (
	signalACMentions  = "ac.mentions"
	signalArea        = "area"
	signalMemoryDoNot = "memory.do_not"
)

// Score weights of STRATEGIES.md step 3.
const (
	weightSignal        = 1.0
	weightMentions      = 2.0
	weightExactArea     = 2.0
	bonusApproved       = 2.0
	bonusExperimental   = 1.0
	passRateFactor      = 2.0
	flakeRateFactor     = 3.0
	penaltyMediumCost   = 1.0
	penaltyHighCost     = 3.0
	scoreDecimalsFactor = 10000.0
)

func round4(v float64) float64 { return math.Round(v*scoreDecimalsFactor) / scoreDecimalsFactor }

func costRank(c common.CostClass) int {
	switch c {
	case common.CostClassMedium:
		return 1
	case common.CostClassHigh:
		return 2
	default:
		return 0
	}
}

func costPenalty(c common.CostClass) float64 {
	switch c {
	case common.CostClassMedium:
		return penaltyMediumCost
	case common.CostClassHigh:
		return penaltyHighCost
	default:
		return 0
	}
}

func maturityBonus(m common.Maturity) (float64, string) {
	switch m {
	case common.MaturityApproved:
		return bonusApproved, "maturity: approved"
	case common.MaturityExperimental:
		return bonusExperimental, "maturity: experimental"
	default:
		return 0, ""
	}
}

// lowerCeiling returns the stricter of two cost ceilings; an empty one is ignored.
func lowerCeiling(a, b common.CostClass) common.CostClass {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	case costRank(b) < costRank(a):
		return b
	default:
		return a
	}
}

// phrase matches value as a whole word or phrase in the lowercase text. A
// character in extra counts as part of a word.
func phrase(text, value, extra string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" {
		return false
	}
	re := regexp.MustCompile(`(^|[^a-z0-9` + regexp.QuoteMeta(extra) + `])` + regexp.QuoteMeta(v) + `($|[^a-z0-9` + regexp.QuoteMeta(extra) + `])`)
	return re.MatchString(text)
}

// signalSet is the facts a skill's signals are matched against.
type signalSet struct {
	corpus string
	doNot  []string
	values map[string][]string
}

func newSignalSet(c common.TestCase, in CaseInputs, doNot []string) signalSet {
	parts := append([]string{c.Target}, in.ACTexts...)
	parts = append(parts, c.Steps...)
	parts = append(parts, c.Expected...)
	vals := map[string][]string{}
	for k, v := range in.Signals {
		vals[k] = lowerAll(v)
	}
	vals[signalArea] = lowerAll(in.Areas)
	if in.Layer != "" {
		vals["layer"] = []string{strings.ToLower(string(in.Layer))}
	}
	return signalSet{corpus: strings.ToLower(strings.Join(parts, "\n")), doNot: doNot, values: vals}
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}

func (s signalSet) has(key, value string) bool {
	switch key {
	case signalACMentions:
		return phrase(s.corpus, value, "")
	case signalMemoryDoNot:
		for _, d := range s.doNot {
			if phrase(d, value, "_-") {
				return true
			}
		}
		return false
	}
	v := strings.ToLower(value)
	for _, x := range s.values[key] {
		if x == v {
			return true
		}
	}
	return false
}

// matched returns, per signal entry that matched at least once, the matched values.
type matchedSignal struct {
	key    string
	values []string
}

func (s signalSet) match(entries []map[string][]string) []matchedSignal {
	var out []matchedSignal
	for _, e := range entries {
		keys := make([]string, 0, len(e))
		for k := range e {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			var hit []string
			for _, v := range e[k] {
				if s.has(k, v) {
					hit = append(hit, v)
				}
			}
			if len(hit) > 0 {
				out = append(out, matchedSignal{key: k, values: hit})
			}
		}
	}
	return out
}

func signalWeight(key string) float64 {
	switch key {
	case signalACMentions:
		return weightMentions
	case signalArea:
		return weightExactArea
	default:
		return weightSignal
	}
}

// vetoes returns the first veto key and value that applies to skill, or "".
// A MEMORY do_not entry that names the skill key vetoes it without a declared signal.
func vetoes(m common.SkillManifest, s signalSet) (key, value string) {
	if s.has(signalMemoryDoNot, m.Key) {
		return signalMemoryDoNot, m.Key
	}
	if hit := s.match(m.Applicability.VetoSignals); len(hit) > 0 {
		return hit[0].key, hit[0].values[0]
	}
	return "", ""
}

// strategyMatches reports whether every condition of the strategy holds.
func strategyMatches(st common.StrategyBody, in CaseInputs) bool {
	sc := st.AppliesWhen
	if sc == nil {
		return true
	}
	if len(sc.Layer) > 0 && !containsLayer(sc.Layer, in.Layer) {
		return false
	}
	if len(sc.Area) > 0 && !anyGlob(sc.Area, in.Areas) {
		return false
	}
	if sc.Not != nil && len(sc.Not.Area) > 0 && anyGlob(sc.Not.Area, in.Areas) {
		return false
	}
	return true
}

func containsLayer(list []common.Layer, l common.Layer) bool {
	for _, x := range list {
		if x == l {
			return true
		}
	}
	return false
}

func anyGlob(patterns, names []string) bool {
	for _, p := range patterns {
		for _, n := range names {
			if ok, err := path.Match(p, n); err == nil && ok {
				return true
			}
		}
	}
	return false
}

// specificity counts the conditions of a strategy; more conditions win.
func specificity(st common.StrategyBody) int {
	sc := st.AppliesWhen
	if sc == nil {
		return 0
	}
	n := len(sc.Layer) + len(sc.Area)
	if sc.Not != nil {
		n += len(sc.Not.Area)
	}
	return n
}

// firstMatching returns the most specific active strategy that applies, ties by key.
func firstMatching(list []common.StrategyBody, in CaseInputs) *common.StrategyBody {
	ordered := make([]common.StrategyBody, 0, len(list))
	for _, st := range list {
		if st.Status == common.StrategyStatusActive {
			ordered = append(ordered, st)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if si, sj := specificity(ordered[i]), specificity(ordered[j]); si != sj {
			return si > sj
		}
		return ordered[i].Key < ordered[j].Key
	})
	for i := range ordered {
		if strategyMatches(ordered[i], in) {
			return &ordered[i]
		}
	}
	return nil
}

func historyTerm(st SkillStats) (float64, string) {
	if st.Runs <= 0 {
		return 0, ""
	}
	pass := float64(st.Passes) / float64(st.Runs)
	flake := float64(st.Flakes) / float64(st.Runs)
	v := pass*passRateFactor - flake*flakeRateFactor
	return v, fmt.Sprintf("history: pass rate %.2f, flake rate %.2f (%+.2f)", pass, flake, v)
}
