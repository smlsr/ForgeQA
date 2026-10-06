package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Selector picks the skill that proves a test case (strategies select, skills prove).
type Selector interface {
	// Select returns the chosen skill for c, or a selection with Gap set and no
	// skill when nothing fits.
	Select(ctx context.Context, c common.TestCase, facts common.SelectionFacts) (common.StrategySelection, error)
}
