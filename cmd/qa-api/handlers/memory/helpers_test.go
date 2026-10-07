package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	memlib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/scout"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const project = authtest.ProjectHOS

var quiet = zerolog.Nop()

type scmWriter struct{ scm *fakes.Scm }

func (w scmWriter) PutFile(_ context.Context, branch, path string, content []byte, _ string) error {
	w.scm.SetFile(branch, path, content)
	return nil
}

// harness is the memory and scout API behind the real auth middleware and the
// real route table, over the in-memory memory engine and scout store.
type harness struct {
	t       *testing.T
	handler http.Handler
	bus     *bus.FakeBus
	store   *memlib.MemStore
	engine  *memlib.Engine
	config  *fakes.ConfigReader
	scm     *fakes.Scm
	scouts  *MemScoutStore
	applier *MemApplier
	clock   *clock.Fake
	seq     atomic.Int64
}

type harnessOption func(*Config)

func newHarness(t *testing.T, opts ...harnessOption) *harness {
	t.Helper()
	h := &harness{
		t:       t,
		bus:     bus.NewFakeBus("qa-api"),
		store:   memlib.NewMemStore(),
		config:  fakes.NewConfigReader(),
		scm:     fakes.NewScm(),
		scouts:  NewMemScoutStore(),
		applier: NewMemApplier(),
		clock:   clock.NewFake(time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)),
	}
	h.setSync(common.SyncModeStoreOnly)
	engine, err := memlib.New(memlib.Config{
		Store: h.store, Clock: h.clock, Settings: h.config, Bus: h.bus, Scm: h.scm, Writer: scmWriter{h.scm},
		Logger: &quiet, NewID: func() string { return fmt.Sprintf("E%04d", h.seq.Add(1)) },
	})
	if err != nil {
		t.Fatalf("memory engine: %v", err)
	}
	h.engine = engine

	cfg := Config{
		Claims:     auth.ClaimsFrom,
		Project:    auth.ProjectFrom,
		Entries:    NewEntries(engine, h.store, h.clock),
		ScoutStore: h.scouts,
		Applier:    h.applier,
		Bus:        h.bus,
		Clock:      h.clock,
		NewID:      func() string { return fmt.Sprintf("SCOUT%03d", h.seq.Add(1)) },
	}
	for _, o := range opts {
		o(&cfg)
	}
	aud := &auth.MemoryAuditor{}
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, aud))
		g.Use(auth.Require(auth.Routes, aud))
		Mount(g, cfg)
	})
	h.handler = r
	return h
}

func (h *harness) setSync(mode common.SyncMode) {
	h.config.Set(project, common.ProjectConfig{Memory: &common.MemoryConfig{Sync: mode}}, nil)
}

// reply is one recorded response.
type reply struct {
	*httptest.ResponseRecorder
}

func (r reply) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body.Bytes(), v); err != nil {
		t.Fatalf("response is not JSON (%d): %s", r.Code, r.Body.String())
	}
}

func (r reply) errCode(t *testing.T) string {
	t.Helper()
	var e struct {
		Code string `json:"code"`
	}
	r.json(t, &e)
	return e.Code
}

// do sends one request as token in the default project.
func (h *harness) do(method, path, token, body string) reply {
	return h.doIn(method, path, token, project, body)
}

func (h *harness) doIn(method, path, token, projectID, body string) reply {
	h.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	if projectID != "" {
		req.Header.Set(auth.HeaderProject, projectID)
	}
	if body != "" && !strings.HasPrefix(body, "#") {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return reply{rec}
}

// seedEntry writes an entry straight into the store.
func (h *harness) seedEntry(section common.MemorySection, body string, status common.MemoryStatus) common.MemoryEntry {
	h.t.Helper()
	ts := common.NewTimestamp(h.clock.Now())
	conf := 0.5
	if status == common.MemoryStatusActive {
		conf = 1
	}
	en := common.MemoryEntry{
		ID: fmt.Sprintf("S%04d", h.seq.Add(1)), ProjectID: project, Section: section, Body: body, Status: status,
		Confidence: conf, Version: 1, UpdatedAt: &ts, Source: &common.MemorySource{Kind: common.MemorySourceKindScout},
	}
	if err := h.store.Save(context.Background(), en); err != nil {
		h.t.Fatalf("seed entry: %v", err)
	}
	return en
}

// storeReport plays the scout worker: it stores a finished run with report.
func (h *harness) storeReport(id string, rep scout.Report) {
	h.t.Helper()
	raw, err := json.Marshal(rep)
	if err != nil {
		h.t.Fatal(err)
	}
	run, err := h.scouts.Get(context.Background(), project, id)
	if err != nil {
		run = ScoutRun{ID: id, ProjectID: project, RequestedBy: "worker", CreatedAt: h.clock.Now()}
	}
	run.Status, run.Report = ScoutFinished, raw
	if err := h.scouts.Save(context.Background(), run); err != nil {
		h.t.Fatal(err)
	}
}

func memoryProposal(section common.MemorySection, body string) common.ScoutProposal {
	return common.ScoutProposal{Kind: "memory", Section: string(section), Body: body, Confidence: 0.7}
}

func reportOf(proposals ...common.ScoutProposal) scout.Report {
	return scout.Report{ScoutReport: common.ScoutReport{SCM: common.ScmGithub, Proposals: proposals}}
}

func (h *harness) entries(query string) []common.MemoryEntry {
	h.t.Helper()
	r := h.do("GET", "/v1/memory/entries"+query, authtest.TokenT1Viewer, "")
	var page struct {
		Items []common.MemoryEntry `json:"items"`
	}
	if r.Code != http.StatusOK {
		h.t.Fatalf("GET entries%s = %d %s", query, r.Code, r.Body.String())
	}
	r.json(h.t, &page)
	return page.Items
}

func repoFile(t *testing.T, rel string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the repository root")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
	for _, base := range []string{"", "FORGEQA"} {
		raw, err := os.ReadFile(filepath.Join(root, base, rel))
		if err == nil {
			return string(raw)
		}
	}
	t.Fatalf("%s not found at the repository root or under FORGEQA", rel)
	return ""
}
