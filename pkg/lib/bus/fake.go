package bus

import (
	"context"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// fakeEpoch is the fixed start of the FakeBus clock.
var fakeEpoch = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// FakeBus is an in-memory Publisher and delivery loop for tests. Publish runs
// the same validation and redaction as DaprPublisher, records the resulting
// CloudEvent and delivers it synchronously to every consumer subscribed to its
// type, through a real Subscriber (dedupe, retry, drop). Retry waits use a fake
// clock, so a failing handler does not slow the test.
type FakeBus struct {
	builder envelopeBuilder
	clock   *clock.Fake

	// Metrics holds the published, consumed and dedupe counters.
	Metrics *Counters

	mu        sync.Mutex
	events    []CloudEvent
	consumers map[string]*Subscriber
	acks      map[string]map[string]Ack
}

// NewFakeBus returns a bus whose envelopes carry source forge-qa/<cmd>.
func NewFakeBus(cmd string) *FakeBus {
	clk := clock.NewFake(fakeEpoch)
	return &FakeBus{
		builder:   newEnvelopeBuilder(cmd, clk),
		clock:     clk,
		Metrics:   NewCounters(),
		consumers: map[string]*Subscriber{},
		acks:      map[string]map[string]Ack{},
	}
}

// Publish validates evt like DaprPublisher. An event that is refused is not
// recorded and not delivered. A handler that fails does not fail Publish: the
// real bus delivers asynchronously.
func (f *FakeBus) Publish(ctx context.Context, evt Event) error {
	env, err := f.builder.build(evt)
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.events = append(f.events, env)
	f.mu.Unlock()
	f.Metrics.Inc(MetricPublished, "type", env.Type)
	f.deliver(ctx, env)
	return nil
}

// Subscribe registers h for eventType under the named consumer. Each consumer
// has its own dedupe store, like each process has its own rows.
func (f *FakeBus) Subscribe(consumer, eventType string, h Handler) error {
	f.mu.Lock()
	sub, ok := f.consumers[consumer]
	if !ok {
		sub = NewSubscriber(consumer, NewMemoryDedupe(f.clock),
			WithSubscriberClock(f.clock), WithSubscriberMetrics(f.Metrics))
		f.consumers[consumer] = sub
	}
	f.mu.Unlock()
	return sub.Handle(eventType, h)
}

// Events returns every recorded event in publish order.
func (f *FakeBus) Events() []CloudEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]CloudEvent(nil), f.events...)
}

// EventsOfType returns the recorded events of one type.
func (f *FakeBus) EventsOfType(eventType string) []CloudEvent {
	var out []CloudEvent
	for _, e := range f.Events() {
		if e.Type == eventType {
			out = append(out, e)
		}
	}
	return out
}

// Redeliver delivers the recorded event with this id to its consumers again,
// as an at-least-once broker would, and returns the answer per consumer. It
// returns nil when no such event was published.
func (f *FakeBus) Redeliver(ctx context.Context, eventID string) map[string]Ack {
	for _, e := range f.Events() {
		if e.ID == eventID {
			return f.deliver(ctx, e)
		}
	}
	return nil
}

// Acks returns the last answer each consumer gave to the event with this id.
func (f *FakeBus) Acks(eventID string) map[string]Ack {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]Ack, len(f.acks[eventID]))
	for c, a := range f.acks[eventID] {
		out[c] = a
	}
	return out
}

func (f *FakeBus) deliver(ctx context.Context, env CloudEvent) map[string]Ack {
	f.mu.Lock()
	names := make([]string, 0, len(f.consumers))
	for name, sub := range f.consumers {
		if sub.handler(env.Type) != nil {
			names = append(names, name)
		}
	}
	f.mu.Unlock()
	sort.Strings(names)

	got := make(map[string]Ack, len(names))
	for _, name := range names {
		f.mu.Lock()
		sub := f.consumers[name]
		f.mu.Unlock()
		ack := sub.Deliver(ctx, env)
		got[name] = ack
		f.mu.Lock()
		if f.acks[env.ID] == nil {
			f.acks[env.ID] = map[string]Ack{}
		}
		f.acks[env.ID][name] = ack
		f.mu.Unlock()
	}
	return got
}
