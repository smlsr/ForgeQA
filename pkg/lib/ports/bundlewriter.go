package ports

import (
	"context"
	"encoding/json"
	"io"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// BundleWriter writes the RunBundle: stage outputs, evidence files and the
// event log, with an index of every file and its hash.
type BundleWriter interface {
	// PutStage writes a stage output as name (for example 03-impact.json). Output
	// that is not valid JSON returns ErrInvalid.
	PutStage(ctx context.Context, runID, name string, output json.RawMessage) (common.BundleFile, error)
	// PutFile writes any file. A second write of the same name replaces the first.
	PutFile(ctx context.Context, runID, name string, r io.Reader) (common.BundleFile, error)
	// AppendEvent adds one line to the bundle's events.jsonl.
	AppendEvent(ctx context.Context, runID string, event common.BundleEvent) error
	// Index lists every file of the bundle sorted by name. An unknown run returns ErrNotFound.
	Index(ctx context.Context, runID string) (common.Bundle, error)
}
