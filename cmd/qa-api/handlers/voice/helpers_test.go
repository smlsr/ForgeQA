package voice

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
)

const (
	testProject = "p-hos"
	packRoot    = "../../../../FORGEQA/"
	seedPath    = packRoot + "examples/.forge/qa/voice.yaml"
	examplePath = packRoot + "examples/.forge/qa/voice/scenarios/translation-refund-es-en.json"
)

// recordingApprovals keeps what Request was called with, which the fake inbox
// does not keep (it holds no payload).
type recordingApprovals struct {
	ports.Approvals
	mu   sync.Mutex
	reqs []common.ApprovalRequest
}

func (r *recordingApprovals) Request(ctx context.Context, req common.ApprovalRequest) (common.Approval, error) {
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	r.mu.Unlock()
	return r.Approvals.Request(ctx, req)
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// env is a voice router on fake engines, as qa-api mounts it.
type env struct {
	t         *testing.T
	h         http.Handler
	gate      *Gate
	clock     *clock
	skills    *fakes.Skills
	runs      *fakes.Runs
	approvals *recordingApprovals
	objects   *fakes.ObjectStore
	store     *MemStore
	cfg       Config
}

func newEnv(t *testing.T, edit ...func(*Config)) *env {
	t.Helper()
	e := &env{
		t: t, clock: &clock{t: fakes.Epoch}, skills: fakes.NewSkills(), runs: fakes.NewRuns(),
		approvals: &recordingApprovals{Approvals: fakes.NewApprovals()}, objects: fakes.NewObjectStore(), store: NewMemStore(),
	}
	e.cfg = Config{
		Claims: auth.ClaimsFrom, Store: e.store, Skills: e.skills, Runs: e.runs, Approvals: e.approvals,
		Synthesizer: fakes.NewSynthesizer(), Mixer: fakes.NewMixer(), Compiler: compile.NewCompiler(), Objects: e.objects,
		SeedFile: seedPath, Now: e.clock.now,
	}
	for _, f := range edit {
		f(&e.cfg)
	}
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := auth.WithClaims(req.Context(), common.Claims{TenantID: "t1", Subject: "u-qa", Roles: []common.Role{common.RoleQa}})
			if p := req.Header.Get(auth.HeaderProject); p != "" {
				ctx = auth.WithProject(ctx, p)
			}
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})
	e.gate = Mount(r, e.cfg)
	e.h = r
	return e
}

func (e *env) enable() {
	e.t.Helper()
	e.skills.Enable(testProject, common.SkillManifest{Key: SkillKey})
	e.skillChanged(testProject, SkillKey)
}

func (e *env) skillChanged(project, skill string) {
	e.t.Helper()
	ev := skillEvent(project, skill)
	if err := e.gate.HandleSkillChanged(context.Background(), ev); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) do(method, path, body string, hdr ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(auth.HeaderProject, testProject)
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) want(rec *httptest.ResponseRecorder, status int) {
	e.t.Helper()
	if rec.Code != status {
		e.t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return v
}

type errBody struct {
	Code    string     `json:"code"`
	Message string     `json:"message"`
	Lint    []lintItem `json:"lint"`
	Issues  []struct {
		Path    string `json:"path"`
		Message string `json:"message"`
	} `json:"issues"`
}

func codeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	return decode[errBody](t, rec).Code
}

type list[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

// exampleBody is the example scenario of the spec pack in the shape of
// schemas/voice-scenario.json. The pack file predates the schema: it names
// personas A and B, writes expectations per turn and has no route.
func exampleBody(t *testing.T, route string) string {
	t.Helper()
	raw, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	var ex struct {
		ID       string   `json:"id"`
		ACIDs    []string `json:"acIds"`
		Personas map[string]struct {
			Role string `json:"role"`
			Lang string `json:"lang"`
		} `json:"personas"`
		Turns []struct {
			Party string `json:"party"`
			Lang  string `json:"lang"`
			Text  string `json:"text"`
			GapMs int    `json:"gapMs"`
		} `json:"turns"`
	}
	if err := json.Unmarshal(raw, &ex); err != nil {
		t.Fatal(err)
	}
	role := func(persona string) string {
		if ex.Personas[persona].Role == "customer" {
			return "caller"
		}
		return "agent"
	}
	turns := make([]common.VoiceTurn, 0, len(ex.Turns))
	for _, tn := range ex.Turns {
		turns = append(turns, common.VoiceTurn{Party: role(tn.Party), Lang: tn.Lang, Text: tn.Text, GapMs: tn.GapMs})
	}
	body, err := json.Marshal(common.VoiceScenario{
		Name: ex.ID, ACIDs: ex.ACIDs, Route: route, Turns: turns,
		Languages: &common.VoiceLanguages{Caller: ex.Personas["A"].Lang, Agent: ex.Personas["B"].Lang},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// statsNotEqualBody is a scenario whose one expectation uses != on a numeric
// STATS counter. Validation lets it through because expected is a string, and
// the twoway linter rejects it.
const statsNotEqualBody = `{
  "name": "errors-not-zero", "route": "12345-deepl", "acIds": ["AC-1"],
  "turns": [{"party":"caller","lang":"en-US","text":"I want a refund."},{"party":"agent","lang":"en-US","text":"Done."}],
  "expectations": [{"source":"STATS","location":"errors","op":"!=","expected":"0","acId":"AC-1"}]
}`

const containsBody = `{
  "name": "refund-said", "route": "12345-deepl", "acIds": ["AC-1"],
  "turns": [{"party":"caller","lang":"en-US","text":"I want a refund."},{"party":"agent","lang":"en-US","text":"Refund issued."}],
  "expectations": [{"source":"TRANSCRIPT","location":"elements[].text","op":"ContainsI","expected":"refund","acId":"AC-1"}]
}`

func skillEvent(project, skill string) bus.CloudEvent {
	return bus.CloudEvent{Type: bus.TypeSkillChanged, Data: map[string]any{"projectId": project, "skillKey": skill, "action": "enabled"}}
}

func (e *env) putScenario(s Scenario) {
	e.t.Helper()
	if err := e.store.CreateScenario(context.Background(), s); err != nil {
		e.t.Fatal(err)
	}
}

func (m *MemStore) routeCount(projectID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.routes[projectID])
}
