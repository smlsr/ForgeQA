package learn_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/learn"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/learn/learntest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	project = "p-hos"
	other   = "p-loom"
)

var ctx = context.Background()

// env is one engine wired to the doubles.
type env struct {
	t        *testing.T
	eng      *learn.Engine
	store    *learntest.Store
	src      *learntest.Source
	models   *learntest.Models
	memory   *recMemory
	skills   *fakes.Skills
	config   *fakes.ConfigReader
	objects  *fakes.ObjectStore
	registry *learntest.Registry
	strats   *learntest.Strategies
	repo     *learntest.Repo
	scm      *fakes.Scm
	bus      *bus.FakeBus
	notifier *fakes.Notifier
	clock    *clock.Fake
}

func newEnv(t *testing.T, opts ...func(*learn.Options)) *env {
	t.Helper()
	e := &env{
		t: t, store: learntest.NewStore(), src: learntest.NewSource(), models: learntest.NewModels(),
		memory: newRecMemory(), skills: fakes.NewSkills(), config: fakes.NewConfigReader(), objects: fakes.NewObjectStore(),
		registry: learntest.NewRegistry(), strats: &learntest.Strategies{}, repo: &learntest.Repo{}, scm: fakes.NewScm(),
		bus: bus.NewFakeBus("qa-worker"), notifier: fakes.NewNotifier(), clock: clock.NewFake(fakes.Epoch),
	}
	e.src.ProjectIDs = []string{project}
	o := learn.Options{Clock: e.clock}
	seq := 0
	o.NewID = func() string { seq++; return fmt.Sprintf("prop-%02d", seq) }
	for _, f := range opts {
		f(&o)
	}
	eng, err := learn.New(learn.Deps{
		Store: e.store, Source: e.src, Models: e.models, Memory: e.memory, Skills: e.skills, Config: e.config,
		Objects: e.objects, Registry: e.registry, Strategies: e.strats, Scm: e.scm, Repo: e.repo, Bus: e.bus, Notifier: e.notifier,
	}, o)
	if err != nil {
		t.Fatalf("learn.New: %v", err)
	}
	e.eng = eng
	return e
}

func run(id string) common.Run {
	return common.Run{ID: id, ProjectID: project, TicketRef: "FQA-1", Pass: 1}
}

func (e *env) proposals(kind learn.Kind) []learn.Proposal {
	e.t.Helper()
	all, err := e.store.List(ctx, project)
	if err != nil {
		e.t.Fatalf("list: %v", err)
	}
	var out []learn.Proposal
	for _, p := range all {
		if kind == "" || p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

func (e *env) only(kind learn.Kind) learn.Proposal {
	e.t.Helper()
	ps := e.proposals(kind)
	if len(ps) != 1 {
		e.t.Fatalf("want exactly one %s proposal, got %d: %+v", kind, len(ps), ps)
	}
	return ps[0]
}

// recMemory records what the learner proposes and confirms.
type recMemory struct {
	*fakes.Memory
	mu        sync.Mutex
	proposed  []common.MemoryEntry
	confirmed map[string]string
}

func newRecMemory() *recMemory {
	return &recMemory{Memory: fakes.NewMemory(), confirmed: map[string]string{}}
}

func (m *recMemory) Propose(c context.Context, en common.MemoryEntry) (common.MemoryEntry, error) {
	out, err := m.Memory.Propose(c, en)
	if err == nil {
		m.mu.Lock()
		m.proposed = append(m.proposed, out)
		m.mu.Unlock()
	}
	return out, err
}

func (m *recMemory) Confirm(c context.Context, id, actor string) (common.MemoryEntry, error) {
	out, err := m.Memory.Confirm(c, id, actor)
	if err == nil {
		m.mu.Lock()
		m.confirmed[id] = actor
		m.mu.Unlock()
	}
	return out, err
}

// entries returns the entries proposed in a section.
func (m *recMemory) entries(section common.MemorySection) []common.MemoryEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []common.MemoryEntry
	for _, en := range m.proposed {
		if en.Section == section {
			out = append(out, en)
		}
	}
	return out
}

func (m *recMemory) confirmedBy(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.confirmed[id]
}

func readZip(t *testing.T, e *env, key string) map[string]string {
	t.Helper()
	rc, _, err := e.objects.Get(ctx, key)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	defer rc.Close()
	raw, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		r.Close()
		out[f.Name] = string(b)
	}
	return out
}

func published(e *env, typ string) int { return len(e.bus.EventsOfType(typ)) }

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func strategiesGap(caseID string) strategies.Gap {
	return strategies.Gap{ProjectID: project, CaseID: caseID, ACIDs: []string{"AC-1"}, Kind: common.TestKindPerf, Reasons: []string{"gap: no skill fits perf case " + caseID}}
}
