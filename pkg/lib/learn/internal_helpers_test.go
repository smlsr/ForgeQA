package learn

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
)

// catalog is a Source that only knows the platform catalog.
type catalog struct{ keys []string }

func catalogOf(keys ...string) catalog { return catalog{keys: keys} }

func (c catalog) Catalog(context.Context) ([]common.SkillManifest, error) {
	var out []common.SkillManifest
	for _, k := range c.keys {
		out = append(out, common.SkillManifest{Key: k})
	}
	return out, nil
}

func (catalog) Projects(context.Context) ([]string, error) { return nil, nil }
func (catalog) RunGaps(context.Context, common.Run) ([]strategies.Gap, error) {
	return nil, nil
}
func (catalog) VerifierUses(context.Context, string) ([]VerifierUse, error)     { return nil, nil }
func (catalog) AuthoringDiffs(context.Context, string) ([]AuthoringDiff, error) { return nil, nil }
func (catalog) Failures(context.Context, string) ([]FailureRecord, error)       { return nil, nil }
func (catalog) SkillOutcomes(context.Context, string, string) (SkillOutcomes, error) {
	return SkillOutcomes{}, nil
}
