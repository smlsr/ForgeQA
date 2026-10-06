package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Renderer turns a run bundle into one of its renderings (Jira comment, PR
// comment, markdown report, HTML). The same bundle and kind always give the same text.
type Renderer interface {
	// Render returns the text for kind. An unknown kind returns ErrInvalid.
	Render(ctx context.Context, bundle common.RunBundle, kind string) (string, error)
}
