package steps_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/steps"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const (
	tokQA       = authtest.TokenT1QA
	tokApprover = authtest.TokenT1Approver
	tokViewer   = authtest.TokenT1Viewer
	tokOther    = authtest.TokenT2QA
	project     = authtest.ProjectHOS
	ticket      = "FQA-101"
	runID       = "run-1"
)

// gate is the phase C lock the steps API opens. phasesRun stands in for
// POST /v1/phases/run, which belongs to another ticket.
type gate struct {
	mu       sync.Mutex
	unlocked map[string]bool
	calls    int
}

func (g *gate) UnlockPhaseC(_ context.Context, _, ticketRef string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	g.unlocked[ticketRef] = true
	return nil
}

func (g *gate) phasesRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TicketRef string `json:"ticketRef"`
		Phase     string `json:"phase"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	g.mu.Lock()
	ok := g.unlocked[body.TicketRef]
	g.mu.Unlock()
	if body.Phase == "C" && !ok {
		httpx.WriteError(w, http.StatusConflict, "phase_locked", "accept the steps first")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

type ticketless map[string]bool

func (t ticketless) Ticketless(_ context.Context, _, ref string) (bool, error) { return t[ref], nil }

type env struct {
	t       *testing.T
	h       http.Handler
	api     *steps.API
	store   *steps.MemStore
	bus     *bus.FakeBus
	runs    *fakes.Runs
	config  *fakes.ConfigReader
	bundle  *fakes.BundleWriter
	gate    *gate
	tickets ticketless
	now     time.Time
	// ids of the seeded first revision and its steps.
	rev1  string
	stepA string
	stepB string
	stepC string
}

func newEnv(t *testing.T, mutate ...func(*steps.Config)) *env {
	t.Helper()
	e := &env{
		t: t, store: steps.NewMemStore(), bus: bus.NewFakeBus("qa-api"), runs: fakes.NewRuns(), config: fakes.NewConfigReader(),
		bundle: fakes.NewBundleWriter(), gate: &gate{unlocked: map[string]bool{}}, tickets: ticketless{},
		now:  time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC),
		rev1: "rev-1", stepA: "st_A", stepB: "st_B", stepC: "st_C",
	}
	e.config.Set(project, common.ProjectConfig{}, nil)
	cfg := steps.Config{
		Store: e.store, Steps: fakes.NewSteps(), Publisher: e.bus, Runs: steps.StartWithRuns(e.runs), Config: e.config,
		Tickets: e.tickets, Bundle: e.bundle, Phases: e.gate, Now: func() time.Time { return e.now },
	}
	for _, m := range mutate {
		m(&cfg)
	}
	rules := append(auth.Rules{}, auth.Routes...)
	rules = append(rules, auth.RouteRule{Method: "POST", Pattern: "/v1/phases/run", Roles: auth.RolesRun, Project: true})
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), rules, nil))
		g.Use(auth.Require(rules, nil))
		e.api = steps.Mount(g, cfg)
		g.Post("/v1/phases/run", e.gate.phasesRun)
	})
	e.h = r
	if e.api != nil {
		if err := e.bus.Subscribe("qa-api", bus.TypeStepsRevised, e.api.HandleStepsRevised); err != nil {
			t.Fatal(err)
		}
	}
	e.seed(ticket, runID)
	return e
}

func step(id, ac string, order int, action, expected string) common.Step {
	return common.Step{ID: id, ACID: ac, Order: order, Action: action, Expected: expected, Kind: common.StepKindManual}
}

// seed stores revision 1 of ref, in review, with three steps of AC-1 and AC-2.
func (e *env) seed(ref, run string) {
	set := common.TestStepSet{
		ID: e.rev1 + "-" + ref, RunID: run, TicketRef: ref, Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi,
		Steps: []common.Step{
			step(e.stepA, "AC-1", 1, "Open the refund form", "The form shows the order total"),
			step(e.stepB, "AC-2", 2, "Refund more than the total", "The form rejects the amount"),
			step(e.stepC, "AC-2", 3, "Refund the exact total", "The refund is accepted"),
		},
	}
	e.store.Seed(steps.Revision{Set: set, ProjectID: project, Author: "ai", CreatedAt: e.now.Add(-time.Hour)})
}

func (e *env) id(ref string) string { return e.rev1 + "-" + ref }

func (e *env) do(method, path, token, body string, headers ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(auth.HeaderProject, project)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func decode(t testing.TB, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("response is not JSON (%d): %s", rec.Code, rec.Body.String())
	}
}

func wantStatus(t testing.TB, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
}

func wantCode(t testing.TB, rec *httptest.ResponseRecorder, status int, code string) string {
	t.Helper()
	wantStatus(t, rec, status)
	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	decode(t, rec, &body)
	if body.Code != code {
		t.Fatalf("code %q, want %q: %s", body.Code, code, rec.Body.String())
	}
	return body.Message
}

type change struct {
	StepID string `json:"stepId"`
	Change string `json:"change"`
}

type comment struct {
	ID                 string  `json:"id"`
	StepSetID          string  `json:"stepSetId"`
	StepID             *string `json:"stepId"`
	Author             string  `json:"author"`
	Body               string  `json:"body"`
	ResolvedByRevision *int    `json:"resolvedByRevision"`
}

type view struct {
	ID        string `json:"id"`
	TicketRef string `json:"ticketRef"`
	RunID     string `json:"runId"`
	Revision  int    `json:"revision"`
	Status    string `json:"status"`
	Source    string `json:"source"`
	Author    string `json:"author"`
	StepCount int    `json:"stepCount"`
	Steps     []struct {
		ID       string `json:"id"`
		Order    int    `json:"order"`
		Expected string `json:"expected"`
	} `json:"steps"`
	Notes string `json:"notes"`
	Diff  struct {
		PreviousRevision *int     `json:"previousRevision"`
		PreviousID       *string  `json:"previousId"`
		Changes          []change `json:"changes"`
	} `json:"diff"`
	Comments        []comment `json:"comments"`
	RejectionReason string    `json:"rejectionReason"`
	AcceptedBy      string    `json:"acceptedBy"`
}

func (e *env) view(token, id string) view {
	e.t.Helper()
	rec := e.do("GET", "/v1/steps/"+id, token, "")
	wantStatus(e.t, rec, http.StatusOK)
	var v view
	decode(e.t, rec, &v)
	return v
}

// editBody is a PUT body that changes the expected text of step st_B.
const editBody = `{"steps":[
 {"id":"st_A","acId":"AC-1","order":1,"action":"Open the refund form","expected":"The form shows the order total","kind":"manual"},
 {"id":"st_B","acId":"AC-2","order":2,"action":"Refund more than the total","expected":"The form rejects the amount with a message","kind":"manual"},
 {"id":"st_C","acId":"AC-2","order":3,"action":"Refund the exact total","expected":"The refund is accepted","kind":"manual"}]}`

func (e *env) eventData(typ string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, ev := range e.bus.EventsOfType(typ) {
		var d map[string]any
		if err := ev.DecodeData(&d); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}
