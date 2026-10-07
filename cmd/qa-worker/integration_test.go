//go:build workerintegration

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// The component is the qa-bus of deploy/dapr/components/qa-bus.yaml pointed at
// the compose Redis on the host and at logical database 14, so the test never
// sees or leaves events of other suites in database 0.
const itComponent = `apiVersion: dapr.io/v1alpha1
kind: Component
metadata:
  name: qa-bus
spec:
  type: pubsub.redis
  version: v1
  metadata:
    - name: redisHost
      value: localhost:6379
    - name: redisPassword
      value: ""
    - name: redisDB
      value: "14"
    - name: enableTLS
      value: "false"
    - name: consumerID
      value: "{appID}"
`

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func daprd(t *testing.T, components, appID string, httpPort, grpcPort, appPort int) {
	t.Helper()
	image := os.Getenv("DAPRD_IMAGE")
	if image == "" {
		image = "daprio/daprd:1.14.4"
	}
	args := []string{"run", "-d", "--rm", "--name", "w001-it-" + appID, "--network", "host", "-v", components + ":/components:ro", image,
		"./daprd", "--app-id", appID, "--dapr-http-port", fmt.Sprint(httpPort), "--dapr-grpc-port", fmt.Sprint(grpcPort),
		"--resources-path", "/components", "--log-level", "info", "--dapr-internal-grpc-port", fmt.Sprint(grpcPort + 100),
		"--metrics-port", fmt.Sprint(httpPort + 100), "--enable-mtls=false"}
	if appPort > 0 {
		args = append(args, "--app-port", fmt.Sprint(appPort), "--app-protocol", "http")
	}
	id := docker(t, args...)
	t.Cleanup(func() {
		if t.Failed() {
			logs, _ := exec.Command("docker", "logs", "--tail", "40", id).CombinedOutput()
			t.Logf("daprd %s logs:\n%s", appID, logs)
		}
		_ = exec.Command("docker", "rm", "-f", id).Run()
	})
	waitFor(t, 30*time.Second, func() bool {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/v1.0/healthz/outbound", httpPort))
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode/100 == 2
	})
}

func waitFor(t *testing.T, d time.Duration, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(d); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("condition not met within %s", d)
}

// TestWorkerIntegration_AC5_BufferedRunStartedIsProcessedWhenTheWorkerStarts
// needs docker, the compose Redis on localhost:6379 and the daprd image
// (make compose-up pulls it). It publishes run.started through a real sidecar
// while no worker exists, checks the run is still queued, then starts the
// worker and its sidecar and waits for the Redis Streams consumer group to
// hand the buffered event over.
func TestWorkerIntegration_AC5_BufferedRunStartedIsProcessedWhenTheWorkerStarts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "qa-bus.yaml"), []byte(itComponent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "exec", "forge-qa-redis-1", "redis-cli", "-n", "14", "flushdb").Run()
	})
	_ = exec.Command("docker", "exec", "forge-qa-redis-1", "redis-cli", "-n", "14", "flushdb").Run()

	// qa-api side: a sidecar and a publisher. The worker does not exist yet.
	daprd(t, dir, "qa-api-it", 3611, 51011, 0)
	t.Setenv("DAPR_GRPC_PORT", "51011")
	runID := ids.New()
	const project = "p-hos"
	pub := bus.NewDaprPublisher("qa-api")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := pub.Publish(ctx, bus.Event{Type: bus.TypeRunStarted, Data: map[string]any{
		"runId": runID, "projectId": project, "ticketRef": "FQA-IT", "pass": 1, "mode": "fresh", "phase": "all",
	}}); err != nil {
		t.Fatalf("POST /v1/runs equivalent (publish run.started): %v", err)
	}

	r := newRig(t, nil, nil)
	r.store.AddRun(common.Run{ID: runID, ProjectID: project, TicketRef: "FQA-IT", Pass: 1, Mode: common.RunModeFresh, Status: common.RunStatusQueued})
	time.Sleep(2 * time.Second)
	if run, _ := r.store.Run(runID); run.Status != common.RunStatusQueued {
		t.Fatalf("run status with the worker down = %s, want queued", run.Status)
	}

	// The worker comes up: its HTTP server first, then its sidecar.
	appCtx, stop := context.WithCancel(context.Background())
	defer stop()
	go func() { _ = serve(appCtx, "127.0.0.1:18092", r.w.Handler) }()
	waitHTTP(t, "http://127.0.0.1:18092/healthz")
	daprd(t, dir, "qa-worker-it", 3612, 51012, 18092)

	waitFor(t, 60*time.Second, func() bool { return len(r.workerBus.EventsOfType(bus.TypeRunFinished)) > 0 })
	rows := r.store.Results(runID)
	if len(rows) != 13 {
		t.Fatalf("rows = %d, want 13", len(rows))
	}
	if n := len(r.workerBus.EventsOfType(bus.TypeRunFinished)); n != 1 {
		t.Errorf("run.finished = %d, want 1", n)
	}
	if run, _ := r.store.Run(runID); run.Status != common.RunStatusRisk {
		t.Errorf("run status = %s, want risk", run.Status)
	}
}
