//go:build integration

package runs_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	runsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/runs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs/runstest"
)

func TestRuns_AC1_postRunsReturns202TakesTheLockQueuesAndPublishes(t *testing.T) {
	r := newRig(t)
	rep := r.start(`{"ticketRef":"HOS-1","trigger":"manual","mode":"fresh"}`)
	if rep.Status != http.StatusAccepted {
		t.Fatalf("status %d: %s", rep.Status, rep.Body)
	}
	run := rep.obj(t)
	id, _ := run["id"].(string)
	if id == "" || run["pass"] != float64(1) || run["status"] != "queued" || run["projectId"] != project || run["ticketRef"] != ticket {
		t.Fatalf("run = %v", run)
	}
	if loc := rep.Header.Get("Location"); loc != "/v1/runs/"+id {
		t.Errorf("Location = %q", loc)
	}

	var lockHolder, queueState string
	r.env.Admin(func(tx *gorm.DB) {
		tx.Raw("SELECT holder FROM qa_locks WHERE project_id = ? AND ticket_ref = ?", project, ticket).Scan(&lockHolder)
		tx.Raw("SELECT state FROM qa_work_queue WHERE run_id = ?", id).Scan(&queueState)
	})
	if lockHolder != id {
		t.Errorf("qa_locks holder = %q, want %q", lockHolder, id)
	}
	if queueState != "queued" {
		t.Errorf("qa_work_queue state = %q, want queued", queueState)
	}

	evts := r.bus.EventsOfType(bus.TypeRunStarted)
	if len(evts) != 1 {
		t.Fatalf("%d com.forgeqa.run.started events, want 1", len(evts))
	}
	d := evts[0].Data
	for k, want := range map[string]string{"runId": id, "projectId": project, "ticketRef": ticket, "mode": "fresh", "phase": "", "fromStage": "S00"} {
		if d[k] != want {
			t.Errorf("event %s = %v, want %q", k, d[k], want)
		}
	}
	if fmt.Sprint(d["pass"]) != "1" {
		t.Errorf("event pass = %v, want 1", d["pass"])
	}
}

func TestRuns_AC1_aSecondPassIsNumberedAfterTheFirstFinishes(t *testing.T) {
	r := newRig(t)
	first := r.mustStart(ticket)
	if rep := r.do(http.MethodPost, "/v1/runs/"+first["id"].(string)+"/cancel", tokQA, project, ""); rep.Status != http.StatusOK {
		t.Fatalf("cancel: %d %s", rep.Status, rep.Body)
	}
	second := r.mustStart(ticket)
	if second["pass"] != float64(2) || second["previousRunId"] != first["id"] {
		t.Errorf("second run = %v, want pass 2 after %v", second, first["id"])
	}
}

func TestRuns_AC2_lockedIs409WithHolderAndMissingProjectIs422(t *testing.T) {
	r := newRig(t)
	first := r.mustStart(ticket)

	rep := r.start(`{"ticketRef":"HOS-1"}`)
	if rep.Status != http.StatusConflict {
		t.Fatalf("second start: %d %s, want 409", rep.Status, rep.Body)
	}
	body := rep.obj(t)
	if body["code"] != "locked" || body["holder"] != first["id"] {
		t.Errorf("locked body = %v", body)
	}
	exp, err := time.Parse(time.RFC3339, fmt.Sprint(body["expiresAt"]))
	if err != nil || !exp.Equal(r.clock.Now().Add(2*time.Hour)) {
		t.Errorf("expiresAt = %v (%v), want now + 2 h", body["expiresAt"], err)
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunStarted)); got != 1 {
		t.Errorf("%d run.started events, want 1", got)
	}

	rep = r.do(http.MethodPost, "/v1/runs", tokQA, "", `{"ticketRef":"HOS-1"}`)
	if rep.Status != http.StatusUnprocessableEntity || rep.obj(t)["code"] != "project_required" {
		t.Errorf("missing X-Forge-Project: %d %s, want 422 project_required", rep.Status, rep.Body)
	}
}

