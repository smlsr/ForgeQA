package verdict

import (
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Snapshot is what a pass is compared on: the final status of every test, the
// cases it ran, its changed-line coverage and its spend.
type Snapshot struct {
	// Tests maps a test id to its final status.
	Tests map[string]common.TestStatus `json:"tests"`
	// Cases lists the case ids the pass ran.
	Cases []string `json:"cases,omitempty"`
	// CoverageChangedPct is the changed-line coverage; nil when not measured.
	CoverageChangedPct *float64 `json:"coverageChangedPct,omitempty"`
	// CostUsdMicros is the spend of the run.
	CostUsdMicros int64 `json:"costUsdMicros"`
}

// SnapshotOf builds the snapshot of a pass from its suites and plan.
func SnapshotOf(suites []common.SuiteResult, cases []common.TestCase, coverage *float64, cost int64) Snapshot {
	s := Snapshot{Tests: map[string]common.TestStatus{}, CoverageChangedPct: coverage, CostUsdMicros: cost}
	for _, su := range suites {
		for _, t := range su.Tests {
			s.Tests[t.ID] = t.Status
		}
	}
	for _, c := range cases {
		s.Cases = append(s.Cases, c.ID)
	}
	return s
}

// Diff is the change from the previous pass. It carries more than
// common.VerdictDeltas can hold; Deltas maps it down for the verdict and the
// full diff goes to the bundle.
type Diff struct {
	// NewlyFailing are tests that passed before and fail now.
	NewlyFailing []string `json:"newlyFailing"`
	// NewlyPassing are tests that failed before and pass now.
	NewlyPassing []string `json:"newlyPassing"`
	// StillFailing are tests that failed before and fail now.
	StillFailing []string `json:"stillFailing"`
	// Flakes are tests that flipped between attempts in this pass.
	Flakes []string `json:"flakes"`
	// CasesAdded are cases this pass runs and the previous did not.
	CasesAdded []string `json:"casesAdded"`
	// CasesRemoved are cases the previous pass ran and this one does not.
	CasesRemoved []string `json:"casesRemoved"`
	// CoverageDeltaPct is the change in changed-line coverage, in points; 0 when either pass lacks it.
	CoverageDeltaPct float64 `json:"coverageDeltaPct"`
	// CostDeltaUsdMicros is the change in spend.
	CostDeltaUsdMicros int64 `json:"costDeltaUsdMicros"`
}

// Compare diffs cur against prev. flakes are the tests of cur classified flaky.
// Every list is sorted, so equal inputs give an identical Diff.
func Compare(prev, cur Snapshot, flakes []string) Diff {
	d := Diff{
		NewlyFailing: []string{}, NewlyPassing: []string{}, StillFailing: []string{},
		Flakes: sortedCopy(flakes), CasesAdded: []string{}, CasesRemoved: []string{},
		CostDeltaUsdMicros: cur.CostUsdMicros - prev.CostUsdMicros,
	}
	for id, now := range cur.Tests {
		before, seen := prev.Tests[id]
		switch {
		case failed(now) && seen && before == common.TestStatusPass:
			d.NewlyFailing = append(d.NewlyFailing, id)
		case failed(now) && seen && failed(before):
			d.StillFailing = append(d.StillFailing, id)
		case now == common.TestStatusPass && seen && failed(before):
			d.NewlyPassing = append(d.NewlyPassing, id)
		}
	}
	for _, c := range cur.Cases {
		if !slices.Contains(prev.Cases, c) {
			d.CasesAdded = append(d.CasesAdded, c)
		}
	}
	for _, c := range prev.Cases {
		if !slices.Contains(cur.Cases, c) {
			d.CasesRemoved = append(d.CasesRemoved, c)
		}
	}
	if prev.CoverageChangedPct != nil && cur.CoverageChangedPct != nil {
		d.CoverageDeltaPct = *cur.CoverageChangedPct - *prev.CoverageChangedPct
	}
	for _, l := range [][]string{d.NewlyFailing, d.NewlyPassing, d.StillFailing, d.CasesAdded, d.CasesRemoved} {
		slices.Sort(l)
	}
	return d
}

// Deltas maps the diff to the common.VerdictDeltas the verdict carries.
func (d Diff) Deltas() *common.VerdictDeltas {
	return &common.VerdictDeltas{
		NewlyFailing: d.NewlyFailing, NewlyPassing: d.NewlyPassing, Flakes: d.Flakes,
		CoverageDeltaPct: d.CoverageDeltaPct, CostDeltaUsdMicros: d.CostDeltaUsdMicros,
	}
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	if out == nil {
		out = []string{}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
