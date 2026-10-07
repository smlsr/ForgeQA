package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

const (
	testProject = "p-hos"
	testRun     = "01HZZZZZZZZZZZZZZZZZZZZZZ0"
)

type rig struct {
	store     *pipeline.MemStore
	items     *workqueue.MemStore
	workerBus *bus.FakeBus
	w         *worker
}

func newRig(t *testing.T, registry *pipeline.Registry, ready map[string]checkFunc) *rig {
	t.Helper()
	store := pipeline.NewMemStore()
	store.AddRun(common.Run{ID: testRun, ProjectID: testProject, TicketRef: "FQA-1", Pass: 1, Mode: common.RunModeFresh, Status: common.RunStatusQueued})
	items := workqueue.NewMemStore()
	wb := bus.NewFakeBus(serviceName)
	if registry == nil {
		registry = pipeline.NewStubRegistry()
	}
	w, err := assemble(parts{
		Deps: ports.Deps{}, Store: store, Items: items, Publisher: wb, Dedupe: bus.NewMemoryDedupe(nil),
		Component: bus.DefaultComponent, Concurrency: 2, Registry: registry, Ready: ready, Logger: zerolog.Nop(),
	})
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	return &rig{store: store, items: items, workerBus: wb, w: w}
}

func (r *rig) rows() []common.StageID {
	var out []common.StageID
	for _, row := range r.store.Results(testRun) {
		out = append(out, row.Stage)
	}
	return out
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))
	return rec
}

// publishedByAPI returns the run.started event qa-api publishes for POST /v1/runs.
func publishedByAPI(t *testing.T, apiBus *bus.FakeBus) bus.CloudEvent {
	t.Helper()
	err := apiBus.Publish(context.Background(), bus.Event{Type: bus.TypeRunStarted, Data: map[string]any{
		"runId": testRun, "projectId": testProject, "ticketRef": "FQA-1", "pass": 1, "mode": "fresh", "phase": "all",
	}})
	if err != nil {
		t.Fatalf("publish run.started: %v", err)
	}
	return apiBus.EventsOfType(bus.TypeRunStarted)[0]
}

// sidecar stands in for daprd with a durable stream behind it: it keeps every
// event it is given and, once the app answers GET /dapr/subscribe, delivers the
// buffered events of the topics the app subscribed to, like a Redis Streams
// consumer group created after the events were written.
type sidecar struct {
	t      *testing.T
	events []bus.CloudEvent
}

func (s *sidecar) deliver(app http.Handler) []bus.Ack {
	s.t.Helper()
	rec := get(s.t, app, bus.SubscribePath)
	var subs []struct {
		Topic  string            `json:"topic"`
		Routes map[string]string `json:"routes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &subs); err != nil {
		s.t.Fatalf("subscribe answer: %v", err)
	}
	var acks []bus.Ack
	for _, evt := range s.events {
		for _, sub := range subs {
			if sub.Topic != evt.Type {
				continue
			}
			raw, _ := json.Marshal(evt)
			req := httptest.NewRequest(http.MethodPost, sub.Routes["default"], bytes.NewReader(raw))
			out := httptest.NewRecorder()
			app.ServeHTTP(out, req)
			var ack struct{ Status bus.Ack }
			_ = json.Unmarshal(out.Body.Bytes(), &ack)
			acks = append(acks, ack.Status)
		}
	}
	return acks
}

func TestWorker_AC5_RunQueuedWhileTheWorkerWasDownRunsWhenItStarts(t *testing.T) {
	apiBus := bus.NewFakeBus("qa-api")
	started := publishedByAPI(t, apiBus)
	side := &sidecar{t: t, events: []bus.CloudEvent{started}}

	r := newRig(t, nil, nil)
	if run, _ := r.store.Run(testRun); run.Status != common.RunStatusQueued {
		t.Fatalf("run status before the worker started = %s, want queued", run.Status)
	}
	if got := r.rows(); len(got) != 0 {
		t.Fatalf("rows before the worker started: %v", got)
	}

	acks := side.deliver(r.w.Handler)

	if !slices.Equal(acks, []bus.Ack{bus.AckSuccess}) {
		t.Fatalf("acks = %v, want one SUCCESS", acks)
	}
	if got := r.rows(); len(got) != 13 {
		t.Fatalf("rows after the buffered event was delivered = %v, want 13", got)
	}
	if run, _ := r.store.Run(testRun); run.Status != common.RunStatusRisk {
		t.Errorf("run status = %s, want risk", run.Status)
	}
	if n := len(r.workerBus.EventsOfType(bus.TypeRunFinished)); n != 1 {
		t.Errorf("run.finished = %d, want 1", n)
	}

	// Redis redelivers an unacknowledged message; here the sidecar repeats it.
	again := side.deliver(r.w.Handler)
	if !slices.Equal(again, []bus.Ack{bus.AckSuccess}) || len(r.workerBus.EventsOfType(bus.TypeRunFinished)) != 1 {
		t.Errorf("a redelivered event ran the run again: acks %v, run.finished %d", again, len(r.workerBus.EventsOfType(bus.TypeRunFinished)))
	}
}

func TestWorker_AC5_WorkerSubscribesToRunStartedAndRunResumed(t *testing.T) {
	r := newRig(t, nil, nil)
	rec := get(t, r.w.Handler, bus.SubscribePath)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", bus.SubscribePath, rec.Code)
	}
	var subs []struct {
		PubsubName string `json:"pubsubname"`
		Topic      string `json:"topic"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &subs); err != nil {
		t.Fatal(err)
	}
	var topics []string
	for _, s := range subs {
		topics = append(topics, s.Topic)
		if s.PubsubName != "qa-bus" {
			t.Errorf("subscription component = %q, want qa-bus", s.PubsubName)
		}
	}
	slices.Sort(topics)
	want := []string{bus.TypeRunResumed, bus.TypeRunStarted}
	slices.Sort(want)
	if !slices.Equal(topics, want) {
		t.Fatalf("topics = %v, want %v", topics, want)
	}
}

