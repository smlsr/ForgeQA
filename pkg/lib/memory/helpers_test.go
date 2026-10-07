package memory

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const project = "01PROJ"

var quiet = zerolog.Nop()

type scmWriter struct{ scm *fakes.Scm }

func (w scmWriter) PutFile(_ context.Context, branch, path string, content []byte, _ string) error {
	w.scm.SetFile(branch, path, content)
	return nil
}

type env struct {
	t      *testing.T
	eng    *Engine
	store  *MemStore
	clock  *clock.Fake
	bus    *bus.FakeBus
	config *fakes.ConfigReader
	scm    *fakes.Scm
	seq    atomic.Int64
}

type option func(*Config)

func newEnv(t *testing.T, opts ...option) *env {
	t.Helper()
	e := &env{
		t:      t,
		store:  NewMemStore(),
		clock:  clock.NewFake(time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)),
		bus:    bus.NewFakeBus("qa-worker"),
		config: fakes.NewConfigReader(),
		scm:    fakes.NewScm(),
	}
	e.setMemoryConfig(common.MemoryConfig{})
	cfg := Config{
		Store:    e.store,
		Clock:    e.clock,
		Settings: e.config,
		Bus:      e.bus,
		Scm:      e.scm,
		Writer:   scmWriter{e.scm},
		NewID:    func() string { return fmt.Sprintf("E%04d", e.seq.Add(1)) },
		Logger:   &quiet,
	}
	for _, o := range opts {
		o(&cfg)
	}
	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	e.eng = eng
	return e
}

func (e *env) setMemoryConfig(m common.MemoryConfig) {
	e.config.Set(project, common.ProjectConfig{Memory: &m}, nil)
}

func (e *env) engine(opts ...option) *Engine {
	e.t.Helper()
	cfg := Config{Store: e.store, Clock: e.clock, Settings: e.config, Bus: e.bus, Logger: &quiet, NewID: func() string { return fmt.Sprintf("E%04d", e.seq.Add(1)) }}
	for _, o := range opts {
		o(&cfg)
	}
	eng, err := New(cfg)
	if err != nil {
		e.t.Fatalf("New: %v", err)
	}
	return eng
}

// seed writes an entry straight into the store.
func (e *env) seed(section common.MemorySection, body string, status common.MemoryStatus, confidence float64, uses int) common.MemoryEntry {
	e.t.Helper()
	ts := common.NewTimestamp(e.clock.Now())
	en := common.MemoryEntry{
		ID: fmt.Sprintf("S%04d", e.seq.Add(1)), ProjectID: project, Section: section, Body: body,
		Status: status, Confidence: confidence, UseCount: uses, Version: 1, UpdatedAt: &ts,
		Source: &common.MemorySource{Kind: common.MemorySourceKindHuman, Actor: "alice"},
	}
	if err := e.store.Save(context.Background(), en); err != nil {
		e.t.Fatalf("seed: %v", err)
	}
	return en
}

func (e *env) get(id string) common.MemoryEntry {
	e.t.Helper()
	en, err := e.store.Get(context.Background(), id)
	if err != nil {
		e.t.Fatalf("Get(%s): %v", id, err)
	}
	return en
}

func (e *env) all() []common.MemoryEntry {
	e.t.Helper()
	list, err := e.store.List(context.Background(), project)
	if err != nil {
		e.t.Fatalf("List: %v", err)
	}
	return list
}

func (e *env) bySection(s common.MemorySection) []common.MemoryEntry {
	var out []common.MemoryEntry
	for _, en := range e.all() {
		if en.Section == s {
			out = append(out, en)
		}
	}
	return out
}

func ctx() context.Context { return context.Background() }

func padded(label string, bytes int) string {
	body := label + " "
	for len(body) < bytes {
		body += "abcd "
	}
	return strings.TrimSpace(body)
}

func tokens(entries []common.MemoryEntry) int {
	n := 0
	for _, en := range entries {
		n += EstimateTokens(en.Body)
	}
	return n
}
