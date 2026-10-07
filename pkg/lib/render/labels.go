package render

import (
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// The exclusive tracker labels. A ticket carries exactly one of them.
const (
	LabelPass               = "qa:pass"
	LabelFail               = "qa:fail"
	LabelRisk               = "qa:risk"
	LabelQueuedManual       = "qa:queued-manual"
	LabelNeedsClarification = "qa:needs-clarification"
)

// ExclusiveLabels lists every exclusive label in a fixed order.
var ExclusiveLabels = []string{LabelPass, LabelFail, LabelRisk, LabelQueuedManual, LabelNeedsClarification}

// LabelFor returns the exclusive label of a verdict outcome. The outcome
// running has no label: a run that is still running has no verdict to show.
func LabelFor(overall common.Overall) (string, error) {
	switch overall {
	case common.OverallPass:
		return LabelPass, nil
	case common.OverallFail:
		return LabelFail, nil
	case common.OverallRisk:
		return LabelRisk, nil
	case common.OverallKickedBack:
		return LabelNeedsClarification, nil
	default:
		return "", fmt.Errorf("render: overall %q has no exclusive label", overall)
	}
}

// LabelPlan returns the label to set for overall and the other exclusive
// labels to remove, in the order of [ExclusiveLabels].
func LabelPlan(overall common.Overall) (set string, remove []string, err error) {
	set, err = LabelFor(overall)
	if err != nil {
		return "", nil, err
	}
	for _, l := range ExclusiveLabels {
		if l != set {
			remove = append(remove, l)
		}
	}
	return set, remove, nil
}
