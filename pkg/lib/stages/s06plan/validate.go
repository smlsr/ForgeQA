package s06plan

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// productionData matches test data that points at production records. Data
// written as synthetic is exempt: it may say it never uses production.
var productionData = regexp.MustCompile(`(?i)\b(?:production|prod|live)\b[^,;.]{0,30}\b(?:data|database|db|dump|snapshot|customers?|pii|records?|tenants?)\b|\breal (?:customers?|users?)\b`)

// validate checks a plan against the planner input. hard problems cannot be
// repaired by the stage; missing lists the criteria and NFRs without a case.
func validate(p planned, g *gathered) (hard, missing []string) {
	if len(p.Cases) == 0 {
		return []string{"the plan has no case"}, nil
	}
	known := map[string]bool{}
	for _, id := range g.in.ids() {
		known[id] = true
	}
	notApplicable := map[common.TestKind]string{}
	for _, d := range g.in.Applicability {
		if !d.Applicable {
			notApplicable[d.Kind] = reasonOf(d)
		}
	}
	covered := map[string]bool{}
	seen := map[string]bool{}
	for i, c := range p.Cases {
		label := fmt.Sprintf("case %d", i+1)
		if c.ID != "" {
			label = "case " + c.ID
		}
		switch {
		case c.ID == "":
			hard = append(hard, label+" has no id")
		case seen[c.ID]:
			hard = append(hard, label+" repeats an id")
		}
		seen[c.ID] = true
		if len(c.ACIDs) == 0 {
			hard = append(hard, label+" proves no criterion")
		}
		for _, id := range c.ACIDs {
			if !known[id] {
				hard = append(hard, fmt.Sprintf("%s names %s, which is not a criterion of the ticket", label, id))
				continue
			}
			covered[id] = true
		}
		if c.Kind == "" {
			hard = append(hard, label+" has no kind")
		} else if why, no := notApplicable[c.Kind]; no {
			hard = append(hard, fmt.Sprintf("%s has kind %s, which is not applicable: %s", label, c.Kind, why))
		}
		if len(g.envNames) > 0 && c.Environment != "" && !slices.Contains(g.envNames, c.Environment) {
			hard = append(hard, fmt.Sprintf("%s runs in %q, which is not one of %s", label, c.Environment, strings.Join(g.envNames, ", ")))
		}
		if dataIsProduction(c.Data) {
			hard = append(hard, label+" uses production data; use synthetic data only")
		}
	}
	for _, d := range p.Data {
		if dataIsProduction(d) {
			hard = append(hard, "the plan lists production data; use synthetic data only")
			break
		}
	}
	for _, id := range g.in.ids() {
		if !covered[id] {
			missing = append(missing, id)
		}
	}
	return hard, missing
}

func dataIsProduction(s string) bool {
	return !strings.Contains(strings.ToLower(s), "synthetic") && productionData.MatchString(s)
}

// reasonOf returns the reason of a decision without its "not applicable"
// prefix, so the stage can write one uniform line.
func reasonOf(d common.ApplicabilityDecision) string {
	r := strings.TrimSpace(d.Reason)
	low := strings.ToLower(r)
	if strings.HasPrefix(low, "not applicable") {
		r = strings.TrimSpace(r[len("not applicable"):])
		r = strings.TrimLeft(r, " -–—:")
	}
	if r == "" {
		r = "no reason recorded"
	}
	return r
}
