package bus

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

const (
	// SubscribePath is the route Dapr calls at startup to learn the topics.
	SubscribePath = "/dapr/subscribe"
	// EventsPathPrefix is where Dapr delivers events; the type follows it.
	EventsPathPrefix = "/bus/events/"

	// DefaultMaxAttempts is how many times a handler runs for one delivery
	// before the delivery is dropped.
	DefaultMaxAttempts = 5

	maxBodyBytes = 1 << 20
)

// Ack is the answer a delivery gets, in the words of the Dapr subscriber
// protocol.
type Ack string

const (
	// AckSuccess acknowledges the event: it was handled or was a duplicate.
	AckSuccess Ack = "SUCCESS"
	// AckRetry asks Dapr to redeliver, because the event was not processed.
	AckRetry Ack = "RETRY"
	// AckDrop tells Dapr to give up on the event.
	AckDrop Ack = "DROP"
)

// Handler processes one event. Returning an error makes the subscriber retry
// the call, then drop the delivery when the attempts run out.
type Handler func(ctx context.Context, evt CloudEvent) error

// SubscriberOption tunes NewSubscriber.
type SubscriberOption func(*Subscriber)

// WithSubscriberMetrics sets where the consumed and dedupe counters go.
func WithSubscriberMetrics(m Metrics) SubscriberOption {
	return func(s *Subscriber) { s.metrics = m }
}

// WithSubscriberClock sets the clock used for retry waits and the dedupe sweep.
func WithSubscriberClock(c clock.Clock) SubscriberOption {
	return func(s *Subscriber) { s.clock = c }
}

// WithSubscriberLogger sets the logger for dropped and failed deliveries.
func WithSubscriberLogger(l zerolog.Logger) SubscriberOption {
	return func(s *Subscriber) { s.logger = l }
}

// WithSubscriberComponent sets the Dapr pub/sub component named in /dapr/subscribe.
func WithSubscriberComponent(name string) SubscriberOption {
	return func(s *Subscriber) { s.component = name }
}

// WithRetry replaces the retry policy (default: DefaultMaxAttempts attempts,
// exponential backoff from 200 ms to 5 s).
func WithRetry(cfg retry.Config) SubscriberOption {
	return func(s *Subscriber) { s.retry = cfg }
}

// Subscriber receives events for one consumer (qa-api, qa-worker, qa-poller).
// It registers one handler per type, serves the Dapr programmatic
// subscription routes, dedupes redeliveries and retries failing handlers.
type Subscriber struct {
	consumer  string
	component string
	dedupe    DedupeStore
	metrics   Metrics
	logger    zerolog.Logger
	clock     clock.Clock
	retry     retry.Config

	mu       sync.RWMutex
	handlers map[string]Handler
}

// NewSubscriber returns a subscriber for consumer. dedupe is required: it is
// what makes at-least-once delivery safe.
func NewSubscriber(consumer string, dedupe DedupeStore, opts ...SubscriberOption) *Subscriber {
	s := &Subscriber{
		consumer:  consumer,
		component: DefaultComponent,
		dedupe:    dedupe,
		metrics:   noopMetrics{},
		logger:    qalog.New(consumer, "bus"),
		clock:     clock.Real{},
		retry: retry.Config{
			MaxAttempts: DefaultMaxAttempts,
			BaseDelay:   200 * time.Millisecond,
			MaxDelay:    5 * time.Second,
		},
		handlers: map[string]Handler{},
	}
	for _, o := range opts {
		o(s)
	}
	if s.retry.Clock == nil {
		s.retry.Clock = s.clock
	}
	return s
}

