package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Datasets generates versioned synthetic data. A schema has the form
// {"tables": {"<table>": {"rows": N, "columns": {"<column>": "<int|string|bool|float>"}}}}.
type Datasets interface {
	// Generate returns the same rows for the same schema and seed. An empty schema returns ErrInvalid.
	Generate(ctx context.Context, schema map[string]any, seed int64) (common.GeneratedDataset, error)
	// Load returns a previously generated dataset. An unknown id returns ErrNotFound.
	Load(ctx context.Context, id string) (common.GeneratedDataset, error)
}
