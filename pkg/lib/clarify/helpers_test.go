package clarify_test

import (
	"context"
	"errors"
	"hash/fnv"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/clarify"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	project = "01JCLARPROJECTAAAAAAAAAAA1"
	ticket  = "FQA-100"
)

var ctx = context.Background()

// bowEmbedder is a deterministic bag-of-words embedder: texts that share words
// have a high cosine, unrelated texts a low one.
type bowEmbedder struct {
	mu    sync.Mutex
	calls int
	fail  error
	reply string
}

var _ ports.Models = (*bowEmbedder)(nil)

func (e *bowEmbedder) Complete(context.Context, common.ModelRequest) (common.ModelResponse, error) {
	if e.fail != nil {
		return common.ModelResponse{}, e.fail
	}
	return common.ModelResponse{Text: e.reply}, nil
}

func (e *bowEmbedder) Embed(_ context.Context, _ string, texts []string) ([][]float32, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	if e.fail != nil {
		return nil, e.fail
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, 64)
		for _, w := range strings.FieldsFunc(strings.ToLower(t), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			h := fnv.New32a()
			_, _ = h.Write([]byte(w))
			v[h.Sum32()%64]++
		}
		var n float64
		for _, x := range v {
			n += float64(x) * float64(x)
		}
		if n > 0 {
			for j := range v {
				v[j] = float32(float64(v[j]) / math.Sqrt(n))
			}
		}
		out[i] = v
	}
	return out, nil
}

// publishingRuns is the Runs the qa-api provides: Resume moves the run and
// publishes run.resumed, the event the worker's runner consumes.
type publishingRuns struct {
	*fakes.Runs
	bus *bus.FakeBus
}

func (p *publishingRuns) Resume(c context.Context, id string, from common.StageID) (common.Run, error) {
	r, err := p.Runs.Resume(c, id, from)
	if err != nil {
		return r, err
	}
	return r, p.bus.Publish(c, bus.Event{Type: bus.TypeRunResumed, Subject: id, Data: map[string]any{
		"runId": id, "fromStage": string(from), "actor": "clarify",
	}})
}

type kick struct{ ProjectID, RunID, Reason string }

type kicker struct {
	mu    sync.Mutex
	calls []kick
	fail  error
}

func (k *kicker) KickBack(_ context.Context, projectID, runID, reason string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fail != nil {
		return k.fail
	}
	k.calls = append(k.calls, kick{projectID, runID, reason})
	return nil
}

func (k *kicker) all() []kick {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]kick(nil), k.calls...)
}

type env struct {
	eng      *clarify.Engine
	store    *clarify.MemStore
	bus      *bus.FakeBus
	runs     *publishingRuns
	memory   *fakes.Memory
	tracker  *fakes.Tracker
	notifier *fakes.Notifier
	config   *fakes.ConfigReader
	embed    *bowEmbedder
	kicker   *kicker
	clock    *clock.Fake
	run      common.Run
}

type envOpt func(*clarify.Deps, *env)

func withConfig(cfg common.ClarificationConfig) envOpt {
	return func(d *clarify.Deps, e *env) {
		e.config.Set(project, common.ProjectConfig{Clarification: &cfg}, nil)
		d.Config = e.config
	}
}

func withoutModels() envOpt {
	return func(d *clarify.Deps, e *env) { d.Models, e.embed = nil, nil }
}

func newEnv(t *testing.T, opts ...envOpt) *env {
	t.Helper()
	fb := bus.NewFakeBus("qa-worker")
	e := &env{
		store: clarify.NewMemStore(), bus: fb, memory: fakes.NewMemory(), tracker: fakes.NewTracker(),
		notifier: fakes.NewNotifier(), config: fakes.NewConfigReader(), embed: &bowEmbedder{}, kicker: &kicker{},
		clock: clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
	}
	e.runs = &publishingRuns{Runs: fakes.NewRuns(), bus: fb}
	e.tracker.OnGetIssue(ticket, common.RawIssue{Summary: "ticket under test"})
	deps := clarify.Deps{
		Store: e.store, Bus: fb, Runs: e.runs, Memory: e.memory, Kicker: e.kicker,
		Tracker: e.tracker, Notifier: e.notifier, Models: e.embed,
	}
	for _, o := range opts {
		o(&deps, e)
	}
	nop := zerolog.Nop()
	eng, err := clarify.New(deps, clarify.Options{Clock: e.clock, Logger: &nop})
	if err != nil {
		t.Fatalf("clarify.New: %v", err)
	}
	e.eng = eng
	run, err := e.runs.Start(ctx, project, common.RunRequest{TicketRef: ticket, Mode: common.RunModeFresh})
	if err != nil {
		t.Fatalf("start run: %v", err)
	}
	e.run = run
	return e
}

// park simulates the runner: the run is awaiting once Request returned ErrAwaiting.
func (e *env) park(t *testing.T) {
	t.Helper()
	if err := e.runs.SetStatus(e.run.ID, common.RunStatusAwaiting); err != nil {
		t.Fatalf("park run: %v", err)
	}
}

func twoQuestions() []common.ClarificationQuestion {
	return []common.ClarificationQuestion{
		{N: 1, Text: "How do I run the service?", Why: "S09 cannot start it without a command", Blocks: []string{"STEP-1"}},
		{N: 2, Text: "Which URL serves the staging environment?", Why: "S09 must reach the system under test"},
	}
}

func mustAwait(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ports.ErrAwaiting) {
		t.Fatalf("error = %v, want ErrAwaiting", err)
	}
}

func qaAnswers(t *testing.T, e *env) []common.MemoryEntry {
	t.Helper()
	got, err := e.memory.View(ctx, project, []common.MemorySection{common.MemorySectionQaAnswers}, 1<<20)
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	return got
}

func comments(t *testing.T, e *env) []common.IssueComment {
	t.Helper()
	cs, err := e.tracker.ListComments(ctx, ticket, time.Time{})
	if err != nil {
		t.Fatalf("ListComments: %v", err)
	}
	return cs
}

// anyRuns accepts a resume of any run, for the conformance suite whose sample
// run is not in the fake store.
type anyRuns struct{ ports.Runs }

func (anyRuns) Resume(_ context.Context, id string, from common.StageID) (common.Run, error) {
	return common.Run{ID: id, FromStage: from, Status: common.RunStatusRunning}, nil
}
