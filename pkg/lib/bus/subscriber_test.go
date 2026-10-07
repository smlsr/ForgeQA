package bus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

type subHarness struct {
	sub     *Subscriber
	dedupe  *MemoryDedupe
	metrics *Counters
	clk     *clock.Fake
	logs    *bytes.Buffer
}

func newSubHarness(opts ...SubscriberOption) *subHarness {
	h := &subHarness{
		dedupe:  nil,
		metrics: NewCounters(),
		clk:     clock.NewFake(fakeEpoch),
		logs:    &bytes.Buffer{},
	}
	h.dedupe = NewMemoryDedupe(h.clk)
	opts = append([]SubscriberOption{
		WithSubscriberMetrics(h.metrics), WithSubscriberClock(h.clk), WithSubscriberLogger(zerolog.New(h.logs)),
	}, opts...)
	h.sub = NewSubscriber("qa-worker", h.dedupe, opts...)
	return h
}

func testEvent(id string) CloudEvent {
	return CloudEvent{
		SpecVersion: SpecVersion, ID: id, Source: "forge-qa/qa-api", Type: TypeRunStarted,
		Subject: "r1", Time: fakeEpoch, DataContentType: DataContentType, Data: runStarted(),
	}
}

func TestBus_AC4_RedeliveryRunsHandlerOnce(t *testing.T) {
	h := newSubHarness()
	var calls atomic.Int32
	if err := h.sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error { calls.Add(1); return nil }); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	evt := testEvent("01EVT1")

	if ack := h.sub.Deliver(ctx, evt); ack != AckSuccess {
		t.Fatalf("first ack = %s", ack)
	}
	if ack := h.sub.Deliver(ctx, evt); ack != AckSuccess {
		t.Fatalf("second ack = %s, want SUCCESS (acknowledged)", ack)
	}
	if calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", calls.Load())
	}
	if h.dedupe.Rows() != 1 {
		t.Fatalf("dedupe rows = %d, want 1", h.dedupe.Rows())
	}
	if got := h.metrics.Value(MetricDedupeHits, "type", TypeRunStarted); got != 1 {
		t.Fatalf("%s = %d, want 1", MetricDedupeHits, got)
	}
	if got := h.metrics.Value(MetricConsumed, "type", TypeRunStarted, "status", ConsumedOK); got != 1 {
		t.Errorf("consumed ok = %d, want 1", got)
	}
	if got := h.metrics.Value(MetricConsumed, "type", TypeRunStarted, "status", ConsumedDeduped); got != 1 {
		t.Errorf("consumed deduped = %d, want 1", got)
	}

	if ack := h.sub.Deliver(ctx, testEvent("01EVT2")); ack != AckSuccess || calls.Load() != 2 {
		t.Fatalf("a new id must run the handler: ack %s calls %d", ack, calls.Load())
	}
}

func TestBus_AC4_ConcurrentDuplicatesRunHandlerOnce(t *testing.T) {
	h := newSubHarness()
	var calls atomic.Int32
	_ = h.sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error { calls.Add(1); return nil })
	done := make(chan struct{})
	for range 8 {
		go func() {
			h.sub.Deliver(context.Background(), testEvent("01SAME"))
			done <- struct{}{}
		}()
	}
	for range 8 {
		<-done
	}
	if calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", calls.Load())
	}
	if got := h.metrics.Value(MetricDedupeHits, "type", TypeRunStarted); got != 7 {
		t.Fatalf("dedupe hits = %d, want 7", got)
	}
}

func TestBus_AC4_ConsumersDedupeIndependently(t *testing.T) {
	fb := NewFakeBus("qa-api")
	var worker, api atomic.Int32
	_ = fb.Subscribe("qa-worker", TypeRunStarted, func(context.Context, CloudEvent) error { worker.Add(1); return nil })
	_ = fb.Subscribe("qa-api", TypeRunStarted, func(context.Context, CloudEvent) error { api.Add(1); return nil })
	if err := fb.Publish(context.Background(), Event{Type: TypeRunStarted, Data: runStarted()}); err != nil {
		t.Fatal(err)
	}
	id := fb.Events()[0].ID
	acks := fb.Redeliver(context.Background(), id)
	if worker.Load() != 1 || api.Load() != 1 {
		t.Fatalf("worker ran %d, api ran %d; each consumer must run once", worker.Load(), api.Load())
	}
	if acks["qa-worker"] != AckSuccess || acks["qa-api"] != AckSuccess {
		t.Fatalf("acks = %v", acks)
	}
	if got := fb.Metrics.Value(MetricDedupeHits, "type", TypeRunStarted); got != 2 {
		t.Errorf("dedupe hits = %d, want 2", got)
	}
}