// Handle registers h for events of eventType, which must be in Catalog. A type
// has one handler per subscriber.
func (s *Subscriber) Handle(eventType string, h Handler) error {
	if _, ok := Catalog[eventType]; !ok {
		return fmt.Errorf("%w: %q", ErrUnknownType, eventType)
	}
	if h == nil {
		return fmt.Errorf("bus: nil handler for %s", eventType)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.handlers[eventType]; dup {
		return fmt.Errorf("bus: %s already has a handler in %s", eventType, s.consumer)
	}
	s.handlers[eventType] = h
	return nil
}

// Types returns the event types with a handler, sorted.
func (s *Subscriber) Types() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.handlers))
	for t := range s.handlers {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func (s *Subscriber) handler(eventType string) Handler {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.handlers[eventType]
}

// Deliver processes one delivery and returns the acknowledgement for it.
//
// The (consumer, event id) pair is claimed first. A pair seen before is
// acknowledged without calling the handler and counts as a dedupe hit. The
// handler then runs up to the configured attempts with backoff; when all fail
// the delivery is dropped. If ctx ends while the handler is running the claim
// is released and the delivery is answered with RETRY, so a shutdown never
// loses an event.
func (s *Subscriber) Deliver(ctx context.Context, evt CloudEvent) Ack {
	h := s.handler(evt.Type)
	if h == nil {
		s.logger.Error().Str("event_id", evt.ID).Str("event_type", evt.Type).Msg("bus delivery has no handler, dropped")
		s.metrics.Inc(MetricConsumed, "type", evt.Type, "status", ConsumedDropped)
		return AckDrop
	}
	first, err := s.dedupe.Claim(ctx, s.consumer, evt.ID)
	if err != nil {
		s.logger.Error().Str("event_id", evt.ID).Str("event_type", evt.Type).Err(err).Msg("bus dedupe claim failed, asking for redelivery")
		s.metrics.Inc(MetricConsumed, "type", evt.Type, "status", ConsumedRetry)
		return AckRetry
	}
	if !first {
		s.metrics.Inc(MetricDedupeHits, "type", evt.Type)
		s.metrics.Inc(MetricConsumed, "type", evt.Type, "status", ConsumedDeduped)
		return AckSuccess
	}

	err = retry.Do(ctx, s.retry, func(ctx context.Context) error { return call(ctx, h, evt) })
	switch {
	case err == nil:
		s.metrics.Inc(MetricConsumed, "type", evt.Type, "status", ConsumedOK)
		return AckSuccess
	case ctx.Err() != nil:
		if rerr := s.dedupe.Release(context.WithoutCancel(ctx), s.consumer, evt.ID); rerr != nil {
			s.logger.Error().Str("event_id", evt.ID).Err(rerr).Msg("bus dedupe release failed")
		}
		s.metrics.Inc(MetricConsumed, "type", evt.Type, "status", ConsumedRetry)
		return AckRetry
	default:
		s.logger.Error().Str("event_id", evt.ID).Str("event_type", evt.Type).Str("subject", evt.Subject).
			Err(err).Msg("bus handler failed, delivery dropped")
		s.metrics.Inc(MetricConsumed, "type", evt.Type, "status", ConsumedDropped)
		return AckDrop
	}
}

func call(ctx context.Context, h Handler, evt CloudEvent) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("bus: handler panic: %v", r)
		}
	}()
	return h(ctx, evt)
}

// Sweep deletes dedupe rows older than DedupeTTL and returns how many.
func (s *Subscriber) Sweep(ctx context.Context) (int64, error) {
	return s.dedupe.Sweep(ctx, s.clock.Now().Add(-DedupeTTL))
}

// RunSweeper calls Sweep every interval until ctx ends. A failed sweep is
// logged and tried again at the next tick.
func (s *Subscriber) RunSweeper(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := s.Sweep(ctx); err != nil {
				s.logger.Error().Err(err).Msg("bus dedupe sweep failed")
			} else if n > 0 {
				s.logger.Info().Int64("rows", n).Msg("bus dedupe sweep")
			}
		}
	}
}

type subscription struct {
	PubsubName string            `json:"pubsubname"`
	Topic      string            `json:"topic"`
	Routes     map[string]string `json:"routes"`
}

type ackBody struct {
	Status Ack `json:"status"`
}

// Routes returns the HTTP handler Dapr talks to: GET /dapr/subscribe lists one
// programmatic subscription per registered type (topic = type name) and
// POST /bus/events/<type> delivers an event. Serve it on the app port the
// sidecar is pointed at.
func (s *Subscriber) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get(SubscribePath, s.handleSubscribe)
	r.Post(EventsPathPrefix+"{type}", s.handleEvent)
	return r
}

func (s *Subscriber) handleSubscribe(w http.ResponseWriter, _ *http.Request) {
	types := s.Types()
	subs := make([]subscription, 0, len(types))
	for _, t := range types {
		subs = append(subs, subscription{PubsubName: s.component, Topic: t, Routes: map[string]string{"default": EventsPathPrefix + t}})
	}
	writeJSON(w, http.StatusOK, subs)
}

func (s *Subscriber) handleEvent(w http.ResponseWriter, req *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, req.Body, maxBodyBytes))
	if err != nil {
		s.logger.Error().Err(err).Msg("bus delivery body unreadable, dropped")
		writeJSON(w, http.StatusOK, ackBody{Status: AckDrop})
		return
	}
	evt, err := decodeCloudEvent(raw)
	if err != nil {
		s.logger.Error().Err(err).Msg("bus delivery is not a CloudEvent, dropped")
		writeJSON(w, http.StatusOK, ackBody{Status: AckDrop})
		return
	}
	if want := chi.URLParam(req, "type"); evt.Type != want {
		s.logger.Error().Str("event_id", evt.ID).Str("event_type", evt.Type).Str("route_type", want).Msg("bus delivery type does not match its topic, dropped")
		writeJSON(w, http.StatusOK, ackBody{Status: AckDrop})
		return
	}
	writeJSON(w, http.StatusOK, ackBody{Status: s.Deliver(req.Context(), evt)})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
