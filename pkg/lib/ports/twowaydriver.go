package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// TwowayDriver runs a compiled template against a voice route.
type TwowayDriver interface {
	// Run places the call in session and collects the artifacts. A missing
	// required artifact is reported in Missing with ClassificationHint
	// environment, not as an error. An empty route returns ErrInvalid.
	Run(ctx context.Context, session Session, spec common.TwowayRunSpec) (common.TwowayRunResult, error)
}
