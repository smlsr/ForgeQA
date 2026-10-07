package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// LedgerSink records the tokens, spend and wall time of each unit of work.
type LedgerSink interface {
	// Append writes one entry. An entry without ProjectID or Kind returns ErrInvalid.
	Append(ctx context.Context, entry common.LedgerEntry) error
}
