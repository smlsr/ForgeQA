package s09execute

import (
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runners"
)

// mapper maps junit tests to the plan cases of one group.
type mapper struct {
	cases   []common.TestCase
	acs     []acMatcher
	caseRes []*regexp.Regexp
	used    map[string]int
}

type acMatcher struct {
	id string
	re *regexp.Regexp
}

func newMapper(cases []common.TestCase) *mapper {
	m := &mapper{cases: cases, used: map[string]int{}}
	seen := map[string]bool{}
	for _, c := range cases {
		m.caseRes = append(m.caseRes, tokenRe(c.ID))
		for _, ac := range c.ACIDs {
			if !seen[ac] {
				seen[ac] = true
				m.acs = append(m.acs, acMatcher{id: ac, re: acRe(ac)})
			}
		}
	}
	return m
}

// tokenRe matches id as a whole token: not inside a longer identifier.
func tokenRe(id string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^A-Za-z0-9])` + regexp.QuoteMeta(id) + `(?:[^A-Za-z0-9]|$)`)
}

var idParts = regexp.MustCompile(`[A-Za-z]+|[0-9]+`)

// acRe matches an AC id in a test name in the spellings tests use: AC-1, AC1,
// AC_1, ac-1 and Go's TestX_AC1_y or TestAC1. AC-1 is never found in AC-10.
func acRe(id string) *regexp.Regexp {
	parts := idParts.FindAllString(id, -1)
	if len(parts) == 0 {
		return regexp.MustCompile(`$^`)
	}
	quoted := make([]string, len(parts))
	for i, p := range parts {
		quoted[i] = regexp.QuoteMeta(p)
	}
	body := strings.Join(quoted, `[-_ .]?`)
	return regexp.MustCompile(`(?:(?:^|[^A-Za-z0-9])(?i:` + body + `)|[a-z]` + body + `)(?:[^0-9]|$)`)
}

// caseFor returns the plan case a test proves, or "".
func (m *mapper) caseFor(tc runners.TestCase) string {
	text := tc.Class + " " + tc.Name
	for _, key := range []string{"caseId", "case"} {
		if v := tc.Properties[key]; v != "" {
			for _, c := range m.cases {
				if c.ID == v {
					return m.take(c.ID)
				}
			}
		}
	}
	for i, re := range m.caseRes {
		if re.MatchString(text) {
			return m.take(m.cases[i].ID)
		}
	}
	acID := ""
	if v := tc.Properties["ac"]; v != "" {
		acID = v
	}
	if acID == "" {
		best := -1
		for _, a := range m.acs {
			if loc := a.re.FindStringIndex(text); loc != nil && (best < 0 || loc[0] < best) {
				best, acID = loc[0], a.id
			}
		}
	}
	if acID != "" {
		var cands []string
		for _, c := range m.cases {
			for _, ac := range c.ACIDs {
				if ac == acID {
					cands = append(cands, c.ID)
					break
				}
			}
		}
		if len(cands) > 0 {
			for _, c := range m.cases {
				if t := strings.ToLower(strings.TrimSpace(c.Target)); t != "" && strings.Contains(strings.ToLower(text), t) {
					for _, id := range cands {
						if id == c.ID {
							return m.take(id)
						}
					}
				}
			}
			sort.SliceStable(cands, func(i, j int) bool { return m.used[cands[i]] < m.used[cands[j]] })
			return m.take(cands[0])
		}
	}
	for _, c := range m.cases {
		if t := strings.ToLower(strings.TrimSpace(c.Target)); len(t) >= 4 && strings.Contains(strings.ToLower(text), t) {
			return m.take(c.ID)
		}
	}
	return ""
}

func (m *mapper) take(id string) string {
	m.used[id]++
	return id
}
