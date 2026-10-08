package fakes

import (
	"context"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Selector picks the skill with the highest signal in the facts; ties go to the
// lower key. No signal means a gap.
type Selector struct{ base }

var _ ports.Selector = (*Selector)(nil)

// NewSelector returns the selector.
func NewSelector() *Selector { return &Selector{} }

// Select implements ports.Selector.
func (f *Selector) Select(_ context.Context, c common.TestCase, facts common.SelectionFacts) (common.StrategySelection, error) {
	unlock, err := f.begin("Select", c.ID)
	if err != nil {
		return common.StrategySelection{}, err
	}
	defer unlock()
	keys := make([]string, 0, len(facts.Signals))
	for k, v := range facts.Signals {
		if v > 0 {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return common.StrategySelection{CaseID: c.ID, Gap: true, Reasons: []string{"no skill has a signal for this case"}}, nil
	}
	sort.Slice(keys, func(i, j int) bool {
		if facts.Signals[keys[i]] != facts.Signals[keys[j]] {
			return facts.Signals[keys[i]] > facts.Signals[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return common.StrategySelection{
		CaseID:   c.ID,
		SkillKey: keys[0],
		Score:    facts.Signals[keys[0]],
		Reasons:  []string{"highest signal"},
	}, nil
}
