package bus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

func newTestPublisher(side *stubSidecar, opts ...PublisherOption) *DaprPublisher {
	opts = append([]PublisherOption{withClientFactory(func() (pubsubClient, error) { return side, nil })}, opts...)
	return NewDaprPublisher("qa-api", opts...)
}

// The stub sidecar delivers what DaprPublisher sends to a Subscriber's HTTP
// routes, the way daprd delivers to the app port.
func TestBus_AC1_PublishedEventReachesSubscriberAsCloudEvent(t *testing.T) {
	sub := NewSubscriber("qa-worker", NewMemoryDedupe(nil))
	got := make(chan CloudEvent, 2)
	if err := sub.Handle(TypeRunStarted, func(_ context.Context, e CloudEvent) error { got <- e; return nil }); err != nil {
		t.Fatal(err)
	}
	app := httptest.NewServer(sub.Routes())
	defer app.Close()

	side := &stubSidecar{forward: func(ev sentEvent) {
		resp, err := http.Post(app.URL+EventsPathPrefix+ev.topic, ev.contentType, bytes.NewReader(ev.data))
		if err != nil {
			t.Errorf("deliver: %v", err)
			return
		}
		_ = resp.Body.Close()
	}}
	metrics := NewCounters()
	pub := newTestPublisher(side, WithPublisherMetrics(metrics))

	if err := pub.Publish(context.Background(), Event{Type: TypeRunStarted, Data: runStarted()}); err != nil {
		t.Fatal(err)
	}

	if len(side.sent) != 1 {
		t.Fatalf("sidecar got %d publishes, want 1", len(side.sent))
	}
	sent := side.sent[0]
	if sent.component != "qa-bus" || sent.topic != TypeRunStarted || sent.contentType != "application/cloudevents+json" {
		t.Fatalf("sidecar call = %+v", sent)
	}
	select {
	case e := <-got:
		if e.SpecVersion != "1.0" || e.Source != "forge-qa/qa-api" || e.Type != TypeRunStarted {
			t.Fatalf("envelope = %+v", e)
		}
		if e.DataContentType != "application/json" || e.Subject != "01JABC" {
			t.Fatalf("envelope = %+v", e)
		}
		if err := ids.Validate(e.ID); err != nil {
			t.Fatalf("id %q is not a ULID: %v", e.ID, err)
		}
		if e.Time.Location() != time.UTC || time.Since(e.Time) > time.Minute {
			t.Fatalf("time = %v", e.Time)
		}
		for k, want := range runStarted() {
			if e.Data[k] != want {
				t.Errorf("data[%s] = %v, want %v", k, e.Data[k], want)
			}
		}
		if len(e.Data) != len(runStarted()) {
			t.Errorf("data has %d keys, want %d: %v", len(e.Data), len(runStarted()), e.Data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber received nothing")
	}
	if metrics.Value(MetricPublished, "type", TypeRunStarted) != 1 {
		t.Errorf("published counter = %d, want 1", metrics.Value(MetricPublished, "type", TypeRunStarted))
	}
}

func TestBus_AC2_ForbiddenKeyRefusedNothingPublished(t *testing.T) {
	cases := map[string]map[string]any{
		"authorization":      {"authorization": "x"},
		"Authorization case": {"Authorization": "x"},
		"secret":             {"clientSecret": "x"},
		"token":              {"access_token": "x"},
		"prompt":             {"promptText": "x"},
		"completion":         {"completion": "x"},
		"bytes":              {"artifactBytes": "x"},
		"nested map":         {"context": map[string]any{"authorization": "x"}},
		"nested in slice":    {"items": []any{map[string]any{"token": "x"}}},
		"typed slice":        {"items": []map[string]any{{"token": "x"}}},
		"struct field":       {"item": struct{ Secret string }{"x"}},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			data := runStarted()
			for k, v := range extra {
				data[k] = v
			}
			fb := NewFakeBus("qa-api")
			err := fb.Publish(context.Background(), Event{Type: TypeRunStarted, Data: data})
			if !errors.Is(err, ErrForbiddenKey) || err.Error() != "bus: forbidden key" {
				t.Fatalf("err = %v, want bus: forbidden key", err)
			}
			if n := len(fb.Events()); n != 0 {
				t.Fatalf("FakeBus recorded %d events, want 0", n)
			}

			side := &stubSidecar{}
			if err := newTestPublisher(side).Publish(context.Background(), Event{Type: TypeRunStarted, Data: data}); !errors.Is(err, ErrForbiddenKey) {
				t.Fatalf("DaprPublisher err = %v, want ErrForbiddenKey", err)
			}
			if side.count() != 0 {
				t.Fatal("DaprPublisher sent an event with a forbidden key")
			}
		})
	}
}

