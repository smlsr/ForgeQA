package s06plan

import (
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// provisionalSteps derives revision 1 of the English steps from the cases
// until the steps generator (W-014) is wired through Options.Steps. Every case
// yields its steps in order, attached to the first criterion it proves; the set
// is in review like any AI revision.
func provisionalSteps(run *common.Run, cases []common.TestCase) common.TestStepSet {
	set := common.TestStepSet{
		RunID: run.ID, TicketRef: run.TicketRef, Revision: 1,
		Status: common.StepSetStatusInReview, Source: common.StepSourceAi,
	}
	order := 0
	for _, c := range cases {
		texts := c.Steps
		if len(texts) == 0 {
			texts = []string{fmt.Sprintf("Verify %s", firstNonEmpty(c.Target, c.ID))}
		}
		kind := common.StepKindAutomated
		if c.Kind == common.TestKindManual {
			kind = common.StepKindManual
		}
		for i, text := range texts {
			order++
			step := common.Step{
				ID: ids.NewPrefixed("st"), ACID: c.ACIDs[0], Order: order, Action: text,
				Expected: expectedFor(c, i), Data: c.Data, Environment: c.Environment, Kind: kind,
			}
			if i == 0 {
				step.Preconditions = c.Preconditions
			}
			if c.SkillKey != "" {
				step.ProvedBy = []string{c.SkillKey}
			}
			set.Steps = append(set.Steps, step)
		}
	}
	return set
}

func expectedFor(c common.TestCase, i int) string {
	switch {
	case len(c.Expected) == 0:
		return fmt.Sprintf("%s holds", c.ACIDs[0])
	case i < len(c.Expected):
		return c.Expected[i]
	default:
		return c.Expected[len(c.Expected)-1]
	}
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
