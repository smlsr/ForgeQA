package runs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs"
)

func bindHub(t *testing.T, fb *bus.FakeBus) *runs.Hub {
	t.Helper()
	h := runs.NewHub()
	if err := h.Bind(func(eventType string, fn bus.Handler) error { return fb.Subscribe("qa-api", eventType, fn) }); err != nil {
		t.Fatal(err)
	}
	return h
}

func publishStage(t *testing.T, fb *bus.FakeBus, runID, stage string) {
	t.Helper()
	if err := fb.Publish(context.Background(), bus.Event{Type: bus.TypeStageCompleted, Data: map[string]any{
		"runId": runID, "stage": stage, "status": "ok", "costUsdMicros": 0,
	}}); err != nil {
		t.Fatal(err)
	}
}

func recv(t *testing.T, sub *runs.Subscription) runs.Live {
	t.Helper()
	select {
	case ev, ok := <-sub.C:
		if !ok {
			t.Fatal("subscription closed")
		}
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("no live event")
	}
	return runs.Live{}
}

func TestRuns_HubDeliversBusEventsToTheStreamsOfThatRun(t *testing.T) {
	fb := bus.NewFakeBus("qa-api")
	h := bindHub(t, fb)
	a, b, other := h.Subscribe("run-a"), h.Subscribe("run-a"), h.Subscribe("run-b")
	defer a.Close()
	defer b.Close()
	defer other.Close()

	publishStage(t, fb, "run-a", "S00")
	if err := fb.Publish(context.Background(), bus.Event{Type: bus.TypeRunAwaiting, Data: map[string]any{"runId": "run-a", "projectId": "p-hos", "reason": "plan"}}); err != nil {
		t.Fatal(err)
	}
	if err := fb.Publish(context.Background(), bus.Event{Type: bus.TypeRunFinished, Data: map[string]any{
		"runId": "run-a", "projectId": "p-hos", "ticketRef": "HOS-1", "pass": 1, "overall": "pass",
	}}); err != nil {
		t.Fatal(err)
	}

	for _, sub := range []*runs.Subscription{a, b} {
		for _, want := range []string{bus.TypeStageCompleted, bus.TypeRunAwaiting, bus.TypeRunFinished} {
			if got := recv(t, sub); got.Type != want || got.Data["runId"] != "run-a" {
				t.Errorf("got %s %v, want %s for run-a", got.Type, got.Data, want)
			}
		}
	}
	select {
	case ev := <-other.C:
		t.Errorf("run-b's stream received %v", ev)
	default:
	}
}

func TestRuns_HubIgnoresEventsWithoutARunAndForgetsClosedStreams(t *testing.T) {
	h := runs.NewHub()
	sub := h.Subscribe("run-a")
	if h.Watching("run-a") != 1 {
		t.Fatal("subscription not registered")
	}
	if err := h.Deliver(context.Background(), bus.CloudEvent{Type: bus.TypeStageCompleted, Data: map[string]any{"stage": "S00"}}); err != nil {
		t.Errorf("event without runId: %v", err)
	}
	select {
	case ev := <-sub.C:
		t.Errorf("received %v for an event without a run", ev)
	default:
	}
	sub.Close()
	sub.Close()
	if h.Watching("run-a") != 0 {
		t.Error("a closed stream is still registered")
	}
	if err := h.Deliver(context.Background(), bus.CloudEvent{Type: bus.TypeStageCompleted, Data: map[string]any{"runId": "run-a"}}); err != nil {
		t.Errorf("deliver after close: %v", err)
	}
}

func TestRuns_HubCutsLooseAStreamThatFallsBehind(t *testing.T) {
	h := runs.NewHub()
	slow := h.Subscribe("run-a")
	defer slow.Close()
	evt := bus.CloudEvent{Type: bus.TypeStageCompleted, Data: map[string]any{"runId": "run-a"}}
	for i := 0; i < 200; i++ {
		if err := h.Deliver(context.Background(), evt); err != nil {
			t.Fatal(err)
		}
	}
	if h.Watching("run-a") != 0 {
		t.Error("the slow stream is still registered")
	}
	n := 0
	for range slow.C {
		n++
	}
	if n == 0 || n >= 200 {
		t.Errorf("slow stream saw %d events before it was closed", n)
	}
}

func TestRuns_HubBindStopsAtTheFirstRefusal(t *testing.T) {
	refused := errors.New("no")
	calls := 0
	err := runs.NewHub().Bind(func(string, bus.Handler) error { calls++; return refused })
	if !errors.Is(err, refused) || calls != 1 {
		t.Errorf("Bind = %v after %d calls", err, calls)
	}
}