func TestRuns_AC3_otherProjectRunIs404WithoutLeak(t *testing.T) {
	r := newRig(t)
	var fx struct {
		Request struct{ Method, Path, Authorization string }
		Expect  struct {
			Status         int
			Body           map[string]string
			MustNotContain []string
		}
	}
	fixture(t, "idor-run.json", &fx)
	runstest.Run{
		ID: "run-1", Project: project, Ticket: "HOS-1", Status: "pass", Overall: "pass",
		Stages: []runstest.Stage{{Stage: "S00", Status: "ok", Output: `{"source":"hos.logs.raw"}`}},
		Cases:  []runstest.Case{{ACID: "AC-1", SkillKey: "gotest-unit", Status: "pass"}},
	}.Insert(t, r.env)

	token := strings.TrimPrefix(fx.Request.Authorization, "Bearer ")
	for name, hdr := range map[string]string{"no project header": "", "own project header": "p-loom"} {
		rep := r.do(fx.Request.Method, fx.Request.Path, token, hdr, "")
		if rep.Status != fx.Expect.Status {
			t.Fatalf("%s: status %d, want %d (%s)", name, rep.Status, fx.Expect.Status, rep.Body)
		}
		got := rep.obj(t)
		if got["code"] != fx.Expect.Body["code"] || got["message"] != fx.Expect.Body["message"] || len(got) != 2 {
			t.Errorf("%s: body = %s, want %v", name, rep.Body, fx.Expect.Body)
		}
		for _, banned := range fx.Expect.MustNotContain {
			if strings.Contains(string(rep.Body), banned) {
				t.Errorf("%s: body leaks %q: %s", name, banned, rep.Body)
			}
		}
	}

	for _, p := range []string{"/stages", "/events"} {
		if rep := r.do(http.MethodGet, "/v1/runs/run-1"+p, tokLoom, "", ""); rep.Status != http.StatusNotFound || strings.Contains(string(rep.Body), "hos.logs.raw") {
			t.Errorf("GET %s with the loom token: %d %s", p, rep.Status, rep.Body)
		}
	}
	for _, p := range []string{"/cancel", "/resume"} {
		if rep := r.do(http.MethodPost, "/v1/runs/run-1"+p, tokLoom, "", ""); rep.Status != http.StatusNotFound {
			t.Errorf("POST %s with the loom token: %d %s", p, rep.Status, rep.Body)
		}
	}
	if rep := r.do(http.MethodGet, "/v1/runs/run-1", tokOther, "", ""); rep.Status != http.StatusNotFound {
		t.Errorf("another tenant: %d %s, want 404", rep.Status, rep.Body)
	}
	if rep := r.do(http.MethodGet, "/v1/runs/run-nope", tokQA, "", ""); rep.Status != http.StatusNotFound || rep.obj(t)["message"] != "run not found" {
		t.Errorf("unknown id: %d %s", rep.Status, rep.Body)
	}
}

func TestRuns_AC4_detailMatchesTheRunPassFixture(t *testing.T) {
	r := newRig(t)
	var fx struct {
		ID, ProjectID, TicketRef, Status, Mode, Overall string
		Pass                                            int
		Cases                                           []struct{ AcID, SkillKey, Status string }
	}
	fixture(t, "run-pass.json", &fx)
	cases := make([]runstest.Case, 0, len(fx.Cases))
	for _, c := range fx.Cases {
		cases = append(cases, runstest.Case{ACID: c.AcID, SkillKey: c.SkillKey, Status: c.Status})
	}
	runstest.Run{
		ID: fx.ID, Project: fx.ProjectID, Ticket: fx.TicketRef, Pass: fx.Pass, Status: fx.Status, Mode: fx.Mode, Overall: fx.Overall,
		Stages: []runstest.Stage{{Stage: "S00", Status: "ok"}, {Stage: "S10", Status: "ok"}}, Cases: cases,
	}.Insert(t, r.env)

	rep := r.do(http.MethodGet, "/v1/runs/run-1", tokQA, "", "")
	if rep.Status != http.StatusOK {
		t.Fatalf("status %d: %s", rep.Status, rep.Body)
	}
	got := rep.obj(t)
	if got["id"] != fx.ID || got["projectId"] != fx.ProjectID || got["ticketRef"] != fx.TicketRef || got["status"] != fx.Status ||
		got["mode"] != fx.Mode || got["overall"] != fx.Overall || got["pass"] != float64(fx.Pass) {
		t.Errorf("detail = %v, want the fixture %+v", got, fx)
	}
	gotCases, _ := got["cases"].([]any)
	if len(gotCases) != len(fx.Cases) {
		t.Fatalf("cases = %v, want %d", got["cases"], len(fx.Cases))
	}
	for i, want := range fx.Cases {
		c, _ := gotCases[i].(map[string]any)
		if c["acId"] != want.AcID || c["skillKey"] != want.SkillKey || c["status"] != want.Status {
			t.Errorf("case %d = %v, want %+v", i, c, want)
		}
	}
	stages, _ := got["stages"].([]any)
	links, _ := got["links"].(map[string]any)
	verdict, _ := got["verdict"].(map[string]any)
	if len(stages) != 2 || links["bundle"] != "/v1/runs/run-1/bundle" || verdict["overall"] != "pass" {
		t.Errorf("stage summary, links or verdict summary missing: %v", got)
	}
	if _, leaked := stages[0].(map[string]any)["output"]; leaked {
		t.Error("the detail carries stage outputs; they belong to /stages")
	}
	for _, token := range []string{tokAdmin, tokViewer} {
		if rep := r.do(http.MethodGet, "/v1/runs/run-1", token, project, ""); rep.Status != http.StatusOK {
			t.Errorf("token %s: %d %s", token, rep.Status, rep.Body)
		}
	}
}

