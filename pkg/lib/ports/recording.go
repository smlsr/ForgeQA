package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Recording captures a video of one browser or UI session with chapter marks.
type Recording interface {
	// Start begins a recording of the given kind. Starting twice returns ErrInvalidState.
	Start(ctx context.Context, kind string) error
	// Mark adds a chapter for an acceptance criterion and step. Before Start it returns ErrInvalidState.
	Mark(ctx context.Context, label, ac, step string) error
	// Finish ends the recording and returns where video and chapters are stored.
	// A second call returns ErrClosed.
	Finish(ctx context.Context) (common.Recording, error)
}
