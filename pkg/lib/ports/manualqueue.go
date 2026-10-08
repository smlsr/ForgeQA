package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ManualQueue holds runs that wait for a person to accept or reject.
type ManualQueue interface {
	// Enqueue adds the run behind v and returns the queue item id. Only pass and
	// risk verdicts enter; a FAIL verdict never does and returns ErrNotQueueable.
	Enqueue(ctx context.Context, v common.Verdict) (string, error)
}
