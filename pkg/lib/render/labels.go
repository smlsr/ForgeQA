package render

import (
	"fmt"
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// The exclusive qa:* labels: a ticket carries at most one.
const (
	LabelPass               = "qa:pass"
	LabelFail               = "qa:fail"
	LabelRisk               = "qa:risk"
	LabelQueuedManual       = "qa:queued-manual"
	LabelNeedsClarification = "qa:needs-clarification"
)

// ExclusiveLabels returns the five exclusive labels in a fixed order.
func ExclusiveLabels() []string {
	return []string{LabelPass, LabelFail, LabelRisk, LabelQueuedManual, LabelNeedsClarification}
}

// LabelFor returns the one exclusive label of an overall outcome. A run that is
// still running has no outcome to label and returns ports.ErrInvalid.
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
	}
	return "", fmt.Errorf("%w: overall %q has no exclusive label", ports.ErrInvalid, overall)
}

// Labels returns the label to add for overall and the exclusive labels to
// remove: the other four, in ExclusiveLabels order.
func Labels(overall common.Overall) (add string, remove []string, err error) {
	add, err = LabelFor(overall)
	if err != nil {
		return "", nil, err
	}
	for _, l := range ExclusiveLabels() {
		if l != add {
			remove = append(remove, l)
		}
	}
	return add, slices.Clone(remove), nil
}
