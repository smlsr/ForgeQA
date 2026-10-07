package pipeline

import (
	"context"
	"errors"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

// ErrInvalidEvent is returned for a run.started or run.resumed event whose data
// cannot be used. Retrying will not help.
var ErrInvalidEvent = errors.New("pipeline: invalid event")

// RunStarted is the data of com.forgeqa.run.started the worker reads.
type RunStarted struct {
	RunID     string           `json:"runId"`
	ProjectID string           `json:"projectId"`
	TicketRef string           `json:"ticketRef"`
	Phase     common.Phase     `json:"phase,omitempty"`
	FromStage common.StageID   `json:"fromStage,omitempty"`
	Stages    []common.StageID `json:"stages,omitempty"`
}

// RunResumed is the data of com.forgeqa.run.resumed the worker reads.
// ProjectID is not one of the required keys of the event; the publisher adds it
// so the worker can open the project's tenant scope. A worker that handled the
// run before the event arrived also knows it.
type RunResumed struct {
	RunID     string         `json:"runId"`
	ProjectID string         `json:"projectId,omitempty"`
	FromStage common.StageID `json:"fromStage"`
	Actor     string         `json:"actor"`
}

// DecodeRunStarted reads a run.started event. The phase key is read leniently: the
// catalog calls it a string, and a value that is not A, B or C means the whole
// pipeline, as an absent one does.
func DecodeRunStarted(evt bus.CloudEvent) (RunStarted, error) {
	var raw struct {
		RunStarted
		Phase string `json:"phase"`
	}
	if err := evt.DecodeData(&raw); err != nil {
		return RunStarted{}, fmt.Errorf("%w: %v", ErrInvalidEvent, err)
	}
	ev := raw.RunStarted
	if p := common.Phase(raw.Phase); p.Valid() {
		ev.Phase = p
	} else {
		ev.Phase = ""
	}
	if ev.RunID == "" || ev.ProjectID == "" {
		return RunStarted{}, fmt.Errorf("%w: run.started needs runId and projectId", ErrInvalidEvent)
	}
	return ev, nil
}

// DecodeRunResumed reads a run.resumed event.
func DecodeRunResumed(evt bus.CloudEvent) (RunResumed, error) {
	var ev RunResumed
	if err := evt.DecodeData(&ev); err != nil {
		return RunResumed{}, fmt.Errorf("%w: %v", ErrInvalidEvent, err)
	}
	if ev.RunID == "" {
		return RunResumed{}, fmt.Errorf("%w: run.resumed needs runId", ErrInvalidEvent)
	}
	return ev, nil
}

// Handlers returns the bus handlers of the worker by event type: run.started
// starts a run and run.resumed continues a parked one. An event that cannot be
// decoded is logged and acknowledged, not retried: no retry would fix it.
func (r *Runner) Handlers() map[string]bus.Handler {
	return map[string]bus.Handler{
		bus.TypeRunStarted: func(ctx context.Context, evt bus.CloudEvent) error {
			ev, err := DecodeRunStarted(evt)
			if err != nil {
				return r.dropInvalid(evt, err)
			}
			return r.Handle(ctx, ev)
		},
		bus.TypeRunResumed: func(ctx context.Context, evt bus.CloudEvent) error {
			ev, err := DecodeRunResumed(evt)
			if err != nil {
				return r.dropInvalid(evt, err)
			}
			return r.Resume(ctx, ev)
		},
	}
}

func (r *Runner) dropInvalid(evt bus.CloudEvent, err error) error {
	r.logger.Error().Err(err).Str("event_id", evt.ID).Str("event_type", evt.Type).Msg("event dropped")
	return nil
}

// Subscribe registers the worker handlers on sub.
func Subscribe(sub *bus.Subscriber, r *Runner) error {
	for t, h := range r.Handlers() {
		if err := sub.Handle(t, h); err != nil {
			return err
		}
	}
	return nil
}