func TestRuns_AC5_sseReplaysAfterLastEventIDHeartbeatsThenLiveUntilFinished(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-sse", Project: project, Ticket: ticket, Status: "running", Stages: []runstest.Stage{
		{Stage: "S00", Status: "ok"}, {Stage: "S01", Status: "ok"}, {Stage: "S02", Status: "ok"}, {Stage: "S03", Status: "ok"},
	}}.Insert(t, r.env)

	resp := r.send(http.MethodGet, "/v1/runs/run-sse/events", tokQA, project, "", "Last-Event-ID", "2", "Accept", "text/event-stream")
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	if resp.Header.Get("X-Accel-Buffering") != "no" || resp.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("buffering headers = %v", resp.Header)
	}
	ch := frames(resp.Body)

	for _, want := range []struct{ id, stage string }{{"3", "S02"}, {"4", "S03"}} {
		f := nextData(t, ch)
		if f.Event != "com.forgeqa.stage.completed" || f.ID != want.id || !strings.Contains(f.Data, `"stage":"`+want.stage+`"`) || !strings.Contains(f.Data, `"runId":"run-sse"`) {
			t.Fatalf("replayed frame = %+v, want stage result %s (%s)", f, want.id, want.stage)
		}
	}
	if f, ok := next(t, ch); !ok || f.Comment != "heartbeat" {
		t.Fatalf("after the replay got %+v, want a heartbeat", f)
	}

	if err := r.bus.Publish(context.Background(), bus.Event{Type: bus.TypeStageCompleted, Data: map[string]any{
		"runId": "run-sse", "stage": "S04", "status": "ok", "costUsdMicros": 5,
	}}); err != nil {
		t.Fatal(err)
	}
	live := nextData(t, ch)
	if live.Event != "com.forgeqa.stage.completed" || live.ID != "5" || !strings.Contains(live.Data, `"stage":"S04"`) {
		t.Errorf("live frame = %+v, want stage result 5 (S04)", live)
	}

	if err := r.bus.Publish(context.Background(), bus.Event{Type: bus.TypeRunAwaiting, Data: map[string]any{"runId": "run-sse", "projectId": project, "reason": "plan_approval"}}); err != nil {
		t.Fatal(err)
	}
	if f := nextData(t, ch); f.Event != "com.forgeqa.run.awaiting" {
		t.Errorf("frame = %+v, want run.awaiting", f)
	}
	if err := r.bus.Publish(context.Background(), bus.Event{Type: bus.TypeRunFinished, Data: map[string]any{
		"runId": "run-sse", "projectId": project, "ticketRef": ticket, "pass": 1, "overall": "pass",
	}}); err != nil {
		t.Fatal(err)
	}
	if f := nextData(t, ch); f.Event != "com.forgeqa.run.finished" || !strings.Contains(f.Data, `"overall":"pass"`) {
		t.Errorf("frame = %+v, want run.finished", f)
	}
	for {
		f, ok := next(t, ch)
		if !ok {
			break
		}
		if f.Comment != "heartbeat" {
			t.Fatalf("frame %+v after run.finished", f)
		}
	}
	waitFor(t, func() bool { return r.hub.Watching("run-sse") == 0 }, "the stream to release its hub subscription")
}

