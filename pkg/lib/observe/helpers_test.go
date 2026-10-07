package observe_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/observe"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

var testRun = common.Run{ID: "01RUNOBSERVE000000000000000", ProjectID: "p-hos", TicketRef: "LOG-1", Pass: 1}

type env struct {
	t     *testing.T
	clk   *clock.Fake
	ev    *fakes.Evidence
	store *observe.MemoryStore
	ctx   context.Context
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return &env{
		t:     t,
		clk:   clock.NewFake(fakes.Epoch),
		ev:    fakes.NewEvidence(),
		store: &observe.MemoryStore{},
		ctx:   observe.WithRun(context.Background(), testRun),
	}
}

func (e *env) verifier(opts observe.Options, adapters ...observe.ObservationAdapter) *observe.Verifier {
	e.t.Helper()
	opts.Adapters = adapters
	if opts.Clock == nil {
		opts.Clock = e.clk
	}
	if opts.Evidence == nil {
		opts.Evidence = e.ev
	}
	if opts.Store == nil {
		opts.Store = e.store
	}
	v, err := observe.New(opts)
	if err != nil {
		e.t.Fatalf("New: %v", err)
	}
	return v
}

func (e *env) verifyOne(v *observe.Verifier, a observe.Assertion) observe.Observation {
	e.t.Helper()
	obs, err := v.Verify(e.ctx, []observe.Assertion{a})
	if err != nil {
		e.t.Fatalf("Verify: %v", err)
	}
	if len(obs) != 1 {
		e.t.Fatalf("Verify returned %d observations", len(obs))
	}
	return obs[0]
}

func (e *env) excerpt(o observe.Observation) string {
	e.t.Helper()
	if o.Excerpt.Key == "" {
		e.t.Fatalf("observation has no excerpt (hint %q, detail %q)", o.Hint, o.Detail)
	}
	rc, err := e.ev.Open(e.ctx, o.Excerpt)
	if err != nil {
		e.t.Fatalf("open excerpt: %v", err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		e.t.Fatalf("read excerpt: %v", err)
	}
	return string(b)
}

// scripted is an adapter whose answers a test controls.
type scripted struct {
	source observe.Source
	mu     sync.Mutex
	fn     func(call int, req observe.Request) (observe.Result, error)
	reqs   []observe.Request
}

func (s *scripted) Source() observe.Source { return s.source }

func (s *scripted) Fetch(_ context.Context, req observe.Request) (observe.Result, error) {
	s.mu.Lock()
	s.reqs = append(s.reqs, req)
	n := len(s.reqs)
	s.mu.Unlock()
	return s.fn(n, req)
}

func (s *scripted) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reqs)
}

func present() observe.Expect { return observe.Expect{Present: true} }

func line(text string) observe.LogLine {
	f, t := observe.ParseLine(text)
	return observe.LogLine{Time: t, Text: text, Fields: f}
}

func jsonServer(t *testing.T, h func(r *http.Request) (int, any)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code, body := h(r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func at(sec int) time.Time { return fakes.Epoch.Add(time.Duration(sec) * time.Second) }

const fakeEpochSec = 1767225600
