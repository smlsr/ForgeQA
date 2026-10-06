package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Reentry decides how a developer push or a human instruction re-enters the pipeline.
type Reentry interface {
	// Resolve returns the run request (mode and starting stage) for ticketRef at
	// ref. An empty ticketRef returns ErrInvalid.
	Resolve(ctx context.Context, projectID, ticketRef string, ref common.RunRef) (common.RunRequest, error)
}
