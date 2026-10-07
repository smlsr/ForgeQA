package scout_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/scout"
)

type memStore struct{ runs []scout.Run }

func (s *memStore) SaveRun(_ context.Context, r scout.Run) error {
	s.runs = append(s.runs, r)
	return nil
}

var _ scout.Proposer = ports.Memory(nil)

func newEngine(t *testing.T) (*scout.Engine, *memStore, *bus.FakeBus, *fakes.Memory) {
	t.Helper()
	store, fb, mem := &memStore{}, bus.NewFakeBus("qa-worker"), fakes.NewMemory()
	n := 0
	return &scout.Engine{Store: store, Bus: fb, Proposer: mem, NewID: func() string { n++; return "scout-" + string(rune('0'+n)) }}, store, fb, mem
}

func goRequest(t *testing.T, mode scout.Mode) scout.Request {
	return scout.Request{ProjectID: "p-hos", Mode: mode, Repos: []scout.Repo{fixtureRepo(t, "go-service")}, Config: &common.ScoutConfig{Nightly: true}}
}

func TestScout_EngineOnDemandSavesAndAnnouncesButProposesNothing(t *testing.T) {
	e, store, fb, mem := newEngine(t)
	res, err := e.Run(context.Background(), goRequest(t, scout.ModeOnDemand))
	if err != nil {
		t.Fatal(err)
	}
	if len(store.runs) != 1 || store.runs[0].ID != res.RunID || store.runs[0].ProjectID != "p-hos" || store.runs[0].SCM != common.ScmLocalFs {
		t.Fatalf("saved runs %+v", store.runs)
	}
	events := fb.EventsOfType(bus.TypeScoutFinished)
	if len(events) != 1 {
		t.Fatalf("scout.finished events: %d", len(events))
	}
	if got := events[0].Data["scoutRunId"]; got != res.RunID {
		t.Errorf("event run id %v, want %s", got, res.RunID)
	}
	if got := fmt.Sprint(events[0].Data["proposalCount"]); got != strconv.Itoa(len(res.Report.Proposals)) {
		t.Errorf("event proposalCount %v, want %d", got, len(res.Report.Proposals))
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("an on-demand scout touched memory: %+v", calls)
	}
	if len(res.Proposed) != 0 {
		t.Errorf("on-demand run stored proposed entries: %+v", res.Proposed)
	}
}

func TestScout_EngineNightlyOnlyProposes(t *testing.T) {
	e, store, fb, mem := newEngine(t)
	res, err := e.Run(context.Background(), goRequest(t, scout.ModeNightly))
	if err != nil {
		t.Fatal(err)
	}
	var memoryProposals int
	for _, p := range res.Report.Proposals {
		if p.Kind == "memory" {
			memoryProposals++
		}
	}
	if memoryProposals == 0 || len(res.Proposed) != memoryProposals {
		t.Fatalf("stored %d proposed entries for %d memory proposals", len(res.Proposed), memoryProposals)
	}
	for _, c := range mem.Calls() {
		if c.Method != "Propose" {
			t.Errorf("nightly scout called %s; it may only propose", c.Method)
		}
	}
	for _, entry := range res.Proposed {
		if entry.Status != common.MemoryStatusProposed || entry.Source == nil || entry.Source.Kind != common.MemorySourceKindScout || entry.ProjectID != "p-hos" {
			t.Errorf("entry %+v, want status proposed from source scout", entry)
		}
	}
	active, err := mem.View(context.Background(), "p-hos", nil, 100000)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 0 {
		t.Errorf("a proposed entry is injected: %+v", active)
	}
	if len(store.runs) != 1 || len(fb.EventsOfType(bus.TypeScoutFinished)) != 1 {
		t.Errorf("nightly run must still be saved and announced")
	}
}

func TestScout_EngineNightlyIsIdempotentOverProposedEntries(t *testing.T) {
	e, _, _, mem := newEngine(t)
	first, err := e.Run(context.Background(), goRequest(t, scout.ModeNightly))
	if err != nil {
		t.Fatal(err)
	}
	req := goRequest(t, scout.ModeNightly)
	req.Existing.Memory = first.Proposed
	second, err := e.Run(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range second.Report.Proposals {
		if p.Kind == "memory" {
			t.Errorf("second nightly run proposed %+v again", p)
		}
	}
	if got := len(mem.CallsTo("Propose")); got != len(first.Proposed) {
		t.Errorf("Propose called %d times over two runs, want %d", got, len(first.Proposed))
	}
}

func TestScout_EngineNightlyNeedsTheProjectSetting(t *testing.T) {
	e, store, fb, mem := newEngine(t)
	for _, cfg := range []*common.ScoutConfig{nil, {Nightly: false}} {
		req := goRequest(t, scout.ModeNightly)
		req.Config = cfg
		if _, err := e.Run(context.Background(), req); !errors.Is(err, scout.ErrNightlyDisabled) {
			t.Errorf("config %+v: err %v, want ErrNightlyDisabled", cfg, err)
		}
	}
	if len(store.runs) != 0 || len(fb.Events()) != 0 || len(mem.Calls()) != 0 {
		t.Errorf("a refused nightly run left traces")
	}
}

func TestScout_EngineStoreFailureStopsBeforeAnnouncing(t *testing.T) {
	e, _, fb, mem := newEngine(t)
	e.Store = failingStore{}
	if _, err := e.Run(context.Background(), goRequest(t, scout.ModeNightly)); err == nil {
		t.Fatal("a failed save returned no error")
	}
	if len(fb.Events()) != 0 || len(mem.Calls()) != 0 {
		t.Errorf("nothing may be proposed or announced for a run that was not saved")
	}
}

type failingStore struct{}

func (failingStore) SaveRun(context.Context, scout.Run) error { return errors.New("disk full") }

func TestScout_EngineNeedsAProject(t *testing.T) {
	e, _, _, _ := newEngine(t)
	req := goRequest(t, scout.ModeOnDemand)
	req.ProjectID = ""
	if _, err := e.Run(context.Background(), req); err == nil {
		t.Error("a request without a project id was accepted")
	}
}