func TestBus_Retry_FailingHandlerIsRetriedThenDropped(t *testing.T) {
	h := newSubHarness()
	var calls int
	_ = h.sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error { calls++; return errors.New("db down") })

	ack := h.sub.Deliver(context.Background(), testEvent("01FAIL"))
	if ack != AckDrop {
		t.Fatalf("ack = %s, want DROP", ack)
	}
	if calls != DefaultMaxAttempts {
		t.Fatalf("handler ran %d times, want %d", calls, DefaultMaxAttempts)
	}
	sleeps := h.clk.Sleeps()
	if len(sleeps) != DefaultMaxAttempts-1 {
		t.Fatalf("slept %d times, want %d", len(sleeps), DefaultMaxAttempts-1)
	}
	if sleeps[len(sleeps)-1] <= sleeps[0] {
		t.Errorf("backoff does not grow: %v", sleeps)
	}
	if got := h.metrics.Value(MetricConsumed, "type", TypeRunStarted, "status", ConsumedDropped); got != 1 {
		t.Errorf("dropped counter = %d, want 1", got)
	}
	logged := h.logs.String()
	if !strings.Contains(logged, "delivery dropped") || !strings.Contains(logged, `"level":"error"`) || !strings.Contains(logged, "01FAIL") {
		t.Errorf("drop not logged as an error with the event id: %s", logged)
	}
	if strings.Contains(logged, "FQA-1") {
		t.Errorf("log carries event data: %s", logged)
	}
}

func TestBus_Retry_SucceedsOnALaterAttempt(t *testing.T) {
	h := newSubHarness()
	var calls int
	_ = h.sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error {
		calls++
		if calls < 3 {
			return errors.New("flaky")
		}
		return nil
	})
	if ack := h.sub.Deliver(context.Background(), testEvent("01FLAKY")); ack != AckSuccess || calls != 3 {
		t.Fatalf("ack %s after %d calls, want SUCCESS after 3", ack, calls)
	}
	if got := h.metrics.Value(MetricConsumed, "type", TypeRunStarted, "status", ConsumedOK); got != 1 {
		t.Errorf("ok counter = %d", got)
	}
}

func TestBus_Retry_PanicIsAnError(t *testing.T) {
	h := newSubHarness()
	_ = h.sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error { panic("boom") })
	if ack := h.sub.Deliver(context.Background(), testEvent("01PANIC")); ack != AckDrop {
		t.Fatalf("ack = %s, want DROP", ack)
	}
	if !strings.Contains(h.logs.String(), "handler panic: boom") {
		t.Errorf("panic not logged: %s", h.logs.String())
	}
}

func TestBus_Retry_ShutdownReleasesClaimAndAsksForRedelivery(t *testing.T) {
	h := newSubHarness()
	ctx, cancel := context.WithCancel(context.Background())
	var calls int
	_ = h.sub.Handle(TypeRunStarted, func(ctx context.Context, _ CloudEvent) error {
		calls++
		if calls == 1 {
			cancel()
			return ctx.Err()
		}
		return nil
	})
	evt := testEvent("01STOP")
	if ack := h.sub.Deliver(ctx, evt); ack != AckRetry {
		t.Fatalf("ack = %s, want RETRY", ack)
	}
	if h.dedupe.Rows() != 0 {
		t.Fatalf("claim not released: %d rows", h.dedupe.Rows())
	}
	if got := h.metrics.Value(MetricConsumed, "type", TypeRunStarted, "status", ConsumedRetry); got != 1 {
		t.Errorf("retry counter = %d", got)
	}
	if ack := h.sub.Deliver(context.Background(), evt); ack != AckSuccess || calls != 2 {
		t.Fatalf("redelivery: ack %s calls %d, want SUCCESS and 2", ack, calls)
	}
}

type failingDedupe struct{ DedupeStore }

func (failingDedupe) Claim(context.Context, string, string) (bool, error) {
	return false, errors.New("db down")
}

func TestBus_DedupeStoreFailureAsksForRedelivery(t *testing.T) {
	metrics := NewCounters()
	sub := NewSubscriber("qa-worker", failingDedupe{NewMemoryDedupe(nil)}, WithSubscriberMetrics(metrics), WithSubscriberLogger(zerolog.Nop()))
	var calls int
	_ = sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error { calls++; return nil })
	if ack := sub.Deliver(context.Background(), testEvent("01X")); ack != AckRetry || calls != 0 {
		t.Fatalf("ack %s, handler calls %d; want RETRY and no handler call", ack, calls)
	}
}

func TestBus_HandleValidation(t *testing.T) {
	h := newSubHarness()
	ok := func(context.Context, CloudEvent) error { return nil }
	if err := h.sub.Handle("com.forgeqa.made.up", ok); !errors.Is(err, ErrUnknownType) {
		t.Errorf("unknown type err = %v", err)
	}
	if err := h.sub.Handle(TypeRunStarted, nil); err == nil {
		t.Error("nil handler accepted")
	}
	if err := h.sub.Handle(TypeRunStarted, ok); err != nil {
		t.Fatal(err)
	}
	if err := h.sub.Handle(TypeRunStarted, ok); err == nil {
		t.Error("second handler for one type accepted")
	}
	_ = h.sub.Handle(TypeRunFinished, ok)
	if got := h.sub.Types(); len(got) != 2 || got[0] != TypeRunFinished || got[1] != TypeRunStarted {
		t.Errorf("Types = %v", got)
	}
	if ack := h.sub.Deliver(context.Background(), CloudEvent{ID: "1", Type: TypeRunResumed}); ack != AckDrop {
		t.Errorf("delivery without handler: ack = %s, want DROP", ack)
	}
}

