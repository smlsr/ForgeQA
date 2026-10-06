package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Observe checks assertions against logs, traces and metrics.
type Observe interface {
	// Verify returns one observation per assertion, in order.
	Verify(ctx context.Context, assertions []common.ObserveAssertion) ([]common.Observation, error)
}
