package skills

import (
	"context"
	"fmt"
)

// DefaultBasePack is the skill set a project gets when qa.yaml names none
// (FORGEQA/spec/SKILLS.md). TwowayKey is never in it.
var DefaultBasePack = []string{
	"gotest-unit", "vitest-unit", "pytest-unit", "playwright-ui", "playwright-api",
	"openapi-schemathesis", "spectral-oasdiff", "k6-perf", "axe-a11y",
	"observability-logs-metrics", "synthetic-data", "custom-verifier", "manual",
}

// PinBasePack pins the latest catalog version of every key for the project,
// enabled. Project creation calls it with qa.yaml's skills.basePack, or
// DefaultBasePack. A key that is not in the catalog, or TwowayKey, is an error
// and nothing after it is pinned.
func PinBasePack(ctx context.Context, st Store, projectID string, keys []string) error {
	for _, key := range keys {
		if key == TwowayKey {
			return fmt.Errorf("skills: %s is never part of the base pack", TwowayKey)
		}
		rows, err := st.CatalogRows(ctx, projectID, key)
		if err != nil {
			return err
		}
		row, ok := latest(rows)
		if !ok {
			return fmt.Errorf("skills: base pack skill %s is not in the catalog: %w", key, ErrNotFound)
		}
		pin := Pin{Key: key, Version: row.Version, Enabled: true, Origin: row.Origin, SourceDigest: row.SourceDigest}
		if err := st.SavePin(ctx, projectID, pin); err != nil {
			return err
		}
	}
	return nil
}
