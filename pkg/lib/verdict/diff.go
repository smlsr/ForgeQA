package verdict

import (
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func gateValue(v common.Verdict, name string) (float64, bool) {
	for _, g := range v.Gates {
		if g.Name == name {
			return g.Value, true
		}
	}
	return 0, false
}

func caseIDs(v common.Verdict) map[string]bool {
	out := map[string]bool{}
	for _, c := range v.Cases {
		out[c.CaseID] = true
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// diffPasses compares this pass with the previous one. Tests are matched by
// id; a test the previous pass did not run is neither newly failing nor newly
// passing, it shows up in CasesAdded through its case.
func diffPasses(prev *Previous, tests []Test, cur common.Verdict) *Diff {
	d := &Diff{}
	failing, passing, still, flakes := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, t := range tests {
		if t.Flipped() || t.Class == common.ClassFlaky {
			flakes[t.ID] = true
		}
		before, ok := prev.Tests[t.ID]
		if !ok {
			continue
		}
		wasFailed := before == common.TestStatusFail || before == common.TestStatusError
		switch {
		case t.Failed() && before == common.TestStatusPass:
			failing[t.ID] = true
		case t.Failed() && wasFailed:
			still[t.ID] = true
		case t.Status == common.TestStatusPass && wasFailed:
			passing[t.ID] = true
		}
	}
	d.NewlyFailing, d.NewlyPassing = sortedKeys(failing), sortedKeys(passing)
	d.StillFailing, d.Flakes = sortedKeys(still), sortedKeys(flakes)

	before, now := caseIDs(prev.Verdict), caseIDs(cur)
	added, removed := map[string]bool{}, map[string]bool{}
	for id := range now {
		if !before[id] {
			added[id] = true
		}
	}
	for id := range before {
		if !now[id] {
			removed[id] = true
		}
	}
	d.CasesAdded, d.CasesRemoved = sortedKeys(added), sortedKeys(removed)

	if a, ok := gateValue(prev.Verdict, GateCoverageChangedPct); ok {
		if b, ok := gateValue(cur, GateCoverageChangedPct); ok {
			d.CoverageDeltaPct = b - a
		}
	}
	d.CostDeltaUsdMicros = cur.CostUsdMicros - prev.Verdict.CostUsdMicros
	return d
}