func TestRuns_AC5_liveStageCompletionsAlreadyReplayedAreDroppedForTheWholeConnection(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-dup", Project: project, Ticket: ticket, Status: "running", Stages: []runstest.Stage{
		{Stage: "S00", Status: "ok"}, {Stage: "S01", Status: "ok"},
	}}.Insert(t, r.env)

	resp := r.send(http.MethodGet, "/v1/runs/run-dup/events", tokQA, project, "")
	defer func() { _ = resp.Body.Close() }()
	ch := frames(resp.Body)
	for _, id := range []string{"1", "2"} {
		if f := nextData(t, ch); f.ID != id {
			t.Fatalf("replayed frame = %+v, want id %s", f, id)
		}
	}
	if f, ok := next(t, ch); !ok || f.Comment != "heartbeat" {
		t.Fatalf("after the replay got %+v, want a heartbeat", f)
	}

	for _, stage := range []string{"S01", "S00", "S01", "S02"} {
		if err := r.bus.Publish(context.Background(), bus.Event{Type: bus.TypeStageCompleted, Data: map[string]any{
			"runId": "run-dup", "stage": stage, "status": "ok", "costUsdMicros": 0,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	f := nextData(t, ch)
	if f.ID != "3" || !strings.Contains(f.Data, `"stage":"S02"`) {
		t.Errorf("frame = %+v, want S02 numbered 3; replayed stages must not repeat live", f)
	}
}

func TestRuns_AC5_otherRunsEventsDoNotReachAStream(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-a", Project: project, Ticket: ticket, Status: "running"}.Insert(t, r.env)

	resp := r.send(http.MethodGet, "/v1/runs/run-a/events", tokQA, project, "")
	defer func() { _ = resp.Body.Close() }()
	ch := frames(resp.Body)
	waitFor(t, func() bool { return r.hub.Watching("run-a") == 1 }, "the stream to subscribe")
	if err := r.bus.Publish(context.Background(), bus.Event{Type: bus.TypeStageCompleted, Data: map[string]any{
		"runId": "run-b", "stage": "S00", "status": "ok", "costUsdMicros": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := r.bus.Publish(context.Background(), bus.Event{Type: bus.TypeStageCompleted, Data: map[string]any{
		"runId": "run-a", "stage": "S01", "status": "ok", "costUsdMicros": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	f := nextData(t, ch)
	if !strings.Contains(f.Data, `"runId":"run-a"`) || !strings.Contains(f.Data, `"stage":"S01"`) || f.ID != "1" {
		t.Errorf("frame = %+v, want run-a's own event numbered 1", f)
	}
}

func TestRuns_AC5_aFinishedRunReplaysThenClosesWithRunFinished(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-done", Project: project, Ticket: ticket, Status: "fail", Overall: "fail", Stages: []runstest.Stage{
		{Stage: "S00", Status: "ok"}, {Stage: "S10", Status: "fail"},
	}}.Insert(t, r.env)

	resp := r.send(http.MethodGet, "/v1/runs/run-done/events", tokQA, project, "")
	defer func() { _ = resp.Body.Close() }()
	ch := frames(resp.Body)
	if f := nextData(t, ch); f.ID != "1" || f.Event != "com.forgeqa.stage.completed" {
		t.Errorf("first frame = %+v", f)
	}
	if f := nextData(t, ch); f.ID != "2" {
		t.Errorf("second frame = %+v", f)
	}
	last := nextData(t, ch)
	if last.Event != "com.forgeqa.run.finished" || !strings.Contains(last.Data, `"overall":"fail"`) {
		t.Errorf("last frame = %+v, want run.finished with overall fail", last)
	}
	if _, ok := next(t, ch); ok {
		t.Error("the stream stays open after a finished run")
	}
}

func TestRuns_AC6_phasesRunMapsPhasesToStagesAndGatesPhaseC(t *testing.T) {
	r := newRig(t)
	runstest.Settings(t, r.env, project, `{"pipeline":{"requireAcceptedSteps":true}}`)
	runstest.Run{ID: "run-steps", Project: project, Ticket: ticket, Status: "pass"}.Insert(t, r.env)
	runstest.StepSet(t, r.env, project, "run-steps", ticket, 1, "in_review")

	rep := r.do(http.MethodPost, "/v1/phases/run", tokQA, project, `{"ticketRef":"HOS-1","phase":"C"}`)
	if rep.Status != http.StatusConflict || rep.obj(t)["code"] != "steps_not_accepted" {
		t.Fatalf("phase C: %d %s, want 409 steps_not_accepted", rep.Status, rep.Body)
	}

	rep = r.do(http.MethodPost, "/v1/phases/run", tokQA, project, `{"ticketRef":"HOS-1","phase":"A"}`)
	if rep.Status != http.StatusAccepted {
		t.Fatalf("phase A: %d %s", rep.Status, rep.Body)
	}
	run := rep.obj(t)
	if run["phase"] != "A" || run["status"] != "queued" || run["fromStage"] != "S00" {
		t.Errorf("phase A run = %v", run)
	}
	evts := r.bus.EventsOfType(bus.TypeRunStarted)
	if len(evts) != 1 {
		t.Fatalf("%d run.started events", len(evts))
	}
	stages, _ := evts[0].Data["stages"].([]any)
	if len(stages) != 3 || stages[0] != "S00" || stages[1] != "S01" || stages[2] != "S02" || evts[0].Data["phase"] != "A" {
		t.Errorf("event = %v, want phase A over [S00 S01 S02]", evts[0].Data)
	}

	if rep := r.do(http.MethodPost, "/v1/phases/run", tokQA, project, `{"ticketRef":"HOS-1","phase":"Z"}`); rep.Status != http.StatusUnprocessableEntity {
		t.Errorf("phase Z: %d %s, want 422", rep.Status, rep.Body)
	}
	if rep := r.do(http.MethodPost, "/v1/phases/run", tokQA, "", `{"ticketRef":"HOS-1","phase":"B"}`); rep.Status != http.StatusUnprocessableEntity || rep.obj(t)["code"] != "project_required" {
		t.Errorf("phase without a project: %d %s", rep.Status, rep.Body)
	}
}

func TestRuns_IdempotencyKeyReplaysTheFirstAnswerAndRefusesAnotherBody(t *testing.T) {
	r := newRig(t)
	hdr := []string{"Idempotency-Key", "key-1"}
	first := r.do(http.MethodPost, "/v1/runs", tokQA, project, `{"ticketRef":"HOS-1"}`, hdr...)
	again := r.do(http.MethodPost, "/v1/runs", tokQA, project, `{"ticketRef":"HOS-1"}`, hdr...)
	if first.Status != http.StatusAccepted || again.Status != http.StatusAccepted {
		t.Fatalf("statuses %d and %d: %s / %s", first.Status, again.Status, first.Body, again.Body)
	}
	if first.obj(t)["id"] != again.obj(t)["id"] || again.Header.Get("Idempotent-Replayed") != "true" {
		t.Errorf("replay = %s (%v), want the first run", again.Body, again.Header)
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunStarted)); got != 1 {
		t.Errorf("%d run.started events, want 1", got)
	}
	var n int64
	r.env.Admin(func(tx *gorm.DB) { tx.Raw("SELECT count(*) FROM qa_runs WHERE project_id = ?", project).Scan(&n) })
	if n != 1 {
		t.Errorf("%d runs stored, want 1", n)
	}

	other := r.do(http.MethodPost, "/v1/runs", tokQA, project, `{"ticketRef":"HOS-1","mode":"retest"}`, hdr...)
	if other.Status != http.StatusConflict || other.obj(t)["code"] != "idempotency_conflict" {
		t.Errorf("same key, other body: %d %s", other.Status, other.Body)
	}
}

func TestRuns_IdempotencyKeyReachesTheServiceWhenTheMiddlewareIsAbsent(t *testing.T) {
	r := newRig(t)
	router := chi.NewRouter()
	router.Group(func(g chi.Router) {
		g.Use(authBearerProject(t))
		runsapi.Mount(g, runsapi.Config{Service: r.svc, Hub: r.hub})
	})
	first := serve(router, http.MethodPost, "/v1/runs", `{"ticketRef":"HOS-1"}`, "Idempotency-Key", "k-direct")
	second := serve(router, http.MethodPost, "/v1/runs", `{"ticketRef":"HOS-1"}`, "Idempotency-Key", "k-direct")
	if first.Code != http.StatusAccepted || second.Code != http.StatusAccepted {
		t.Fatalf("statuses %d and %d: %s", first.Code, second.Code, second.Body.String())
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunStarted)); got != 1 {
		t.Errorf("%d run.started events, want 1", got)
	}
}

func TestRuns_ListFiltersPaginationAndValidation(t *testing.T) {
	r := newRig(t)
	base := runstest.Epoch
	for i, s := range []struct{ id, ticket, status, mode string }{
		{"r1", "HOS-1", "pass", "fresh"}, {"r2", "HOS-1", "fail", "retest"}, {"r3", "HOS-2", "pass", "fresh"}, {"r4", "HOS-2", "running", "test_fix"},
	} {
		runstest.Run{ID: s.id, Project: project, Ticket: s.ticket, Pass: 1 + i%2, Status: s.status, Mode: s.mode, Started: base.Add(time.Duration(i) * time.Hour)}.Insert(t, r.env)
	}
	runstest.Run{ID: "r-loom", Project: "p-loom", Ticket: "LOOM-1", Status: "pass"}.Insert(t, r.env)

	ids := func(path string) ([]string, any) {
		t.Helper()
		rep := r.do(http.MethodGet, path, tokQA, project, "")
		if rep.Status != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, rep.Status, rep.Body)
		}
		body := rep.obj(t)
		var out []string
		for _, it := range body["items"].([]any) {
			out = append(out, it.(map[string]any)["id"].(string))
		}
		return out, body["nextCursor"]
	}
	eq := func(path string, want ...string) {
		t.Helper()
		got, _ := ids(path)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("GET %s = %v, want %v", path, got, want)
		}
	}
	eq("/v1/runs", "r4", "r3", "r2", "r1")
	eq("/v1/runs?ticketRef=HOS-2", "r4", "r3")
	eq("/v1/runs?status=pass", "r3", "r1")
	eq("/v1/runs?mode=retest", "r2")
	eq("/v1/runs?from="+base.Add(time.Hour).Format(time.RFC3339), "r4", "r3", "r2")
	eq("/v1/runs?to="+base.Add(2*time.Hour).Format(time.RFC3339), "r2", "r1")
	eq("/v1/runs?ticketRef=NOPE")

	page1, cursor := ids("/v1/runs?limit=3")
	if len(page1) != 3 || cursor == nil {
		t.Fatalf("page 1 = %v cursor %v", page1, cursor)
	}
	page2, cursor2 := ids("/v1/runs?limit=3&cursor=" + cursor.(string))
	if strings.Join(page2, ",") != "r1" || cursor2 != nil {
		t.Errorf("page 2 = %v cursor %v, want [r1] and null", page2, cursor2)
	}

	for _, bad := range []string{"status=nope", "mode=nope", "from=yesterday", "to=2026", "limit=0", "cursor=%25%25%25"} {
		if rep := r.do(http.MethodGet, "/v1/runs?"+bad, tokQA, project, ""); rep.Status != http.StatusBadRequest {
			t.Errorf("GET ?%s = %d %s, want 400", bad, rep.Status, rep.Body)
		}
	}
	if rep := r.do(http.MethodGet, "/v1/runs", tokQA, "", ""); rep.Status != http.StatusBadRequest {
		t.Errorf("list without a project = %d, want the middleware's 400", rep.Status)
	}
	if rep := r.do(http.MethodGet, "/v1/runs", tokLoom, project, ""); rep.Status != http.StatusForbidden {
		t.Errorf("list of a project the token does not grant = %d, want 403", rep.Status)
	}
}

func TestRuns_StagesReturnRedactedOutputs(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-1", Project: project, Ticket: ticket, Status: "pass", Stages: []runstest.Stage{
		{Stage: "S00", Status: "ok", Output: `{"note":"fine"}`},
		{Stage: "S01", Status: "ok", Output: `{"password":"hunter2"}`},
	}}.Insert(t, r.env)

	rep := r.do(http.MethodGet, "/v1/runs/run-1/stages", tokQA, "", "")
	if rep.Status != http.StatusOK {
		t.Fatalf("%d %s", rep.Status, rep.Body)
	}
	if strings.Contains(string(rep.Body), "hunter2") {
		t.Errorf("stage output leaks a secret: %s", rep.Body)
	}
	items := rep.obj(t)["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["stage"] != "S00" || !strings.Contains(string(rep.Body), `"note":"fine"`) {
		t.Errorf("stages = %s", rep.Body)
	}
}

