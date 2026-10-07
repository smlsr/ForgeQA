package approvals

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Resumer continues an awaiting run and tells the worker with
// com.forgeqa.run.resumed.
type Resumer struct {
	Runs ports.Runs
	Bus  bus.Publisher
}

// Resume calls Runs.Resume and publishes run.resumed. extra adds keys to the
// event data (mode and instruction for a rework). The run is resumed even when
// the event fails; that failure wraps ErrPublish and the caller keeps the
// decision.
func (r Resumer) Resume(ctx context.Context, run common.Run, from common.StageID, actor string, extra map[string]any) error {
	if _, err := r.Runs.Resume(ctx, run.ID, from); err != nil {
		return err
	}
	data := map[string]any{"runId": run.ID, "fromStage": string(from), "actor": actor, "projectId": run.ProjectID}
	for k, v := range extra {
		data[k] = v
	}
	if err := r.Bus.Publish(ctx, bus.Event{Type: bus.TypeRunResumed, Data: data}); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrPublish, bus.TypeRunResumed, err)
	}
	return nil
}