func TestBus_AC2_ForbiddenKeyPathIsLoggedNeverTheValue(t *testing.T) {
	var buf bytes.Buffer
	pub := newTestPublisher(&stubSidecar{}, WithPublisherLogger(zerolog.New(&buf)))
	data := runStarted()
	data["context"] = map[string]any{"authorization": "Bearer abc.def.ghi"}
	err := pub.Publish(context.Background(), Event{Type: TypeRunStarted, Data: data})
	path, ok := ForbiddenKeyPath(err)
	if !ok || path != "context.authorization" {
		t.Fatalf("path = %q, %v", path, ok)
	}
	if !strings.Contains(buf.String(), "context.authorization") {
		t.Errorf("log lacks the key path: %s", buf.String())
	}
	if strings.Contains(buf.String(), "abc.def.ghi") {
		t.Errorf("log leaks the value: %s", buf.String())
	}
	if _, ok := ForbiddenKeyPath(errors.New("other")); ok {
		t.Error("ForbiddenKeyPath matched an unrelated error")
	}
}

func TestBus_AC2_BearerValueIsRedactedNotPublishedRaw(t *testing.T) {
	const bearer = "Bearer abcdef1234567890.zzz"
	data := runStarted()
	data["reason"] = "upstream said " + bearer
	data["detail"] = map[string]any{"note": bearer, "list": []string{bearer}}

	fb := NewFakeBus("qa-api")
	if err := fb.Publish(context.Background(), Event{Type: TypeRunStarted, Data: data}); err != nil {
		t.Fatal(err)
	}
	evts := fb.Events()
	if len(evts) != 1 {
		t.Fatalf("recorded %d events, want 1", len(evts))
	}
	raw, err := json.Marshal(evts[0])
	if err != nil {
		t.Fatal(err)
	}
	redact.Test_NoLeak(t, raw, "abcdef1234567890")
	if !strings.Contains(string(raw), "Bearer ***") {
		t.Errorf("envelope lacks the masked bearer: %s", raw)
	}
	if data["reason"] != "upstream said "+bearer {
		t.Error("publish mutated the caller's data")
	}
}

func TestBus_AC2_RequiredKeysAndSubject(t *testing.T) {
	fb := NewFakeBus("qa-api")
	ctx := context.Background()

	data := runStarted()
	delete(data, "phase")
	if err := fb.Publish(ctx, Event{Type: TypeRunStarted, Data: data}); !errors.Is(err, ErrMissingKey) || !strings.Contains(err.Error(), `"phase"`) {
		t.Errorf("missing key err = %v", err)
	}
	if err := fb.Publish(ctx, Event{Type: TypeRunStarted}); !errors.Is(err, ErrMissingKey) {
		t.Errorf("nil data err = %v", err)
	}

	noSubject := map[string]any{"runId": "", "stage": "S01", "status": "ok", "costUsdMicros": 5}
	if err := fb.Publish(ctx, Event{Type: TypeStageCompleted, Data: noSubject}); !errors.Is(err, ErrMissingSubject) {
		t.Errorf("no subject err = %v, want ErrMissingSubject", err)
	}
	noSubject["runId"] = "r9"
	if err := fb.Publish(ctx, Event{Type: TypeStageCompleted, Data: noSubject}); err != nil {
		t.Fatal(err)
	}
	if got := fb.Events()[0].Subject; got != "r9" {
		t.Errorf("derived subject = %q, want r9", got)
	}
	if err := fb.Publish(ctx, Event{Type: TypeStageCompleted, Subject: "explicit", Data: noSubject}); err != nil {
		t.Fatal(err)
	}
	if got := fb.Events()[1].Subject; got != "explicit" {
		t.Errorf("subject = %q, want explicit", got)
	}

	bad := runStarted()
	bad["fn"] = func() {}
	if err := fb.Publish(ctx, Event{Type: TypeRunStarted, Data: bad}); !errors.Is(err, ErrInvalidData) {
		t.Errorf("unencodable data err = %v, want ErrInvalidData", err)
	}
	if n := len(fb.Events()); n != 2 {
		t.Errorf("recorded %d events, want 2", n)
	}
}

