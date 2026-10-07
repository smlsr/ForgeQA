package s11dispose

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
)

// RenderStore writes qa_output_renders.
type RenderStore interface {
	// Put stores body as the render of kind for the run and returns the row id.
	// A second Put for the same run and kind replaces the first and keeps its
	// id, so a retried stage adds no row.
	Put(ctx context.Context, projectID, runID, kind, body string) (string, error)
}

// AssetRegistrar registers authored tests in the library. *library.Library
// is one.
type AssetRegistrar interface {
	// Register stores the asset as a candidate and publishes asset.registered
	// when it stores a new version.
	Register(ctx context.Context, run library.Run, asset library.Asset) (library.Registration, error)
}

// ContentSource reads the body of a test file the authoring stage wrote.
type ContentSource interface {
	// Content returns the bytes of path as the run left it.
	Content(ctx context.Context, run common.Run, path string) ([]byte, error)
}

// TestLink ties an authored test file to the criteria it proves.
type TestLink struct {
	Path  string
	ACIDs []string
}

// Inventory keeps the test inventory (qa_inventory_files and qa_inventory_ac_map).
type Inventory interface {
	// MapTests records each file in the inventory and links it to its
	// criteria of ticketRef. Mapping the same link again changes nothing.
	MapTests(ctx context.Context, projectID, ticketRef string, links []TestLink) error
}

// History reads the earlier passes of a ticket for the pass history table.
type History interface {
	// Passes returns the passes of ticketRef before pass, oldest first.
	Passes(ctx context.Context, projectID, ticketRef string, before int) ([]render.PassRecord, error)
}

// Learner is called with every finished run so strategies and skills can learn
// from it (W-026). Its failure never fails the run.
type Learner interface {
	// RunFinished receives the run and its verdict.
	RunFinished(ctx context.Context, run common.Run, verdict common.Verdict) error
}
