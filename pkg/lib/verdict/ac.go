package verdict

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// acEval is the working result of one criterion.
type acEval struct {
	result  common.AcResult
	tests   []Test
	failing []Test
}

func skippedAC(ac common.AcceptanceCriterion) bool {
	for _, t := range ac.Tags {
		switch strings.ToLower(t) {
		case acTagProposed, acTagDeclined:
			return true
		}
	}
	return false
}

const (
	acTagProposed = "proposed"
	acTagDeclined = "declined"
)

func executed(ts []Test) []Test {
	var out []Test
	for _, t := range ts {
		if t.Status != common.TestStatusSkipped {
			out = append(out, t)
		}
	}
	return out
}

// evalAC applies the per-AC rules of PIPELINE.md S10.
func evalAC(ac common.AcceptanceCriterion, caseIDs []string, byCase map[string][]Test) acEval {
	ev := acEval{result: common.AcResult{ACID: ac.ID, CaseIDs: caseIDs}}
	if skippedAC(ac) {
		ev.result.Status = common.AcStatusNa
		ev.result.Reasons = []string{ReasonNotApplicable}
		return ev
	}
	var failReasons, riskReasons []string
	ranAny := false
	for _, id := range caseIDs {
		ts := byCase[id]
		ev.tests = append(ev.tests, ts...)
		if len(executed(ts)) == 0 {
			riskReasons = append(riskReasons, fmt.Sprintf("%s: %s", ReasonCaseNotExecuted, id))
			continue
		}
		ranAny = true
	}
	if !ranAny {
		ev.result.Status = common.AcStatusRisk
		ev.result.Reasons = []string{ReasonNoExecutedTests}
		return ev
	}
	for _, t := range ev.tests {
		switch {
		case t.Status == common.TestStatusSkipped:
			riskReasons = append(riskReasons, fmt.Sprintf("%s: %s", ReasonSkippedTests, t.Name))
		case t.Failed() && t.Class == common.ClassProduct:
			failReasons = append(failReasons, failureReason(t))
			ev.failing = append(ev.failing, t)
		case t.NeedsClass():
			riskReasons = append(riskReasons, failureReason(t))
			ev.failing = append(ev.failing, t)
		case len(t.MissingEvidence) > 0:
			riskReasons = append(riskReasons, fmt.Sprintf("%s: %s lacks %s", ReasonMissingEvidence, t.Name, strings.Join(t.MissingEvidence, ", ")))
		}
	}
	switch {
	case len(failReasons) > 0:
		ev.result.Status = common.AcStatusFail
	case len(riskReasons) > 0:
		ev.result.Status = common.AcStatusRisk
	default:
		ev.result.Status = common.AcStatusPass
	}
	ev.result.Reasons = append(failReasons, riskReasons...)
	for _, t := range ev.tests {
		ev.result.EvidenceKeys = append(ev.result.EvidenceKeys, t.Evidence...)
	}
	ev.result.EvidenceKeys = uniqSorted(ev.result.EvidenceKeys)
	return ev
}

func failureReason(t Test) string {
	switch {
	case t.Flipped():
		return fmt.Sprintf("%s: %s passed on retry", t.Class, t.Name)
	case t.Reasoning != "":
		return fmt.Sprintf("%s: %s: %s", t.Class, t.Name, t.Reasoning)
	}
	return fmt.Sprintf("%s: %s", t.Class, t.Name)
}

func uniqSorted(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := slices.Clone(in)
	sort.Strings(out)
	return slices.Compact(out)
}

// caseIndex maps every criterion to the plan cases that prove it, from the
// cases' acIds and the traceability matrix.
func caseIndex(cases []common.TestCase, rtm []common.RTMEntry) map[string][]string {
	idx := map[string][]string{}
	for _, c := range cases {
		for _, ac := range c.ACIDs {
			idx[ac] = append(idx[ac], c.ID)
		}
	}
	for _, e := range rtm {
		idx[e.ACID] = append(idx[e.ACID], e.CaseIDs...)
	}
	for ac, ids := range idx {
		idx[ac] = uniqSorted(ids)
	}
	return idx
}
