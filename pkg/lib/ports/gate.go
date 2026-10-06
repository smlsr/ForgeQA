package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Gate runs the structural completeness check of stage S01.
type Gate interface {
	// Structural checks ticket against template and reports what is missing.
	Structural(ctx context.Context, ticket common.Ticket, template string) (common.CompletenessReport, error)
}
