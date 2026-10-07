//go:build integration

package runs_test

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	runsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/runs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs/runstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	tokQA       = authtest.TokenT1QA
	tokAdmin    = authtest.TokenT1Admin
	tokViewer   = authtest.TokenT1Viewer
	tokLoom     = authtest.TokenT1Loom
	tokOther    = authtest.TokenT2QA
	project     = authtest.ProjectHOS
	ticket      = "HOS-1"
	heartbeat   = 40 * time.Millisecond
	frameWindow = 3 * time.Second
)

type rig struct {
	t     *testing.T
	env   *dbtest.Env
	bus   *bus.FakeBus
	hub   *runs.Hub
	svc   *runs.Service
	clock *clock.Fake
	srv   *httptest.Server
}

func newRig(t *testing.T) *rig {
	t.Helper()
	env := dbtest.New(t)
	fb := bus.NewFakeBus("qa-api")
	hub := runs.NewHub()
	if err := hub.Bind(func(eventType string, fn bus.Handler) error { return fb.Subscribe("qa-api", eventType, fn) }); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(runstest.Epoch.Add(time.Hour))
	svc, err := runs.New(runs.Config{DB: env.DB, Bus: fb, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	runstest.Ticket(t, env, project, ticket)

	router := chi.NewRouter()
	router.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		g.Use(auth.Require(auth.Routes, nil))
		g.Use(auth.Idempotency(&auth.MemoryIdempotencyStore{}))
		runsapi.Mount(g, runsapi.Config{Service: svc, Hub: hub, Heartbeat: heartbeat})
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return &rig{t: t, env: env, bus: fb, hub: hub, svc: svc, clock: clk, srv: srv}
}

type reply struct {
	Status int
	Header http.Header
	Body   []byte
}

func (r reply) json(t testing.TB, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("response is not JSON (%d): %s", r.Status, r.Body)
	}
}

func (r reply) obj(t testing.TB) map[string]any {
	t.Helper()
	var m map[string]any
	r.json(t, &m)
	return m
}

// do sends one request. headers are name, value pairs.
func (r *rig) do(method, path, token, projectID, body string, headers ...string) reply {
	r.t.Helper()
	resp := r.send(method, path, token, projectID, body, headers...)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		r.t.Fatal(err)
	}
	return reply{Status: resp.StatusCode, Header: resp.Header, Body: raw}
}

func (r *rig) send(method, path, token, projectID, body string, headers ...string) *http.Response {
	r.t.Helper()
	req, err := http.NewRequest(method, r.srv.URL+path, strings.NewReader(body))
	if err != nil {
		r.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if projectID != "" {
		req.Header.Set(auth.HeaderProject, projectID)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := r.srv.Client().Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	return resp
}

func (r *rig) start(body string) reply {
	r.t.Helper()
	return r.do(http.MethodPost, "/v1/runs", tokQA, project, body)
}

func (r *rig) mustStart(ref string) map[string]any {
	r.t.Helper()
	rep := r.start(`{"ticketRef":"` + ref + `","trigger":"manual","mode":"fresh"}`)
	if rep.Status != http.StatusAccepted {
		r.t.Fatalf("start %s: %d %s", ref, rep.Status, rep.Body)
	}
	return rep.obj(r.t)
}

func repoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func fixture(t testing.TB, name string, v any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "fixtures", "data", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// frame is one SSE frame: a data event, or a comment such as a heartbeat.
type frame struct {
	ID, Event, Data, Comment string
}

// frames parses an SSE body into a channel that closes at EOF.
func frames(body io.Reader) <-chan frame {
	out := make(chan frame, 64)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(body)
		var cur frame
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if cur != (frame{}) {
					out <- cur
				}
				cur = frame{}
			case strings.HasPrefix(line, ":"):
				cur.Comment = strings.TrimSpace(strings.TrimPrefix(line, ":"))
			case strings.HasPrefix(line, "id: "):
				cur.ID = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "event: "):
				cur.Event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				cur.Data = strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	return out
}

// next returns the next frame, or ok=false when the stream ended.
func next(t testing.TB, ch <-chan frame) (frame, bool) {
	t.Helper()
	select {
	case f, ok := <-ch:
		return f, ok
	case <-time.After(frameWindow):
		t.Fatal("no SSE frame within the window")
	}
	return frame{}, false
}

// nextData skips heartbeats and returns the next data frame.
func nextData(t testing.TB, ch <-chan frame) frame {
	t.Helper()
	for {
		f, ok := next(t, ch)
		if !ok {
			t.Fatal("stream ended before the expected frame")
		}
		if f.Comment == "" {
			return f
		}
	}
}

func authBearerProject(t testing.TB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return auth.Bearer(authtest.Unpacker(t))(auth.Project(authtest.Directory(t), auth.Routes, nil)(auth.Require(auth.Routes, nil)(next)))
	}
}

// serve calls h in process as the QA token in project p-hos.
func serve(h http.Handler, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tokQA)
	req.Header.Set(auth.HeaderProject, project)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func waitFor(t testing.TB, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(frameWindow)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
