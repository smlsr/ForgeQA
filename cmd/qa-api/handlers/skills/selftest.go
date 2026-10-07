package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Names of the server-sent events of a self-test stream.
const (
	EventStarted   = "started"
	EventCompleted = "completed"
)

const keepAliveEvery = 15 * time.Second

// storeTimeout bounds the write of the final self-test row, which must not
// share the run's deadline.
const storeTimeout = 30 * time.Second

// SelfTestEvent is one message of the self-test stream.
type SelfTestEvent struct {
	// Name is started or completed.
	Name string `json:"-"`
	// Test is the row after the change.
	Test SelfTest `json:"test"`
}

type hub struct {
	mu   sync.Mutex
	subs map[string]map[chan SelfTestEvent]struct{}
}

func newHub() *hub { return &hub{subs: map[string]map[chan SelfTestEvent]struct{}{}} }

func hubKey(projectID, key string) string { return projectID + "\x00" + key }

func (h *hub) subscribe(projectID, key string) (<-chan SelfTestEvent, func()) {
	ch := make(chan SelfTestEvent, 8)
	k := hubKey(projectID, key)
	h.mu.Lock()
	if h.subs[k] == nil {
		h.subs[k] = map[chan SelfTestEvent]struct{}{}
	}
	h.subs[k][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[k], ch)
		if len(h.subs[k]) == 0 {
			delete(h.subs, k)
		}
		h.mu.Unlock()
	}
}

// publish never blocks: a subscriber that does not keep up loses started, and
// completed is recoverable from the stored row.
func (h *hub) publish(projectID, key string, ev SelfTestEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[hubKey(projectID, key)] {
		select {
		case ch <- ev:
		default:
		}
	}
}

// startSelfTest answers POST /v1/skills/{skillKey}/selftest with 202. The run
// happens in the sandbox through the skills runtime; its result is stored in
// qa_skill_selftests and announced on the SSE stream.
func (s *Service) startSelfTest(w http.ResponseWriter, r *http.Request) error {
	projectID, err := s.project(r)
	if err != nil {
		return err
	}
	row, err := s.resolveRow(r, chi.URLParam(r, "skillKey"), "")
	if err != nil {
		return err
	}
	if row.Manifest.SelfTest == nil {
		return httpx.Unprocessable("skill " + row.Key + " declares no selfTest")
	}
	t := SelfTest{ID: s.newID(), ProjectID: projectID, SkillKey: row.Key, Version: row.Version, Status: SelfTestRunning, CreatedAt: s.now()}
	if err := s.Store.InsertSelfTest(r.Context(), t); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), selfTestTimeout)
	s.hub.publish(projectID, row.Key, SelfTestEvent{Name: EventStarted, Test: t})
	s.spawn(func() {
		defer cancel()
		s.runSelfTest(ctx, t, row.Manifest)
	})
	return httpx.WriteJSON(w, http.StatusAccepted, t)
}

func (s *Service) runSelfTest(ctx context.Context, t SelfTest, m common.SkillManifest) {
	t = s.execSelfTest(ctx, t, m)
	// The run context may have hit its deadline; the terminal row must still be
	// stored or the poll endpoint reports running forever.
	storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	if err := s.Store.UpdateSelfTest(storeCtx, t); err != nil {
		l := log.FromCtx(storeCtx)
		l.Error().Err(err).Str("skill_key", t.SkillKey).Msg("skill_selftest_store_failed")
	}
	s.hub.publish(t.ProjectID, t.SkillKey, SelfTestEvent{Name: EventCompleted, Test: t})
}

// execSelfTest runs the self-test and maps the suite result to a row. A panic
// in the runtime is an error row, never a crashed process.
func (s *Service) execSelfTest(ctx context.Context, t SelfTest, m common.SkillManifest) (out SelfTest) {
	defer func() {
		if rec := recover(); rec != nil {
			t.Status, t.Error, t.Output = SelfTestError, "self-test crashed", nil
			l := log.FromCtx(ctx)
			l.Error().Interface("panic", rec).Str("skill_key", t.SkillKey).Msg("skill_selftest_panicked")
			out = t
		}
	}()
	res, err := s.Runtime.SelfTest(ctx, m)
	if err != nil {
		t.Status, t.Error = SelfTestError, "self-test could not run"
		l := log.FromCtx(ctx)
		l.Error().Err(err).Str("skill_key", t.SkillKey).Msg("skill_selftest_failed")
		return t
	}
	t.Output = &res
	switch {
	case res.Status != common.TestStatusPass && res.Status != common.TestStatusFail:
		t.Status = SelfTestError
	case string(res.Status) == m.SelfTest.Expect || (m.SelfTest.Expect == "" && res.Status == common.TestStatusPass):
		t.Status = SelfTestOK
	default:
		t.Status = SelfTestFailed
	}
	return t
}

// latestSelfTest answers GET /v1/skills/{skillKey}/selftest with the newest
// row of the project, for clients that poll instead of streaming.
func (s *Service) latestSelfTest(w http.ResponseWriter, r *http.Request) error {
	projectID, err := s.project(r)
	if err != nil {
		return err
	}
	t, err := s.Store.LatestSelfTest(r.Context(), projectID, chi.URLParam(r, "skillKey"))
	if err != nil {
		return httpx.NotFound("no self-test has run for this skill")
	}
	return httpx.WriteJSON(w, http.StatusOK, t)
}

// selfTestEvents answers GET /v1/skills/{skillKey}/selftest/events as a
// text/event-stream. It sends started and completed events for the project's
// runs of the skill and ends after completed. When the newest run already
// finished, it sends that completed event at once.
func (s *Service) selfTestEvents(w http.ResponseWriter, r *http.Request) error {
	projectID, err := s.project(r)
	if err != nil {
		return err
	}
	key := chi.URLParam(r, "skillKey")
	if _, err := s.resolveRow(r, key, ""); err != nil {
		return err
	}
	ch, cancel := s.hub.subscribe(projectID, key)
	defer cancel()

	latestRow, err := s.Store.LatestSelfTest(r.Context(), projectID, key)
	if err != nil {
		latestRow = SelfTest{}
	}
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if latestRow.ID != "" && latestRow.Status != SelfTestRunning {
		return writeEvent(w, rc, SelfTestEvent{Name: EventCompleted, Test: latestRow})
	}
	if err := rc.Flush(); err != nil {
		return nil
	}

	tick := time.NewTicker(keepAliveEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case ev := <-ch:
			if err := writeEvent(w, rc, ev); err != nil || ev.Name == EventCompleted {
				return nil
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil || rc.Flush() != nil {
				return nil
			}
		}
	}
}

func writeEvent(w http.ResponseWriter, rc *http.ResponseController, ev SelfTestEvent) error {
	payload, err := json.Marshal(ev.Test)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Name, payload); err != nil {
		return err
	}
	return rc.Flush()
}
