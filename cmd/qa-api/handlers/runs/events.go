package runs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// HeaderLastEventID is the header an SSE client resends on reconnect.
const HeaderLastEventID = "Last-Event-ID"

// events streams a run: the stage results after Last-Event-ID, then live events
// from the bus until run.finished. The hub subscription is taken before the
// stage results are read, so a stage that completes in between is not lost; a
// live stage.completed that the replay already covered is dropped.
func (h handlers) events(w http.ResponseWriter, r *http.Request) error {
	sc, err := scope(r)
	if err != nil {
		return err
	}
	id := chi.URLParam(r, "id")
	sub := h.cfg.Hub.Subscribe(id)
	defer sub.Close()

	rp, err := h.cfg.Service.Replay(r.Context(), sc, id, lastEventID(r))
	if err != nil {
		return mapErr(err)
	}
	rc := http.NewResponseController(w)
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-cache")
	hd.Set("Connection", "keep-alive")
	hd.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	st := &stream{w: w, rc: rc, last: rp.Total}
	seen := map[string]bool{}
	for _, e := range rp.Events {
		stage, _ := e.Data["stage"].(string)
		seen[stage] = true
		if !st.send(strconv.Itoa(e.ID), bus.TypeStageCompleted, e.Data) {
			return nil
		}
	}
	if lib.Finished(rp.Run.Status) {
		st.send("", bus.TypeRunFinished, map[string]any{
			"runId": id, "projectId": rp.Run.ProjectID, "ticketRef": rp.Run.TicketRef, "pass": rp.Run.Pass, "overall": rp.Overall,
		})
		return nil
	}
	if !st.flush() {
		return nil
	}

	for backlog := true; backlog; {
		select {
		case ev, ok := <-sub.C:
			if !ok {
				return nil
			}
			if replayed(seen, ev) {
				continue
			}
			if done := st.live(ev); done {
				return nil
			}
		default:
			backlog = false
		}
	}

	tick := time.NewTicker(h.cfg.Heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case <-tick.C:
			if !st.comment("heartbeat") {
				return nil
			}
		case ev, ok := <-sub.C:
			if !ok {
				logOverflow(r.Context(), id)
				return nil
			}
			if replayed(seen, ev) {
				continue
			}
			if st.live(ev) {
				return nil
			}
		}
	}
}

// replayed reports whether ev is a stage.completed that the replay already sent.
// It holds for the whole connection, not just the first drain of the hub.
func replayed(seen map[string]bool, ev lib.Live) bool {
	if ev.Type != bus.TypeStageCompleted {
		return false
	}
	stage, _ := ev.Data["stage"].(string)
	return seen[stage]
}

func lastEventID(r *http.Request) int {
	n, err := strconv.Atoi(strings.TrimSpace(r.Header.Get(HeaderLastEventID)))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func logOverflow(ctx context.Context, runID string) {
	l := log.FromCtx(ctx)
	l.Warn().Str("run_id", runID).Msg("run_stream_overflow")
}

// stream writes SSE frames. A write or flush error means the client is gone.
type stream struct {
	w    http.ResponseWriter
	rc   *http.ResponseController
	last int
}

// send writes one event and flushes. An empty id writes no id line.
func (s *stream) send(id, event string, data map[string]any) bool {
	var b bytes.Buffer
	if id != "" {
		fmt.Fprintf(&b, "id: %s\n", id)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}
	fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", event, raw)
	if _, err := s.w.Write(b.Bytes()); err != nil {
		return false
	}
	return s.flush()
}

func (s *stream) comment(text string) bool {
	if _, err := fmt.Fprintf(s.w, ": %s\n\n", text); err != nil {
		return false
	}
	return s.flush()
}

func (s *stream) flush() bool { return s.rc.Flush() == nil }

// live writes a bus event and reports whether the stream is over: the run
// finished or the client is gone. A live stage.completed continues the numbering
// of the replayed ones.
func (s *stream) live(ev lib.Live) (done bool) {
	id := ""
	if ev.Type == bus.TypeStageCompleted {
		s.last++
		id = strconv.Itoa(s.last)
	}
	if !s.send(id, ev.Type, ev.Data) {
		return true
	}
	return ev.Type == bus.TypeRunFinished
}
