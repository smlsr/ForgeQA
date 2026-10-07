package bus

import (
	"context"
	"errors"
	"testing"
)

func TestBus_FakeBusPublishSubscribe(t *testing.T) {
	fb := NewFakeBus("qa-worker")
	ctx := context.Background()
	var got []CloudEvent
	if err := fb.Subscribe("qa-api", TypeStageCompleted, func(_ context.Context, e CloudEvent) error { got = append(got, e); return nil }); err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"runId": "r1", "stage": "S01", "status": "ok", "costUsdMicros": 12}
	if err := fb.Publish(ctx, Event{Type: TypeStageCompleted, Data: data}); err != nil {
		t.Fatal(err)
	}
	if err := fb.Publish(ctx, Event{Type: TypeRunStarted, Data: runStarted()}); err != nil {
		t.Fatal(err)
	}

	if len(fb.Events()) != 2 || len(fb.EventsOfType(TypeStageCompleted)) != 1 || len(fb.EventsOfType(TypeRunFinished)) != 0 {
		t.Fatalf("recorded %d events", len(fb.Events()))
	}
	if len(got) != 1 || got[0].Source != "forge-qa/qa-worker" || got[0].Subject != "r1" {
		t.Fatalf("subscriber got %+v", got)
	}
	if fb.Metrics.Value(MetricPublished, "type", TypeStageCompleted) != 1 {
		t.Error("published counter not incremented")
	}
	if acks := fb.Acks(got[0].ID); acks["qa-api"] != AckSuccess {
		t.Errorf("acks = %v", acks)
	}
	if fb.Redeliver(ctx, "missing") != nil {
		t.Error("Redeliver of an unknown id returned acks")
	}
}

func TestBus_FakeBusFailingHandlerDoesNotFailPublish(t *testing.T) {
	fb := NewFakeBus("qa-api")
	var calls int
	_ = fb.Subscribe("qa-worker", TypeRunStarted, func(context.Context, CloudEvent) error { calls++; return errors.New("nope") })
	if err := fb.Publish(context.Background(), Event{Type: TypeRunStarted, Data: runStarted()}); err != nil {
		t.Fatalf("Publish = %v; async delivery failures are not the publisher's", err)
	}
	if calls != DefaultMaxAttempts {
		t.Fatalf("handler ran %d times, want %d", calls, DefaultMaxAttempts)
	}
	if got := fb.Acks(fb.Events()[0].ID)["qa-worker"]; got != AckDrop {
		t.Fatalf("ack = %s, want DROP", got)
	}
	if fb.Metrics.Value(MetricConsumed, "type", TypeRunStarted, "status", ConsumedDropped) != 1 {
		t.Error("drop not counted")
	}
}

func TestBus_FakeBusHandlerMayPublish(t *testing.T) {
	fb := NewFakeBus("qa-api")
	ctx := context.Background()
	_ = fb.Subscribe("qa-worker", TypeRunStarted, func(ctx context.Context, e CloudEvent) error {
		return fb.Publish(ctx, Event{Type: TypeStageCompleted, Data: map[string]any{"runId": e.Subject, "stage": "S00", "status": "ok", "costUsdMicros": 0}})
	})
	if err := fb.Publish(ctx, Event{Type: TypeRunStarted, Data: runStarted()}); err != nil {
		t.Fatal(err)
	}
	if len(fb.EventsOfType(TypeStageCompleted)) != 1 {
		t.Fatalf("events = %d", len(fb.Events()))
	}
}

func TestBus_FakeBusSubscribeRejectsUnknownType(t *testing.T) {
	fb := NewFakeBus("qa-api")
	if err := fb.Subscribe("qa-worker", "com.forgeqa.made.up", func(context.Context, CloudEvent) error { return nil }); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("err = %v", err)
	}
}

var _ Publisher = (*FakeBus)(nil)
var _ Publisher = (*DaprPublisher)(nil)
