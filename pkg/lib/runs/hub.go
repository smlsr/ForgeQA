package runs

import (
	"context"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

// subscriberBuffer is how many live events a stream may fall behind before it
// is cut loose; the client reconnects with Last-Event-ID and replays.
const subscriberBuffer = 64

// streamTypes are the bus events a run stream follows.
var streamTypes = []string{bus.TypeStageCompleted, bus.TypeRunAwaiting, bus.TypeRunFinished}

// Live is one bus event delivered to a stream.
type Live struct {
	// Type is the CloudEvents type, for example com.forgeqa.stage.completed.
	Type string
	// Data is the event data, already redacted by the bus.
	Data map[string]any
}

// Hub fans bus events out to the streams that watch a run. It is per process:
// every qa-api replica has its own hub, fed by its own bus subscription.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[*Subscription]struct{}
}

// NewHub returns an empty hub.
func NewHub() *Hub { return &Hub{subs: map[string]map[*Subscription]struct{}{}} }

// Bind subscribes the hub to stage.completed, run.awaiting and run.finished.
// handle is the registration function of the process's subscriber, for example
// (*bus.Subscriber).Handle, or a closure over (*bus.FakeBus).Subscribe in tests.
func (h *Hub) Bind(handle func(eventType string, fn bus.Handler) error) error {
	for _, t := range streamTypes {
		if err := handle(t, h.Deliver); err != nil {
			return err
		}
	}
	return nil
}

// Deliver hands evt to every stream watching its run. It never blocks and never
// fails: an event without a run id is ignored, and a stream whose buffer is full
// is closed.
func (h *Hub) Deliver(_ context.Context, evt bus.CloudEvent) error {
	runID, _ := evt.Data["runId"].(string)
	if runID == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs[runID] {
		select {
		case sub.C <- Live{Type: evt.Type, Data: evt.Data}:
		default:
			sub.closeLocked()
			delete(h.subs[runID], sub)
		}
	}
	if len(h.subs[runID]) == 0 {
		delete(h.subs, runID)
	}
	return nil
}

// Subscribe starts watching runID. The caller must Close the subscription.
func (h *Hub) Subscribe(runID string) *Subscription {
	sub := &Subscription{C: make(chan Live, subscriberBuffer), hub: h, runID: runID}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[runID] == nil {
		h.subs[runID] = map[*Subscription]struct{}{}
	}
	h.subs[runID][sub] = struct{}{}
	return sub
}

// Watching returns how many streams watch runID.
func (h *Hub) Watching(runID string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[runID])
}

// Subscription is one stream's view of a run. C is closed when the stream fell
// too far behind or after Close.
type Subscription struct {
	// C delivers live events in bus order.
	C chan Live

	hub    *Hub
	runID  string
	closed bool
}

// Close stops the subscription. It is safe to call more than once.
func (s *Subscription) Close() {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if set := s.hub.subs[s.runID]; set != nil {
		delete(set, s)
		if len(set) == 0 {
			delete(s.hub.subs, s.runID)
		}
	}
	s.closeLocked()
}

func (s *Subscription) closeLocked() {
	if !s.closed {
		s.closed = true
		close(s.C)
	}
}