func post(t *testing.T, srv *httptest.Server, path string, body []byte) string {
	t.Helper()
	resp, err := http.Post(srv.URL+path, "application/cloudevents+json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var out ackBody
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return string(out.Status)
}

func TestBus_RoutesSubscribeAndDeliver(t *testing.T) {
	h := newSubHarness(WithSubscriberComponent("qa-bus-gcp"))
	var seen CloudEvent
	_ = h.sub.Handle(TypeRunStarted, func(_ context.Context, e CloudEvent) error { seen = e; return nil })
	_ = h.sub.Handle(TypeRunFinished, func(context.Context, CloudEvent) error { return nil })
	srv := httptest.NewServer(h.sub.Routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + SubscribePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var subs []subscription
	if err := json.NewDecoder(resp.Body).Decode(&subs); err != nil {
		t.Fatal(err)
	}
	if len(subs) != 2 {
		t.Fatalf("subscriptions = %+v", subs)
	}
	for _, s := range subs {
		if s.PubsubName != "qa-bus-gcp" || s.Routes["default"] != EventsPathPrefix+s.Topic {
			t.Errorf("subscription = %+v; topic must equal type and route must carry it", s)
		}
	}
	if subs[0].Topic != TypeRunFinished || subs[1].Topic != TypeRunStarted {
		t.Errorf("topics = %s, %s", subs[0].Topic, subs[1].Topic)
	}

	body, _ := json.Marshal(testEvent("01HTTP"))
	if got := post(t, srv, EventsPathPrefix+TypeRunStarted, body); got != "SUCCESS" {
		t.Fatalf("status = %s", got)
	}
	if seen.ID != "01HTTP" || seen.Data["pass"] != "A" {
		t.Fatalf("handler saw %+v", seen)
	}
	if got := post(t, srv, EventsPathPrefix+TypeRunStarted, body); got != "SUCCESS" {
		t.Fatalf("redelivery status = %s", got)
	}
	if got := h.metrics.Value(MetricDedupeHits, "type", TypeRunStarted); got != 1 {
		t.Errorf("dedupe hits over HTTP = %d, want 1", got)
	}
}

func TestBus_RoutesDropMalformedDeliveries(t *testing.T) {
	h := newSubHarness()
	_ = h.sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error { return nil })
	srv := httptest.NewServer(h.sub.Routes())
	defer srv.Close()
	path := EventsPathPrefix + TypeRunStarted

	for name, body := range map[string][]byte{
		"not json":      []byte("nope"),
		"wrong version": []byte(`{"specversion":"0.3","id":"1","type":"` + TypeRunStarted + `"}`),
		"no id":         []byte(`{"specversion":"1.0","type":"` + TypeRunStarted + `"}`),
		"no type":       []byte(`{"specversion":"1.0","id":"1"}`),
		"other type":    []byte(`{"specversion":"1.0","id":"1","type":"` + TypeRunFinished + `"}`),
	} {
		if got := post(t, srv, path, body); got != "DROP" {
			t.Errorf("%s: status = %s, want DROP", name, got)
		}
	}
}

func TestBus_SweepDeletesRowsOlderThanTTL(t *testing.T) {
	h := newSubHarness()
	_ = h.sub.Handle(TypeRunStarted, func(context.Context, CloudEvent) error { return nil })
	h.sub.Deliver(context.Background(), testEvent("01OLD"))
	h.clk.Advance(DedupeTTL - time.Hour)
	h.sub.Deliver(context.Background(), testEvent("01NEW"))
	h.clk.Advance(2 * time.Hour)

	n, err := h.sub.Sweep(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("Sweep = %d, %v; want 1 old row", n, err)
	}
	if h.dedupe.Rows() != 1 {
		t.Fatalf("rows = %d, want 1", h.dedupe.Rows())
	}
}

type sweepRecorder struct {
	MemoryDedupe
	sweeps atomic.Int32
	err    error
}

func (s *sweepRecorder) Sweep(context.Context, time.Time) (int64, error) {
	s.sweeps.Add(1)
	if s.sweeps.Load() == 1 && s.err != nil {
		return 0, s.err
	}
	return 3, nil
}

func TestBus_RunSweeperTicksUntilCancelled(t *testing.T) {
	rec := &sweepRecorder{err: errors.New("db down")}
	sub := NewSubscriber("qa-poller", rec, WithSubscriberLogger(zerolog.Nop()))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sub.RunSweeper(ctx, 5*time.Millisecond); close(done) }()
	deadline := time.After(2 * time.Second)
	for rec.sweeps.Load() < 3 {
		select {
		case <-deadline:
			t.Fatalf("only %d sweeps", rec.sweeps.Load())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunSweeper did not stop")
	}
}
