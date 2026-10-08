package applicability

import (
	"context"
	"encoding/json"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// BundleName is the S05 bundle file that holds the decisions.
const BundleName = "05-applicability.json"

var kindLabels = map[common.TestKind]string{
	common.TestKindUnit:          "Unit",
	common.TestKindIntegration:   "Integration",
	common.TestKindApi:           "API",
	common.TestKindContract:      "Contract",
	common.TestKindUi:            "UI",
	common.TestKindVisual:        "Visual",
	common.TestKindA11y:          "Accessibility",
	common.TestKindPerf:          "Performance",
	common.TestKindSecurity:      "Security",
	common.TestKindAi:            "AI",
	common.TestKindObservability: "Observability",
	common.TestKindVoice:         "Voice E2E",
	common.TestKindData:          "Data",
	common.TestKindCli:           "CLI",
	common.TestKindCustom:        "Custom",
	common.TestKindManual:        "Manual",
}

// PlanLines renders one plan line per decision, for example
// "Voice E2E: not applicable — no voice surfaces, no voice area, not requested".
func PlanLines(ds []Decision) []string {
	out := make([]string, 0, len(ds))
	for _, d := range ds {
		label := kindLabels[d.Kind]
		if label == "" {
			label = string(d.Kind)
		}
		verdict := "not applicable"
		if d.Applicable {
			verdict = "applicable"
		}
		out = append(out, fmt.Sprintf("%s: %s — %s", label, verdict, d.Reason))
	}
	return out
}

// Row is one qa_applicability row. Source is the shared enum value
// (rule, model or human); a project default is stored as rule.
type Row struct {
	ID         string
	RunID      string
	Kind       common.TestKind
	Applicable bool
	Reason     string
	Source     common.DecisionSource
	Actor      string
}

// Rows maps decisions to qa_applicability rows for runID. newID supplies each
// row id (pkg/util/ids.New in production). The table is unique on (run_id, kind).
func Rows(runID string, ds []Decision, newID func() string) []Row {
	out := make([]Row, 0, len(ds))
	for _, d := range ds {
		out = append(out, Row{
			ID: newID(), RunID: runID, Kind: d.Kind, Applicable: d.Applicable,
			Reason: d.Reason, Source: d.Source.Common(), Actor: d.Actor,
		})
	}
	return out
}

// BundleJSON renders the body of 05-applicability.json: the decisions in kind
// order, each valid against schemas/applicability.json.
func BundleJSON(ds []Decision) (json.RawMessage, error) {
	list := make([]common.ApplicabilityDecision, len(ds))
	for i, d := range ds {
		list[i] = d.Common()
	}
	return json.Marshal(list)
}

// PutBundle writes 05-applicability.json for runID.
func PutBundle(ctx context.Context, w ports.BundleWriter, runID string, ds []Decision) (common.BundleFile, error) {
	body, err := BundleJSON(ds)
	if err != nil {
		return common.BundleFile{}, fmt.Errorf("applicability: render bundle file: %w", err)
	}
	return w.PutStage(ctx, runID, BundleName, body)
}

// Find returns the decision for kind.
func Find(ds []Decision, kind common.TestKind) (Decision, bool) {
	for _, d := range ds {
		if d.Kind == kind {
			return d, true
		}
	}
	return Decision{}, false
}
