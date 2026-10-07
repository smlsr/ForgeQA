package s11dispose_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/wiring"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s11dispose"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

const (
	projectID = "p-hos"
	runID     = "01HZZZZZZZZZZZZZZZZZZZZZZ1"
	ticketRef = "FQA-7"
	commit    = "0123456789abcdef0123456789abcdef01234567"
	prURL     = "https://scm.example.test/acme/shop/pull-requests/42"
)

// stageFunc is a pipeline stage written inline.
type stageFunc struct {
	id  common.StageID
	run func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error)
}

func (s stageFunc) ID() common.StageID { return s.id }
func (s stageFunc) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	return s.run(ctx, rc)
}

func outputStage(id common.StageID, out any) stageFunc {
	return stageFunc{id: id, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Output: out}, nil
	}}
}

// queueDouble is the manual queue as A-007 specifies it: only pass and risk
// verdicts get a row, and every row publishes queue.enqueued.
type queueDouble struct {
	mu   sync.Mutex
	bus  bus.Publisher
	rows []common.Verdict
}

var _ ports.ManualQueue = (*queueDouble)(nil)

func (q *queueDouble) Enqueue(ctx context.Context, v common.Verdict) (string, error) {
	if v.Overall != common.OverallPass && v.Overall != common.OverallRisk {
		return "", fmt.Errorf("%w: %s", ports.ErrNotQueueable, v.Overall)
	}
	q.mu.Lock()
	q.rows = append(q.rows, v)
	id := fmt.Sprintf("q-%d", len(q.rows))
	q.mu.Unlock()
	err := q.bus.Publish(ctx, bus.Event{Type: bus.TypeQueueEnqueued, Data: map[string]any{
		"queueId": id, "runId": v.RunID, "projectId": v.ProjectID, "overall": string(v.Overall),
		"slaDueAt": "2026-10-08T10:00:00Z",
	}})
	return id, err
}

func (q *queueDouble) Rows() []common.Verdict {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]common.Verdict(nil), q.rows...)
}

type auditNop struct{}

func (auditNop) Audit(context.Context, library.AuditEntry) error { return nil }

type learnerSpy struct {
	mu   sync.Mutex
	runs []common.Run
	err  error
}

func (l *learnerSpy) OnRunFinished(_ context.Context, run common.Run) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.runs = append(l.runs, run)
	return l.err
}

// env is one in-memory worker that runs a verdict through S11.
type env struct {
	t       testing.TB
	runner  *pipeline.Runner
	store   *pipeline.MemStore
	queue   *workqueue.Queue
	bus     *bus.FakeBus
	disp    *s11dispose.MemStore
	mq      *queueDouble
	scm     *fakes.Scm
	bundle  *fakes.BundleWriter
	library *library.Library
	objects *fakes.ObjectStore
	learner *learnerSpy
	run     common.Run
}

type envOpts struct {
	verdict   common.Verdict
	ticket    common.Ticket
	project   common.ProjectConfig
	ref       *common.RunRef
	extra     []pipeline.Stage
	previous  []common.Verdict
	noLibrary bool
	deps      func(d *s11dispose.Deps)
}

func newTicket(key string) common.Ticket {
	return common.Ticket{
		Key: key, TempID: "W-021", Summary: "S11 dispose", IssueType: common.IssueTypeStory,
		AcceptanceCriteria: []common.AcceptanceCriterion{{ID: "AC-1", Kind: common.AcKindHappy, Text: "Given x when y then z"}},
	}
}

func verdictOf(overall common.Overall) common.Verdict {
	status := map[common.Overall]common.AcStatus{
		common.OverallPass: common.AcStatusPass, common.OverallFail: common.AcStatusFail,
		common.OverallRisk: common.AcStatusRisk, common.OverallKickedBack: common.AcStatusBlocked, common.OverallRunning: common.AcStatusUntested,
	}[overall]
	return common.Verdict{
		RunID: runID, ProjectID: projectID, TicketRef: ticketRef, Pass: 2, Overall: overall,
		PerAC: []common.AcResult{
			{ACID: "AC-1", Status: common.AcStatusPass, EvidenceKeys: []string{"qa/t1/p-hos/FQA-7/pass2/junit/ac1.xml"}},
			{ACID: "AC-2", Status: status},
		},
		Cases:         []common.CaseResult{{CaseID: "c1", ACID: "AC-1", SkillKey: "gotest-unit", Status: common.TestStatusPass}},
		Gates:         []common.Gate{{Name: "coverageChangedPct", Value: 91, Threshold: 80, Passed: true}},
		CostUsdMicros: 2_500_000,
	}
}

