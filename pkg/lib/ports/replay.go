package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Replay renders a voice call as a two-column transcript page with a timeline.
type Replay interface {
	// Render returns the HTML. A result with no transaction id returns ErrInvalid.
	Render(ctx context.Context, result common.TwowayRunResult) (string, error)
}
