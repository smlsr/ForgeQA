//go:build busintegration

package bus_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// TestBusIntegration_AC1_PublishReachesProbeThroughDaprAndRedis needs the
// compose stack (`make compose-up`). It publishes through the qa-poller sidecar
// (loopback 15001) and reads the event back from the busprobe that stands in
// for qa-worker (loopback 18081). Override the endpoints with DAPR_GRPC_PORT
// and QA_BUS_PROBE_URL.
func TestBusIntegration_AC1_PublishReachesProbeThroughDaprAndRedis(t *testing.T) {
	if os.Getenv("DAPR_GRPC_PORT") == "" {
		t.Setenv("DAPR_GRPC_PORT", "15001")
	}
	probe := os.Getenv("QA_BUS_PROBE_URL")
	if probe == "" {
		probe = "http://127.0.0.1:18081"
	}
	if _, err := http.Get(probe + "/healthz"); err != nil {
		t.Fatalf("busprobe not reachable at %s (run make compose-up): %v", probe, err)
	}

	runID := ids.New()
	data := map[string]any{
		"runId": runID, "projectId": "prj_it", "ticketRef": "FQA-IT",
		"pass": "A", "mode": "server", "phase": "intake",
	}
	pub := bus.NewDaprPublisher("qa-api")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := pub.Publish(ctx, bus.Event{Type: bus.TypeRunStarted, Data: data}); err != nil {
		t.Fatalf("publish: %v", err)
	}

	var got []bus.CloudEvent
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		got = got[:0]
		resp, err := http.Get(probe + "/received")
		if err != nil {
			t.Fatal(err)
		}
		var all []bus.CloudEvent
		err = json.NewDecoder(resp.Body).Decode(&all)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range all {
			if e.Data["runId"] == runID {
				got = append(got, e)
			}
		}
		if len(got) > 0 {
			break
		}
	}
	if len(got) != 1 {
		t.Fatalf("probe received %d events for run %s, want 1", len(got), runID)
	}
	e := got[0]
	if e.SpecVersion != "1.0" || e.Source != "forge-qa/qa-api" || e.Type != bus.TypeRunStarted {
		t.Fatalf("envelope = %+v", e)
	}
	for k, want := range data {
		if e.Data[k] != want {
			t.Errorf("data[%s] = %v, want %v", k, e.Data[k], want)
		}
	}
	if err := ids.Validate(e.ID); err != nil {
		t.Errorf("id %q: %v", e.ID, err)
	}
	t.Logf("received %s id=%s source=%s subject=%s", e.Type, e.ID, e.Source, e.Subject)
}
