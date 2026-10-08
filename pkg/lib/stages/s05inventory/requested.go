package s05inventory

import (
	"context"
	"errors"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
)

// TypeInventoryRequested is the bus event that asks the worker to rebuild a
// project's inventory (A-017 publishes it from POST /v1/inventory/rebuild, the
// poller from an inventory schedule). It is declared here until the bus catalog
// lists it.
const TypeInventoryRequested = "com.forgeqa.inventory.requested"

// Requested is the data of com.forgeqa.inventory.requested. Only projectId is
// required; a request without a ref indexes the commit ResolveRef returns for "".
type Requested struct {
	ProjectID    string   `json:"projectId"`
	Ref          string   `json:"ref,omitempty"`
	Full         bool     `json:"full,omitempty"`
	ChangedFiles []string `json:"changedFiles,omitempty"`
	TicketRef    string   `json:"ticketRef,omitempty"`
}

// ErrBadRequest is returned for an event that cannot name a project.
var ErrBadRequest = errors.New("s05inventory: inventory request has no projectId")

// HandleRequested is the bus.Handler of TypeInventoryRequested. A rebuild of a
// commit that is already cached refreshes the flake scores and the stored rows
// without parsing; Full ignores the cache.
func (i *Indexer) HandleRequested(ctx context.Context, evt bus.CloudEvent) error {
	var req Requested
	if err := evt.DecodeData(&req); err != nil {
		return fmt.Errorf("s05inventory: %w", err)
	}
	if req.ProjectID == "" {
		return ErrBadRequest
	}
	res, err := i.build(ctx, inventory.Request{
		Project: inventory.Project{ID: req.ProjectID}, Ref: req.Ref, Full: req.Full,
		ChangedFiles: req.ChangedFiles, TicketRef: req.TicketRef,
	})
	if err != nil {
		return err
	}
	if i.opts.Logger != nil {
		i.opts.Logger.Info().Str("project_id", req.ProjectID).Str("event_id", evt.ID).Str("commit", res.Index.Commit).
			Int("entries", len(res.Index.Entries)).Int("parsed", res.Stats.Parsed).Msg("inventory rebuilt on request")
	}
	return nil
}

// Register subscribes the Indexer to TypeInventoryRequested. It fails with
// bus.ErrUnknownType until the type is in bus.Catalog.
func (i *Indexer) Register(sub *bus.Subscriber) error {
	return sub.Handle(TypeInventoryRequested, i.HandleRequested)
}