func newEnv(t testing.TB, o envOpts) *env {
	t.Helper()
	deps, err := wiring.Build(context.Background(), wiring.Options{
		Getenv:   func(k string) string { return map[string]string{wiring.EnvVar: wiring.EnvDev}[k] },
		Required: ports.Kinds(),
	})
	if err != nil {
		t.Fatalf("fake ports: %v", err)
	}
	fb := bus.NewFakeBus("qa-worker")
	e := &env{t: t, bus: fb, disp: s11dispose.NewMemStore(), mq: &queueDouble{bus: fb}, scm: fakes.NewScm(), bundle: fakes.NewBundleWriter(), learner: &learnerSpy{}}

	libStore := library.NewMemStore()
	e.library, err = library.New(library.Deps{Store: libStore, Bus: fb, Memory: fakes.NewMemory(), Audit: auditNop{}}, library.Options{})
	if err != nil {
		t.Fatalf("library: %v", err)
	}
	if !o.noLibrary {
		deps.Library = e.library.Port()
	}
	deps.ManualQueue, deps.Scm, deps.BundleWriter = e.mq, e.scm, e.bundle
	e.objects = deps.ObjectStore.(*fakes.ObjectStore)
	cfg := fakes.NewConfigReader().Set(projectID, o.project, nil)
	deps.Config = cfg

	for _, v := range o.previous {
		e.disp.AddVerdict(projectID, v)
	}
	sd := s11dispose.Deps{Store: e.disp, Learner: e.learner, BaseURL: "https://console.example.test"}
	if o.deps != nil {
		o.deps(&sd)
	}
	stage, err := s11dispose.New(sd)
	if err != nil {
		t.Fatalf("s11dispose.New: %v", err)
	}

	reg := pipeline.NewStubRegistry()
	reg.Register(outputStage(common.StageS10, o.verdict))
	for _, s := range o.extra {
		reg.Register(s)
	}
	reg.Register(stage)

	e.run = common.Run{
		ID: runID, ProjectID: projectID, TicketRef: ticketRef, Pass: 2, Mode: common.RunModeFresh,
		Status: common.RunStatusQueued, Trigger: common.TriggerManual, Ref: o.ref,
	}
	e.store = pipeline.NewMemStore()
	e.store.AddRun(e.run)
	e.store.AddTicket(ticketRef, o.ticket)
	e.store.Lock(projectID, ticketRef)
	e.queue = workqueue.New(workqueue.NewMemStore(), nil)
	e.runner, err = pipeline.NewRunner(pipeline.Options{
		Deps: deps, Store: e.store, Queue: e.queue, Events: fb, Registry: reg,
		Config: pipeline.Config{Concurrency: 1}, Logger: zerolog.Nop(),
	})
	if err != nil {
		t.Fatalf("runner: %v", err)
	}
	for typ, h := range e.runner.Handlers() {
		if err := fb.Subscribe("qa-worker", typ, h); err != nil {
			t.Fatalf("subscribe %s: %v", typ, err)
		}
	}
	return e
}

// start publishes run.started and returns once the worker finished the run.
func (e *env) start() {
	e.t.Helper()
	err := e.bus.Publish(context.Background(), bus.Event{Type: bus.TypeRunStarted, Data: map[string]any{
		"runId": runID, "projectId": projectID, "ticketRef": ticketRef, "pass": 2, "mode": "fresh", "phase": "",
	}})
	if err != nil {
		e.t.Fatalf("publish run.started: %v", err)
	}
}

func (e *env) workState() common.WorkState {
	e.t.Helper()
	item, err := e.queue.Get(context.Background(), projectID, runID)
	if err != nil {
		e.t.Fatalf("work item: %v", err)
	}
	return item.State
}

func (e *env) report() s11dispose.Output {
	e.t.Helper()
	var row common.StageResult
	for _, r := range e.store.Results(runID) {
		if r.Stage == common.StageS11 {
			row = r
		}
	}
	if row.Stage == "" {
		e.t.Fatalf("no S11 row; stages: %v", e.store.Results(runID))
	}
	if row.Status != common.StageStatusOk {
		e.t.Fatalf("S11 status %s: %s", row.Status, row.Output)
	}
	var out s11dispose.Output
	if err := json.Unmarshal(row.Output, &out); err != nil {
		e.t.Fatalf("decode 11-report: %v", err)
	}
	return out
}

func (e *env) eventTypes() []string {
	var out []string
	for _, ev := range e.bus.Events() {
		out = append(out, ev.Type)
	}
	return out
}

func count(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

func sorted(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

var errBoom = errors.New("boom")

var _ = time.Second
