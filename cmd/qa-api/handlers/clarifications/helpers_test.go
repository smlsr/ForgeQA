package clarifications_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	api "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/clarifications"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const ticketRef = "FQA-1"

// rig is the clarification routes mounted behind the real auth chain and the
// live route table, over the in-memory store and the fakes of the ports.
type rig struct {
	h      http.Handler
	svc    *api.Service
	store  *api.MemStore
	bus    *bus.FakeBus
	memory *fakes.Memory
	runs   *fakes.Runs
	mode   common.ClarificationMode
}

func newRig(t *testing.T) *rig {
	t.Helper()
	g := &rig{
		store: api.NewMemStore(), bus: bus.NewFakeBus("qa-api"), memory: fakes.NewMemory(), runs: fakes.NewRuns(),
		mode: common.ClarificationModeAsk,
	}
	g.svc = &api.Service{
		Store: g.store, Memory: g.memory, Runs: g.runs, Bus: g.bus,
		Clock: clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
		Mode:  func(context.Context, string) common.ClarificationMode { return g.mode },
	}
	audit := &auth.MemoryAuditor{}
	r := chi.NewRouter()
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(authtest.Unpacker(t)))
		v.Use(auth.Project(authtest.Directory(t), auth.Routes, audit))
		v.Use(auth.Require(auth.Routes, audit))
		api.Mount(v, g.svc)
	})
	g.h = r
	return g
}

// run starts a run of ticket in project and parks it as awaiting.
func (g *rig) run(t *testing.T, project, ticket string, status common.RunStatus) common.Run {
	t.Helper()
	run, err := g.runs.Start(context.Background(), project, common.RunRequest{TicketRef: ticket})
	if err != nil {
		t.Fatalf("start run: %v", err)
	}
	if err := g.runs.SetStatus(run.ID, status); err != nil {
		t.Fatal(err)
	}
	run.Status = status
	return run
}

func blocking(n int, text string, steps ...string) common.ClarificationQuestion {
	return common.ClarificationQuestion{N: n, Text: text, Blocks: steps}
}

// open stores a clarification for run asked at S06.
func (g *rig) open(t *testing.T, run common.Run, qs ...common.ClarificationQuestion) api.Record {
	t.Helper()
	rec, err := g.svc.Open(context.Background(), run, common.StageS06, qs, nil)
	if err != nil {
		t.Fatalf("open clarification: %v", err)
	}
	return rec
}

// twoBlocking is the clarification of AC-1: questions 1 and 2 block steps.
func (g *rig) twoBlocking(t *testing.T) (common.Run, api.Record) {
	t.Helper()
	run := g.run(t, authtest.ProjectHOS, ticketRef, common.RunStatusAwaiting)
	return run, g.open(t, run,
		blocking(1, "How do I run the service?", "step-1"),
		blocking(2, "How do I run the integration tests?", "step-2"))
}

type reqOpt func(*http.Request)

func as(token string) reqOpt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func project(id string) reqOpt {
	return func(r *http.Request) { r.Header.Set(auth.HeaderProject, id) }
}

func (g *rig) do(method, target, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	return rec
}

func (g *rig) qaGet(target string) *httptest.ResponseRecorder {
	return g.do(http.MethodGet, target, "", as(authtest.TokenT1QA), project(authtest.ProjectHOS))
}

func (g *rig) qaAnswer(id, body string) *httptest.ResponseRecorder {
	return g.do(http.MethodPost, "/v1/clarifications/"+id+"/answers", body, as(authtest.TokenT1QA), project(authtest.ProjectHOS))
}

func (g *rig) adminAssume(id, body string) *httptest.ResponseRecorder {
	return g.do(http.MethodPost, "/v1/clarifications/"+id+"/assume", body, as(authtest.TokenT1Admin), project(authtest.ProjectHOS))
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	body := decode[map[string]string](t, rec, status)
	if body["code"] != code || body["message"] == "" || len(body) != 2 {
		t.Fatalf("error body = %v, want code %q and a message", body, code)
	}
}

type page struct {
	Items      []api.Item `json:"items"`
	NextCursor *string    `json:"nextCursor"`
}

func ids(items []api.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

// answers returns the active qa_answers entries of p-hos.
func (g *rig) answers(t *testing.T) []common.MemoryEntry {
	t.Helper()
	got, err := g.memory.View(context.Background(), authtest.ProjectHOS, []common.MemorySection{common.MemorySectionQaAnswers}, 100000)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (g *rig) runStatus(t *testing.T, run common.Run) common.RunStatus {
	t.Helper()
	history, err := g.runs.History(context.Background(), run.ProjectID, run.TicketRef)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range history {
		if r.ID == run.ID {
			return r.Status
		}
	}
	t.Fatalf("run %s not found", run.ID)
	return ""
}
