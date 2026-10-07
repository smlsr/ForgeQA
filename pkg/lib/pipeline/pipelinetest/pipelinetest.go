// Package pipelinetest runs a ticket through the pipeline against in-memory
// fakes. Every stage ticket tests its stage with it:
//
//	h := pipelinetest.Run(t, ticket, myStage{})
//	h.RequireStages(t, "S00", ...)
//
// The harness registers the 13 stub stages, puts the given stages over them,
// seeds a queued run, publishes com.forgeqa.run.started on a FakeBus the worker
// is subscribed to, and returns what happened. The fake ports come from
// pkg/lib/ports/fakes; Deps lets a test script them (a tracker issue, a budget).
package pipelinetest

import (
	"context"
	"testing"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/wiring"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

// IDs of the seeded run.
const (
	ProjectID = "p-hos"
	RunID     = "01HZZZZZZZZZZZZZZZZZZZZZZ0"
)

// Options tune a harness. The zero value runs the whole pipeline of a fresh run.
type Options struct {
	// Phase, Stages and FromStage narrow the run like the run.started keys.
	Phase     common.Phase
	Stages    []common.StageID
	FromStage common.StageID
	// Mode defaults to fresh; Pass to 1.
	Mode common.RunMode
	Pass int
	// Concurrency is the worker limit; 0 means 1.
	Concurrency int
	// Prepare runs after the stores are seeded and before run.started is
	// published, to add rows of an earlier pass or script a fake.
	Prepare func(h *Harness)
	// NoStart builds the harness without publishing run.started.
	NoStart bool
}

// Harness is one in-memory worker with its stores and bus.
type Harness struct {
	Runner *pipeline.Runner
	Store  *pipeline.MemStore
	Queue  *workqueue.Queue
	Items  *workqueue.MemStore
	Bus    *bus.FakeBus
	Deps   ports.Deps
	Run    common.Run
	Ticket common.Ticket
}

// Run builds a harness, runs ticket through stages and returns it. stages
// replace the stub of the same id.
func Run(t testing.TB, ticket common.Ticket, stages ...pipeline.Stage) *Harness {
	t.Helper()
	return RunWith(t, Options{}, ticket, stages...)
}

// RunWith is Run with options.
func RunWith(t testing.TB, o Options, ticket common.Ticket, stages ...pipeline.Stage) *Harness {
	t.Helper()
	h := New(t, o, ticket, stages...)
	if o.Prepare != nil {
		o.Prepare(h)
	}
	if !o.NoStart {
		h.Start(t, o)
	}
	return h
}

// New builds the harness and subscribes the worker, without starting the run.
func New(t testing.TB, o Options, ticket common.Ticket, stages ...pipeline.Stage) *Harness {
	t.Helper()
	deps, err := wiring.Build(context.Background(), wiring.Options{
		Getenv:   func(k string) string { return map[string]string{wiring.EnvVar: wiring.EnvDev}[k] },
		Required: ports.Kinds(),
	})
	if err != nil {
		t.Fatalf("pipelinetest: build fake ports: %v", err)
	}
	reg := pipeline.NewStubRegistry()
	for _, s := range stages {
		reg.Register(s)
	}
	mode, pass := o.Mode, o.Pass
	if mode == "" {
		mode = common.RunModeFresh
	}
	if pass == 0 {
		pass = 1
	}
	ref := ticket.Key
	if ref == "" {
		ref = ticket.TempID
	}
	run := common.Run{
		ID: RunID, ProjectID: ProjectID, TicketRef: ref, Pass: pass, Mode: mode,
		Status: common.RunStatusQueued, Trigger: common.TriggerManual,
	}
	store := pipeline.NewMemStore()
	store.AddRun(run)
	store.AddTicket(ref, ticket)
	store.Lock(ProjectID, ref)
	items := workqueue.NewMemStore()
	q := workqueue.New(items, nil)
	fb := bus.NewFakeBus("qa-worker")

	runner, err := pipeline.NewRunner(pipeline.Options{
		Deps: deps, Store: store, Queue: q, Events: fb, Registry: reg,
		Config: pipeline.Config{Concurrency: max(o.Concurrency, 1)}, Logger: zerolog.Nop(),
	})
	if err != nil {
		t.Fatalf("pipelinetest: %v", err)
	}
	for typ, handler := range runner.Handlers() {
		if err := fb.Subscribe("qa-worker", typ, handler); err != nil {
			t.Fatalf("pipelinetest: subscribe %s: %v", typ, err)
		}
	}
	return &Harness{Runner: runner, Store: store, Queue: q, Items: items, Bus: fb, Deps: deps, Run: run, Ticket: ticket}
}

// Start publishes run.started for the seeded run. The FakeBus delivers it to
// the worker before Publish returns.
func (h *Harness) Start(t testing.TB, o Options) {
	t.Helper()
	data := map[string]any{
		"runId": h.Run.ID, "projectId": h.Run.ProjectID, "ticketRef": h.Run.TicketRef,
		"pass": h.Run.Pass, "mode": string(h.Run.Mode), "phase": string(o.Phase),
	}
	if o.FromStage != "" {
		data["fromStage"] = string(o.FromStage)
	}
	if len(o.Stages) > 0 {
		data["stages"] = o.Stages
	}
	if err := h.Bus.Publish(context.Background(), bus.Event{Type: bus.TypeRunStarted, Data: data}); err != nil {
		t.Fatalf("pipelinetest: publish run.started: %v", err)
	}
}

// Resume publishes run.resumed from stage.
func (h *Harness) Resume(t testing.TB, from common.StageID) {
	t.Helper()
	err := h.Bus.Publish(context.Background(), bus.Event{Type: bus.TypeRunResumed, Data: map[string]any{
		"runId": h.Run.ID, "projectId": h.Run.ProjectID, "fromStage": string(from), "actor": "u-test",
	}})
	if err != nil {
		t.Fatalf("pipelinetest: publish run.resumed: %v", err)
	}
}

// Rows returns the stage rows of the run in the order they were first written.
func (h *Harness) Rows() []common.StageResult { return h.Store.Results(h.Run.ID) }

// StageIDs returns the stage ids of Rows.
func (h *Harness) StageIDs() []common.StageID {
	var out []common.StageID
	for _, r := range h.Rows() {
		out = append(out, r.Stage)
	}
	return out
}

// Row returns the row of a stage.
func (h *Harness) Row(id common.StageID) (common.StageResult, bool) {
	for _, r := range h.Rows() {
		if r.Stage == id {
			return r, true
		}
	}
	return common.StageResult{}, false
}

// Events returns the published events of one type, oldest first.
func (h *Harness) Events(eventType string) []bus.CloudEvent { return h.Bus.EventsOfType(eventType) }

// WorkState returns the state of the run's work-queue item.
func (h *Harness) WorkState(t testing.TB) common.WorkState {
	t.Helper()
	item, err := h.Queue.Get(context.Background(), h.Run.ProjectID, h.Run.ID)
	if err != nil {
		t.Fatalf("pipelinetest: work item: %v", err)
	}
	return item.State
}

// CurrentRun returns the run as the store holds it now.
func (h *Harness) CurrentRun() common.Run {
	r, _ := h.Store.Run(h.Run.ID)
	return r
}