func TestWorker_AC7_HealthzAndReadyz(t *testing.T) {
	healthy := true
	r := newRig(t, nil, map[string]checkFunc{
		"db": func(context.Context) error { return nil },
		"bus": func(context.Context) error {
			if healthy {
				return nil
			}
			return errors.New("sidecar down")
		},
	})
	rec := get(t, r.w.Handler, "/healthz")
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok"}` {
		t.Fatalf("/healthz = %d %q", rec.Code, rec.Body.String())
	}
	rec = get(t, r.w.Handler, "/readyz")
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok","checks":{"bus":"ok","db":"ok"}}` {
		t.Fatalf("/readyz = %d %q", rec.Code, rec.Body.String())
	}
	healthy = false
	rec = get(t, r.w.Handler, "/readyz")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"bus":"failed"`) || !strings.Contains(rec.Body.String(), `"db":"ok"`) {
		t.Fatalf("/readyz with a dead sidecar = %d %q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("content type = %q", rec.Header().Get("Content-Type"))
	}
}

func TestWorker_AC7_ReadyzIsOkWithoutChecks(t *testing.T) {
	r := newRig(t, nil, nil)
	rec := get(t, r.w.Handler, "/readyz")
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok","checks":{}}` {
		t.Fatalf("/readyz = %d %q", rec.Code, rec.Body.String())
	}
}

func TestWorker_AC7_DaprHealthCheckReadsTheSidecar(t *testing.T) {
	status := http.StatusNoContent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1.0/healthz/outbound" {
			http.NotFound(w, req)
			return
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	check := daprHealthCheck(srv.Client(), port)
	if err := check(context.Background()); err != nil {
		t.Fatalf("healthy sidecar: %v", err)
	}
	status = http.StatusInternalServerError
	if err := check(context.Background()); err == nil {
		t.Error("an unhealthy sidecar passed")
	}
	srv.Close()
	if err := check(context.Background()); err == nil {
		t.Error("an unreachable sidecar passed")
	}
}

func TestWorker_AC7_ConfigDefaultsAndValidation(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	cfg, err := loadConfig(env(nil))
	if err != nil || cfg.HealthAddr != ":8081" || cfg.Concurrency != 2 || cfg.LogLevel != "info" {
		t.Fatalf("defaults = %+v, %v", cfg, err)
	}
	cfg, err = loadConfig(env(map[string]string{"QA_HEALTH_ADDR": ":9", "QA_WORKER_CONCURRENCY": " 7 ", "LOG_LEVEL": "debug", "DATABASE_URL": "u"}))
	if err != nil || cfg.HealthAddr != ":9" || cfg.Concurrency != 7 || cfg.LogLevel != "debug" || cfg.DatabaseURL != "u" {
		t.Fatalf("env config = %+v, %v", cfg, err)
	}
	for _, bad := range []string{"0", "-1", "two", "1.5"} {
		if _, err := loadConfig(env(map[string]string{"QA_WORKER_CONCURRENCY": bad})); err == nil {
			t.Errorf("QA_WORKER_CONCURRENCY=%q accepted", bad)
		}
	}
}

