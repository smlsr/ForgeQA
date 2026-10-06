package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Integrity checks authored changes: write scope, deleted or skipped tests,
// assertion density. A failure is reported, never silently passed.
type Integrity interface {
	// Check inspects diff in workspace under opts and reports each rule.
	Check(ctx context.Context, workspace string, diff common.DiffResult, opts common.IntegrityOptions) (common.IntegrityReport, error)
}