func TestRuns_CancelAndResumeEndpoints(t *testing.T) {
	r := newRig(t)
	run := r.mustStart(ticket)
	id := run["id"].(string)

	if rep := r.do(http.MethodPost, "/v1/runs/"+id+"/resume", tokQA, project, ""); rep.Status != http.StatusConflict || rep.obj(t)["code"] != "not_awaiting" {
		t.Errorf("resume of a queued run: %d %s", rep.Status, rep.Body)
	}
	r.env.Admin(func(tx *gorm.DB) { tx.Exec("UPDATE qa_runs SET status = 'awaiting' WHERE id = ?", id) })
	rep := r.do(http.MethodPost, "/v1/runs/"+id+"/resume", tokQA, project, `{"fromStage":"S05"}`)
	if rep.Status != http.StatusAccepted || rep.obj(t)["status"] != "running" || rep.obj(t)["fromStage"] != "S05" {
		t.Fatalf("resume: %d %s", rep.Status, rep.Body)
	}
	if evts := r.bus.EventsOfType(bus.TypeRunResumed); len(evts) != 1 || evts[0].Data["fromStage"] != "S05" {
		t.Errorf("run.resumed events = %+v", evts)
	}
	if rep := r.do(http.MethodPost, "/v1/runs/"+id+"/resume", tokQA, project, `{"fromStage":"S99"}`); rep.Status != http.StatusUnprocessableEntity {
		t.Errorf("resume from S99: %d %s", rep.Status, rep.Body)
	}

	cancel := r.do(http.MethodPost, "/v1/runs/"+id+"/cancel", tokQA, project, "")
	if cancel.Status != http.StatusOK || cancel.obj(t)["status"] != "cancelled" {
		t.Fatalf("cancel: %d %s", cancel.Status, cancel.Body)
	}
	evts := r.bus.EventsOfType(bus.TypeRunFinished)
	if len(evts) != 1 || evts[0].Data["overall"] != "cancelled" {
		t.Errorf("run.finished events = %+v", evts)
	}
	var locks int64
	r.env.Admin(func(tx *gorm.DB) { tx.Raw("SELECT count(*) FROM qa_locks WHERE project_id = ?", project).Scan(&locks) })
	if locks != 0 {
		t.Errorf("%d locks survive the cancel", locks)
	}
	if again := r.do(http.MethodPost, "/v1/runs/"+id+"/cancel", tokQA, project, ""); again.Status != http.StatusOK {
		t.Errorf("second cancel: %d %s, want 200", again.Status, again.Body)
	}

	runstest.Run{ID: "run-done", Project: project, Ticket: "HOS-9", Status: "pass"}.Insert(t, r.env)
	if rep := r.do(http.MethodPost, "/v1/runs/run-done/cancel", tokQA, project, ""); rep.Status != http.StatusConflict || rep.obj(t)["code"] != "not_cancellable" {
		t.Errorf("cancel of a passed run: %d %s", rep.Status, rep.Body)
	}
}