func TestWorker_AC7_RunFlagsAndStartupErrors(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	var out, errOut bytes.Buffer
	if code := run([]string{"--version"}, &out, &errOut, env(nil)); code != 0 || strings.TrimSpace(out.String()) != version {
		t.Errorf("--version = %d %q", code, out.String())
	}
	if code := run([]string{"--nope"}, &out, &errOut, env(nil)); code != 2 {
		t.Errorf("unknown flag = %d, want 2", code)
	}
	if code := run(nil, &out, &errOut, env(map[string]string{"QA_WORKER_CONCURRENCY": "x"})); code != 2 {
		t.Errorf("bad concurrency = %d, want 2", code)
	}
	errOut.Reset()
	if code := run(nil, &out, &errOut, env(map[string]string{"QA_ENV": "dev"})); code != 1 || !strings.Contains(errOut.String(), "DATABASE_URL") {
		t.Errorf("no DATABASE_URL = %d %q, want exit 1 naming DATABASE_URL", code, errOut.String())
	}
}

func TestWorker_AC7_HealthcheckFlagProbesHealthz(t *testing.T) {
	r := newRig(t, nil, nil)
	srv := httptest.NewServer(r.w.Handler)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	var out, errOut bytes.Buffer
	if code := run([]string{"--healthcheck"}, &out, &errOut, func(k string) string {
		if k == "QA_HEALTH_ADDR" {
			return addr
		}
		return ""
	}); code != 0 {
		t.Fatalf("--healthcheck against a live worker = %d %q", code, errOut.String())
	}
	srv.Close()
	if code := run([]string{"--healthcheck"}, &out, &errOut, func(k string) string {
		if k == "QA_HEALTH_ADDR" {
			return addr
		}
		return ""
	}); code != 1 {
		t.Fatalf("--healthcheck against a dead worker = %d, want 1", code)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

func TestWorker_AC7_GracefulShutdownFinishesTheStageAndReturnsTheDeliveryForRedelivery(t *testing.T) {
	appCtx, stop := context.WithCancel(context.Background())
	defer stop()
	inStage, release := make(chan struct{}), make(chan struct{})
	reg := pipeline.NewStubRegistry()
	reg.Register(blockingStage{id: common.StageS03, entered: inStage, release: release})
	r := newRig(t, reg, nil)

	addr := freeAddr(t)
	served := make(chan error, 1)
	go func() { served <- serve(appCtx, addr, r.w.Handler) }()
	waitHTTP(t, "http://"+addr+"/healthz")

	started := publishedByAPI(t, bus.NewFakeBus("qa-api"))
	raw, _ := json.Marshal(started)
	type answer struct {
		ack bus.Ack
		err error
	}
	answered := make(chan answer, 1)
	go func() {
		resp, err := http.Post("http://"+addr+bus.EventsPathPrefix+started.Type, "application/json", bytes.NewReader(raw))
		if err != nil {
			answered <- answer{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		var body struct{ Status bus.Ack }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&body)
		answered <- answer{ack: body.Status}
	}()

	select {
	case <-inStage:
	case <-time.After(5 * time.Second):
		t.Fatal("S03 never started")
	}
	stop()
	select {
	case a := <-answered:
		t.Fatalf("the delivery was answered (%v) while S03 was still running", a)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	a := <-answered
	if a.err != nil || a.ack != bus.AckRetry {
		t.Fatalf("answer = %+v, want RETRY so the bus redelivers", a)
	}
	if err := <-served; err != nil {
		t.Fatalf("serve: %v", err)
	}
	if got := r.rows(); !slices.Equal(got, []common.StageID{"S00", "S01", "S02", "S03"}) {
		t.Fatalf("rows = %v, want S00..S03: the current stage finished and none started after", got)
	}
	if n := len(r.workerBus.EventsOfType(bus.TypeRunFinished)); n != 0 {
		t.Errorf("run.finished published during shutdown")
	}
}

type blockingStage struct {
	id               common.StageID
	entered, release chan struct{}
}

func (b blockingStage) ID() common.StageID { return b.id }
func (b blockingStage) Run(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
	close(b.entered)
	<-b.release
	return pipeline.StageOutput{Output: map[string]any{"impact": map[string]any{}, "areas": map[string]any{}}}, nil
}

func waitHTTP(t *testing.T, url string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			return
		}
	}
	t.Fatalf("%s did not come up", url)
}

func TestWorker_AC7_ServeReturnsTheListenError(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	if err := serve(context.Background(), l.Addr().String(), http.NotFoundHandler()); err == nil {
		t.Fatal("serve on a busy port returned nil")
	}
}

func TestWorker_AC7_DuplicateReadinessCheckIsRefused(t *testing.T) {
	r := newReadiness()
	ok := func(context.Context) error { return nil }
	if err := r.register("db", ok); err != nil {
		t.Fatal(err)
	}
	if err := r.register("db", ok); err == nil {
		t.Error("duplicate check accepted")
	}
	if err := r.register("", ok); err == nil {
		t.Error("nameless check accepted")
	}
	if err := r.register("x", nil); err == nil {
		t.Error("nil check accepted")
	}
}
