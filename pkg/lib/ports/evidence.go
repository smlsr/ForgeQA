package ports

import (
	"context"
	"io"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Evidence stores run evidence in the object store under deterministic keys and
// indexes it. Keys are qa/{tenant}/{project}/{ticket}/pass{N}/{name} for run
// evidence and qa/{tenant}/{project}/{ticket}/pass{N}/manual/{reviewId}/{evidenceId}/{filename}
// for manual-review evidence.
type Evidence interface {
	// Save streams r to the store, computing sha256 and size while streaming.
	Save(ctx context.Context, run common.Run, kind, name string, r io.Reader) (common.ArtifactRef, error)
	// SaveManual stores evidence a reviewer attached to a manual-queue item.
	SaveManual(ctx context.Context, run common.Run, reviewID, evidenceID, filename string, r io.Reader) (common.ArtifactRef, error)
	// Open reads an artifact back. An unknown ref returns ErrNotFound.
	Open(ctx context.Context, ref common.ArtifactRef) (io.ReadCloser, error)
}