func TestRuns_StartValidationRolesAndBodyHandling(t *testing.T) {
	r := newRig(t)

	if rep := r.do(http.MethodPost, "/v1/runs", tokViewer, project, `{"ticketRef":"HOS-1"}`); rep.Status != http.StatusForbidden {
		t.Errorf("viewer start = %d, want 403", rep.Status)
	}
	if rep := r.do(http.MethodPost, "/v1/runs", "", project, `{"ticketRef":"HOS-1"}`); rep.Status != http.StatusUnauthorized {
		t.Errorf("anonymous start = %d, want 401", rep.Status)
	}
	if rep := r.do(http.MethodPost, "/v1/runs", tokQA, "p-loom", `{"ticketRef":"HOS-1"}`); rep.Status != http.StatusForbidden {
		t.Errorf("start in a project the token does not grant = %d, want 403", rep.Status)
	}
	for name, body := range map[string]string{
		"missing ticketRef": `{"trigger":"manual"}`,
		"bad trigger":       `{"ticketRef":"HOS-1","trigger":"owl"}`,
		"bad mode":          `{"ticketRef":"HOS-1","mode":"owl"}`,
		"bad stage":         `{"ticketRef":"HOS-1","options":{"stages":["S99"]}}`,
		"negative budget":   `{"ticketRef":"HOS-1","options":{"budgetUsdMicros":-5}}`,
		"unknown ticket":    `{"ticketRef":"GHOST-1"}`,
	} {
		rep := r.start(body)
		want := "unprocessable"
		if name == "unknown ticket" {
			want = "ticket_not_found"
		}
		if rep.Status != http.StatusUnprocessableEntity || rep.obj(t)["code"] != want {
			t.Errorf("%s: %d %s, want 422 %s", name, rep.Status, rep.Body, want)
		}
	}
	for name, body := range map[string]string{"not JSON": `{`, "unknown field": `{"ticketRef":"HOS-1","colour":"red"}`} {
		if rep := r.start(body); rep.Status != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", name, rep.Status, rep.Body)
		}
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunStarted)); got != 0 {
		t.Errorf("%d events from refused starts", got)
	}

	rep := r.start(`{"ticketRef":"HOS-1","projectId":"p-loom","tenantId":"t2","options":{"budgetUsdMicros":42,"dryRun":true,"planApproval":true},"ref":{"branch":"main","commit":"abc"}}`)
	if rep.Status != http.StatusAccepted {
		t.Fatalf("start with tenant keys in the body: %d %s", rep.Status, rep.Body)
	}
	run := rep.obj(t)
	ref, _ := run["ref"].(map[string]any)
	if run["projectId"] != project || run["budgetUsdMicros"] != float64(42) || ref["branch"] != "main" || ref["commit"] != "abc" {
		t.Errorf("run = %v: the body's project must be ignored and its options stored", run)
	}
}