func TestBus_AC2_OptionalKeysAndLargeIntegersSurvive(t *testing.T) {
	fb := NewFakeBus("qa-worker")
	data := map[string]any{"runId": "r1", "projectId": "p1", "reason": "clarify", "approvalId": "ap1", "big": int64(9007199254740993)}
	if err := fb.Publish(context.Background(), Event{Type: TypeRunAwaiting, Data: data}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(fb.Events()[0])
	if !strings.Contains(string(raw), "9007199254740993") {
		t.Errorf("large integer lost precision: %s", raw)
	}
	if fb.Events()[0].Data["approvalId"] != "ap1" {
		t.Error("optional key dropped")
	}
}

func TestBus_PublisherFailures(t *testing.T) {
	ctx := context.Background()
	evt := Event{Type: TypeRunStarted, Data: runStarted()}

	connErr := errors.New("no sidecar")
	pub := NewDaprPublisher("qa-api", withClientFactory(func() (pubsubClient, error) { return nil, connErr }))
	if err := pub.Publish(ctx, evt); !errors.Is(err, connErr) {
		t.Errorf("connect err = %v", err)
	}

	boom := errors.New("broker down")
	metrics := NewCounters()
	pub = newTestPublisher(&stubSidecar{err: boom}, WithPublisherMetrics(metrics))
	if err := pub.Publish(ctx, evt); !errors.Is(err, boom) {
		t.Errorf("publish err = %v", err)
	}
	if metrics.Value(MetricPublished, "type", TypeRunStarted) != 0 {
		t.Error("failed publish was counted")
	}
}

func TestBus_PublisherConnectsOnceAndUsesComponentAndClock(t *testing.T) {
	side := &stubSidecar{}
	calls := 0
	clk := clock.NewFake(time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC))
	pub := NewDaprPublisher("qa-poller",
		withClientFactory(func() (pubsubClient, error) { calls++; return side, nil }),
		WithComponent("qa-bus-gcp"), WithPublisherClock(clk))
	for range 2 {
		if err := pub.Publish(context.Background(), Event{Type: TypeRunStarted, Data: runStarted()}); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Errorf("client factory called %d times, want 1", calls)
	}
	if side.sent[0].component != "qa-bus-gcp" {
		t.Errorf("component = %q", side.sent[0].component)
	}
	var env CloudEvent
	if err := json.Unmarshal(side.sent[0].data, &env); err != nil {
		t.Fatal(err)
	}
	if env.Source != "forge-qa/qa-poller" || !env.Time.Equal(clk.Now()) {
		t.Errorf("envelope = %+v", env)
	}
}

func TestBus_ComponentFromEnv(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if got := Component(get); got != "qa-bus" {
		t.Errorf("default = %q", got)
	}
	env["QA_BUS_COMPONENT"] = "other"
	if got := Component(get); got != "other" {
		t.Errorf("override = %q", got)
	}
}

func TestBus_DecodeData(t *testing.T) {
	fb := NewFakeBus("qa-api")
	if err := fb.Publish(context.Background(), Event{Type: TypeRunStarted, Data: runStarted()}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		RunID string `json:"runId"`
		Pass  string `json:"pass"`
	}
	if err := fb.Events()[0].DecodeData(&got); err != nil || got.RunID != "01JABC" || got.Pass != "A" {
		t.Fatalf("DecodeData = %+v, %v", got, err)
	}
	var wrong struct {
		RunID int `json:"runId"`
	}
	if err := fb.Events()[0].DecodeData(&wrong); err == nil {
		t.Error("DecodeData accepted a type mismatch")
	}
	bad := CloudEvent{Data: map[string]any{"f": func() {}}}
	if err := bad.DecodeData(&got); err == nil {
		t.Error("DecodeData accepted unencodable data")
	}
}
