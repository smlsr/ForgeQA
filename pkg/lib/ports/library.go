package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Library is the store of reusable test assets with fingerprints, approval and stats.
type Library interface {
	// ForReuse returns approved, reusable, not retired assets that match the
	// skill, the areas and the acceptance-criterion text.
	ForReuse(ctx context.Context, projectID string, areas []string, skillKey, acText string) ([]common.TestAsset, error)
	// Register stores an asset as a candidate. Registering a fingerprint the
	// project already holds returns the stored asset.
	Register(ctx context.Context, asset common.TestAsset) (common.TestAsset, error)
	// RecordResult updates an asset's pass, fail and use counters. An unknown id
	// returns ErrNotFound.
	RecordResult(ctx context.Context, assetID string, passed bool) error
	// Search finds assets by name, path or provenance text.
	Search(ctx context.Context, projectID, query string) ([]common.TestAsset, error)
}