func TestRuns_ResumeBodyIsOptional(t *testing.T) {
	r := newRig(t)
	id := r.mustStart(ticket)["id"].(string)
	r.env.Admin(func(tx *gorm.DB) { tx.Exec("UPDATE qa_runs SET status = 'awaiting' WHERE id = ?", id) })
	rep := r.do(http.MethodPost, "/v1/runs/"+id+"/resume", tokQA, project, "")
	if rep.Status != http.StatusAccepted || rep.obj(t)["fromStage"] != "S00" {
		t.Errorf("resume without a body: %d %s", rep.Status, rep.Body)
	}
}

func TestRuns_MountNeedsAServiceAndAHub(t *testing.T) {
	r := newRig(t)
	for name, cfg := range map[string]runsapi.Config{
		"empty":      {},
		"no hub":     {Service: r.svc},
		"no service": {Hub: r.hub},
	} {
		router := chi.NewRouter()
		runsapi.Mount(router, cfg)
		var routes int
		_ = chi.Walk(router, func(string, string, http.Handler, ...func(http.Handler) http.Handler) error { routes++; return nil })
		if routes != 0 || cfg.Ready() {
			t.Errorf("%s: %d routes mounted, Ready %v", name, routes, cfg.Ready())
		}
	}
	router := chi.NewRouter()
	runsapi.Mount(router, runsapi.Config{Service: r.svc, Hub: r.hub})
	got := map[string]bool{}
	_ = chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		got[method+" "+route] = true
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s has no line in auth.Routes", method, route)
		}
		return nil
	})
	for _, want := range []string{"POST /v1/runs", "POST /v1/phases/run", "GET /v1/runs", "GET /v1/runs/{id}", "GET /v1/runs/{id}/stages",
		"GET /v1/runs/{id}/events", "POST /v1/runs/{id}/cancel", "POST /v1/runs/{id}/resume"} {
		if !got[want] {
			t.Errorf("route %s not mounted", want)
		}
	}
	if runsapi.DefaultHeartbeat != 15*time.Second {
		t.Errorf("default heartbeat = %v, want 15 s", runsapi.DefaultHeartbeat)
	}
}
