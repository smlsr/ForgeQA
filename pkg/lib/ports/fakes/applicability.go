package fakes

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Applicability decides from the impact set alone. Voice, UI and visual tests
// apply only when the impact set names a voice or UI surface.
type Applicability struct{ base }

var _ ports.Applicability = (*Applicability)(nil)

// NewApplicability returns the rule table.
func NewApplicability() *Applicability { return &Applicability{} }

// Decide implements ports.Applicability.
func (f *Applicability) Decide(_ context.Context, run common.Run, impact common.ImpactSet, _ common.Ticket, _ common.ProjectConfig) ([]common.ApplicabilityDecision, error) {
	unlock, err := f.begin("Decide", run.ID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	rules := []struct {
		kind  common.TestKind
		on    bool
		cause string
	}{
		{common.TestKindUnit, len(impact.Files)+len(impact.Symbols) > 0, "code changed"},
		{common.TestKindIntegration, len(impact.Services)+len(impact.Integrations) > 0, "a service or integration is touched"},
		{common.TestKindApi, len(impact.APIOperations) > 0, "an API operation changed"},
		{common.TestKindContract, len(impact.APIOperations) > 0, "an API operation changed"},
		{common.TestKindData, len(impact.SchemaEntities) > 0, "a schema entity changed"},
		{common.TestKindUi, len(impact.UIRoutes) > 0, "a UI route is touched"},
		{common.TestKindVisual, len(impact.UIRoutes) > 0, "a UI route is touched"},
		{common.TestKindA11y, len(impact.UIRoutes) > 0, "a UI route is touched"},
		{common.TestKindVoice, len(impact.VoiceSurfaces) > 0, "a voice surface is touched"},
	}
	out := make([]common.ApplicabilityDecision, 0, len(rules))
	for _, r := range rules {
		reason := "not applicable: no change reaches this kind of test"
		if r.on {
			reason = "applicable: " + r.cause
		}
		out = append(out, common.ApplicabilityDecision{
			Kind: r.kind, Applicable: r.on, Reason: reason, Source: common.DecisionSourceRule, Overridable: true,
		})
	}
	return out, nil
}
