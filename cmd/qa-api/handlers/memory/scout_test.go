package memory_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	memoryapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

type scoutDetail struct {
	ID        string          `json:"id"`
	Status    string          `json:"status"`
	SCM       string          `json:"scm"`
	Report    json.RawMessage `json:"report"`
	Proposals []proposal      `json:"proposals"`
}

type proposal struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	Section       string  `json:"section"`
	Body          string  `json:"body"`
	Confidence    float64 `json:"confidence"`
	Applied       bool    `json:"applied"`
	DiffVsCurrent struct {
		State   string `json:"state"`
		Current string `json:"current"`
	} `json:"diffVsCurrent"`
}

// workerReport is what the worker stores for a finished run: the scout
// report, its proposals and the diff it made against the project.
func workerReport(proposals []common.ScoutProposal, diff []map[string]any) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{
		"scm": "github", "repos": []string{"hos-voice"}, "languages": []string{"go"},
		"proposals": proposals, "diff": diff,
	})
	return raw
}

func startScout(t *testing.T, e *env, body string) string {
	t.Helper()
	rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/scout", body)
	var out struct {
		ScoutRunID string `json:"scoutRunId"`
	}
	rec.json(t, &out)
	if rec.Code != http.StatusAccepted || out.ScoutRunID == "" {
		t.Fatalf("POST /v1/scout: %d %s", rec.Code, rec.Body.String())
	}
	return out.ScoutRunID
}

func getScout(t *testing.T, e *env, token, project, id string) scoutDetail {
	t.Helper()
	rec := e.do(token, project, "GET", "/v1/scout/"+id, "")
	var d scoutDetail
	rec.json(t, &d)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/scout/%s: %d %s", id, rec.Code, rec.Body.String())
	}
	return d
}

func TestScout_AC3_StartIs202PendingRowAndEventThenReportListsProposals(t *testing.T) {
	e := newEnv(t, func(c *memoryapi.Config) {
		c.SCM = func(context.Context, string) common.ScmKind { return common.ScmGithub }
	})
	id := startScout(t, e, `{"repos":["hos-voice"],"full":true}`)

	run, err := e.runs.Get(context.Background(), projHOS, id)
	if err != nil {
		t.Fatalf("no qa_scout_runs row for %s: %v", id, err)
	}
	var stored map[string]any
	if err := json.Unmarshal(run.Report, &stored); err != nil {
		t.Fatal(err)
	}
	repos, _ := stored["repos"].([]any)
	if run.ProjectID != projHOS || run.SCM != common.ScmGithub || stored["status"] != "pending" || stored["scm"] != "github" ||
		stored["requestedBy"] != "u-qa" || stored["full"] != true || len(repos) != 1 || stored["createdAt"] == nil {
		t.Fatalf("row = %+v report %s", run, run.Report)
	}
	events := e.bus.EventsOfType(bus.TypeScoutRequested)
	if len(events) != 1 {
		t.Fatalf("%d scout.requested events, want 1", len(events))
	}
	data := events[0].Data
	if data["scoutRunId"] != id || data["projectId"] != projHOS || data["actor"] != "u-qa" || data["full"] != true || events[0].Subject != projHOS {
		t.Errorf("event = %+v", events[0])
	}

	pending := getScout(t, e, authtest.TokenT1Viewer, projHOS, id)
	if pending.Status != "pending" || len(pending.Proposals) != 0 || pending.Proposals == nil {
		t.Errorf("pending run = %+v", pending)
	}

	proposals := []common.ScoutProposal{
		{Kind: "memory", Section: "build_run", Body: "make run", Confidence: 0.8},
		{Kind: "memory", Section: "test_commands", Body: "go test ./...", Confidence: 0.7},
		{Kind: "memory", Section: "services_topology", Body: "api (service): go; path cmd/api", Confidence: 0.7},
		{Kind: "environment", Body: "staging", Confidence: 0.5},
		{Kind: "area", Body: "voice", Confidence: 0.5},
	}
	diff := []map[string]any{
		{"kind": "memory", "section": "build_run", "key": "make run", "state": "conflict", "proposed": "make run", "current": "make start"},
		{"kind": "memory", "section": "test_commands", "key": "go test ./...", "state": "new", "proposed": "go test ./..."},
		{"kind": "environment", "key": "staging", "state": "new", "proposed": "staging"},
	}
	if err := e.runs.Update(context.Background(), projHOS, id, workerReport(proposals, diff)); err != nil {
		t.Fatal(err)
	}

	done := getScout(t, e, authtest.TokenT1Viewer, projHOS, id)
	if done.Status != "done" || done.SCM != "github" || len(done.Proposals) != 5 || !strings.Contains(string(done.Report), `"languages"`) {
		t.Fatalf("done run = %+v", done)
	}
	byBody := map[string]proposal{}
	for _, p := range done.Proposals {
		if p.ID == "" || p.Applied || p.DiffVsCurrent.State == "" {
			t.Errorf("proposal %+v lacks an id or a diff state", p)
		}
		byBody[p.Body] = p
	}
	if p := byBody["make run"]; p.DiffVsCurrent.State != "conflict" || p.DiffVsCurrent.Current != "make start" || p.Section != "build_run" || p.Confidence != 0.8 {
		t.Errorf("make run = %+v", p)
	}
	if byBody["staging"].DiffVsCurrent.State != "new" || byBody["voice"].DiffVsCurrent.State != "new" {
		t.Errorf("new proposals = %+v %+v", byBody["staging"], byBody["voice"])
	}
}

func TestScout_AC3_AnswersGuardRolesProjectsAndBody(t *testing.T) {
	e := newEnv(t)
	if rec := e.do(authtest.TokenT1Viewer, projHOS, "POST", "/v1/scout", ""); rec.Code != http.StatusForbidden {
		t.Errorf("viewer start: %d, want 403", rec.Code)
	}
	if rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/scout", `{"repos":[""]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("blank repo: %d, want 422", rec.Code)
	}
	if rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/scout", `{"depth":3}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field: %d, want 400", rec.Code)
	}
	if rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/scout", `{"repos":["a","b","c","d","e","f","g","h","i","j","k","l","m","n","o","p","q","r","s","t","u","v","w","x","y","z","a1","b1","c1","d1","e1","f1","g1","h1","i1","j1","k1","l1","m1","n1","o1","p1","q1","r1","s1","t1","u1","v1","w1","x1","y1","z1"]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("too many repos: %d, want 422", rec.Code)
	}
	if n := len(e.bus.EventsOfType(bus.TypeScoutRequested)); n != 0 {
		t.Errorf("refused requests published %d events", n)
	}

	id := startScout(t, e, "")
	if rec := e.do(authtest.TokenT1Admin, projLoom, "GET", "/v1/scout/"+id, ""); rec.Code != http.StatusNotFound {
		t.Errorf("run of another project: %d, want 404", rec.Code)
	}
	if rec := e.do(authtest.TokenT1Viewer, projHOS, "GET", "/v1/scout/nope", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown run: %d, want 404", rec.Code)
	}
	if rec := e.do(authtest.TokenT1Admin, projLoom, "GET", "/v1/scout", ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), id) {
		t.Errorf("another project's history: %d %s", rec.Code, rec.Body.String())
	}
}

type failingBus struct{ err error }

func (f failingBus) Publish(context.Context, bus.Event) error { return f.err }

func TestScout_AC3_ABusFailureLeavesAFailedRunAnd502(t *testing.T) {
	e := newEnv(t, func(c *memoryapi.Config) { c.Bus = failingBus{errors.New("pubsub down")} })
	rec := e.do(authtest.TokenT1QA, projHOS, "POST", "/v1/scout", "")
	if rec.Code != http.StatusBadGateway || rec.code(t) != "bus_unavailable" || strings.Contains(rec.Body.String(), "pubsub down") {
		t.Fatalf("start with the bus down: %d %s", rec.Code, rec.Body.String())
	}
	runs, _ := e.runs.List(context.Background(), projHOS)
	if len(runs) != 1 {
		t.Fatalf("%d runs, want the one failed row", len(runs))
	}
	if d := getScout(t, e, authtest.TokenT1Viewer, projHOS, runs[0].ID); d.Status != "failed" {
		t.Errorf("status = %s, want failed", d.Status)
	}
}

func TestScout_HistoryIsNewestFirstAndPaged(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i := 0; i < 3; i++ {
		ids = append(ids, startScout(t, e, ""))
	}
	if err := e.runs.Update(context.Background(), projHOS, ids[0], workerReport([]common.ScoutProposal{{Kind: "area", Body: "voice"}}, nil)); err != nil {
		t.Fatal(err)
	}

	type item struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		SCM           string `json:"scm"`
		ProposalCount int    `json:"proposalCount"`
	}
	var got []item
	cursor := ""
	for i := 0; i < 4; i++ {
		q := "?limit=2"
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		rec := e.do(authtest.TokenT1Viewer, projHOS, "GET", "/v1/scout"+q, "")
		var p struct {
			Items      []item  `json:"items"`
			NextCursor *string `json:"nextCursor"`
		}
		rec.json(t, &p)
		if rec.Code != http.StatusOK {
			t.Fatalf("history: %d %s", rec.Code, rec.Body.String())
		}
		got = append(got, p.Items...)
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	if len(got) != 3 || got[0].ID != ids[2] || got[2].ID != ids[0] {
		t.Fatalf("history = %+v, want ids %v newest first", got, ids)
	}
	if got[2].Status != "done" || got[2].ProposalCount != 1 || got[0].Status != "pending" || got[0].SCM != "local_fs" {
		t.Errorf("summaries = %+v", got)
	}
	if rec := e.do(authtest.TokenT1Viewer, projHOS, "GET", "/v1/scout?cursor=zzz", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("foreign cursor: %d, want 400", rec.Code)
	}
}

// finishedRun stores a worker report with two memory proposals, an environment
// and an area, and returns the run id and the proposals by body.
func finishedRun(t *testing.T, e *env) (string, map[string]proposal) {
	t.Helper()
	id := startScout(t, e, "")
	report := workerReport([]common.ScoutProposal{
		{Kind: "memory", Section: "build_run", Body: "make run", Confidence: 0.8},
		{Kind: "memory", Section: "test_commands", Body: "go test ./...", Confidence: 0.7},
		{Kind: "environment", Body: "staging", Confidence: 0.5},
		{Kind: "area", Body: "voice", Confidence: 0.5},
	}, nil)
	if err := e.runs.Update(context.Background(), projHOS, id, report); err != nil {
		t.Fatal(err)
	}
	out := map[string]proposal{}
	for _, p := range getScout(t, e, authtest.TokenT1Viewer, projHOS, id).Proposals {
		out[p.Body] = p
	}
	return id, out
}

func applyBody(ids ...string) string {
	raw, _ := json.Marshal(map[string]any{"proposalIds": ids})
	return string(raw)
}

type applied struct {
	Applied []string `json:"applied"`
	Skipped []struct {
		ID, Reason string
	} `json:"skipped"`
}

func TestScout_AC4_ApplyCreatesProposalsAndIsIdempotent(t *testing.T) {
	e := newEnv(t)
	id, p := finishedRun(t, e)
	chosen := []string{p["make run"].ID, p["go test ./..."].ID, p["staging"].ID}

	rec := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/scout/"+id+"/apply", applyBody(chosen...))
	var out applied
	rec.json(t, &out)
	if rec.Code != http.StatusOK || len(out.Applied) != 3 || len(out.Skipped) != 0 {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}

	entries, _ := e.entries.List(context.Background(), projHOS)
	if len(entries) != 2 {
		t.Fatalf("%d memory entries, want 2", len(entries))
	}
	for _, en := range entries {
		if en.Status != common.MemoryStatusProposed || en.Source == nil || en.Source.Kind != common.MemorySourceKindScout || en.Source.Actor != "u-appr" {
			t.Errorf("entry = %+v, want proposed from scout by u-appr", en)
		}
	}
	if e.applier.count("environment") != 1 || e.applier.count("area") != 0 {
		t.Errorf("applier rows = %v", e.applier.rows)
	}
	if evs := e.audit.Events(); len(evs) != 1 || evs[0].Action != memoryapi.ActionScoutApply || evs[0].Actor != "u-appr" || evs[0].Payload["kind"] != "environment" {
		t.Errorf("audit = %+v", evs)
	}
	if md := e.do(authtest.TokenT1Viewer, projHOS, "GET", "/v1/memory/render", "").Body.String(); strings.Contains(md, "make run") {
		t.Errorf("an applied memory proposal is already rendered:\n%s", md)
	}

	again := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/scout/"+id+"/apply", applyBody(chosen...))
	var second applied
	again.json(t, &second)
	if again.Code != http.StatusOK || second.Applied == nil || len(second.Applied) != 0 {
		t.Fatalf("second apply: %d %s, want 200 with applied: []", again.Code, again.Body.String())
	}
	if entries, _ = e.entries.List(context.Background(), projHOS); len(entries) != 2 || e.applier.calls != 1 {
		t.Errorf("after the repeat: %d entries, %d applier calls", len(entries), e.applier.calls)
	}

	mixed := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/scout/"+id+"/apply", applyBody(p["staging"].ID, p["voice"].ID, p["voice"].ID))
	var third applied
	mixed.json(t, &third)
	if len(third.Applied) != 1 || third.Applied[0] != p["voice"].ID || e.applier.count("area") != 1 {
		t.Errorf("only the new id applies, once: %s", mixed.Body.String())
	}

	detail := getScout(t, e, authtest.TokenT1Viewer, projHOS, id)
	for _, pr := range detail.Proposals {
		if !pr.Applied {
			t.Errorf("proposal %s (%s) is not marked applied", pr.ID, pr.Body)
		}
	}
	if !strings.Contains(string(detail.Report), `"languages"`) {
		t.Errorf("marking proposals applied dropped the report: %s", detail.Report)
	}
}

func TestScout_AC4_ApplyRefusesBadRequests(t *testing.T) {
	e := newEnv(t)
	id, p := finishedRun(t, e)
	path := "/v1/scout/" + id + "/apply"

	for name, tc := range map[string]struct {
		token, project, path, body string
		want                       int
	}{
		"unknown id":        {authtest.TokenT1Approver, projHOS, path, applyBody(p["staging"].ID, "sp-000000000000"), http.StatusUnprocessableEntity},
		"no ids":            {authtest.TokenT1Approver, projHOS, path, `{"proposalIds":[]}`, http.StatusUnprocessableEntity},
		"missing field":     {authtest.TokenT1Approver, projHOS, path, `{}`, http.StatusUnprocessableEntity},
		"qa":                {authtest.TokenT1QA, projHOS, path, applyBody(p["staging"].ID), http.StatusForbidden},
		"viewer":            {authtest.TokenT1Viewer, projHOS, path, applyBody(p["staging"].ID), http.StatusForbidden},
		"other project":     {authtest.TokenT1Admin, projLoom, path, applyBody(p["staging"].ID), http.StatusNotFound},
		"unknown run":       {authtest.TokenT1Approver, projHOS, "/v1/scout/nope/apply", applyBody("x"), http.StatusNotFound},
		"extra body fields": {authtest.TokenT1Approver, projHOS, path, `{"proposalIds":["x"],"all":true}`, http.StatusBadRequest},
	} {
		if rec := e.do(tc.token, tc.project, "POST", tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d (%s)", name, rec.Code, tc.want, rec.Body.String())
		}
	}
	if entries, _ := e.entries.List(context.Background(), projHOS); len(entries) != 0 || e.applier.calls != 0 {
		t.Errorf("a refused apply created %d entries and made %d applier calls", len(entries), e.applier.calls)
	}

	pending := startScout(t, e, "")
	if rec := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/scout/"+pending+"/apply", applyBody("x")); rec.Code != http.StatusConflict {
		t.Errorf("apply on a pending run: %d, want 409", rec.Code)
	}
}

func TestScout_AC4_ApplyKeepsProgressWhenAnApplierCallFails(t *testing.T) {
	e := newEnv(t)
	id, p := finishedRun(t, e)
	e.applier.fail = errors.New("db down")

	rec := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/scout/"+id+"/apply", applyBody(p["make run"].ID, p["staging"].ID))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "db down") {
		t.Fatalf("failing applier: %d %s", rec.Code, rec.Body.String())
	}
	e.applier.fail = nil
	rec = e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/scout/"+id+"/apply", applyBody(p["make run"].ID, p["staging"].ID))
	var out applied
	rec.json(t, &out)
	if rec.Code != http.StatusOK || len(out.Applied) != 1 || out.Applied[0] != p["staging"].ID {
		t.Errorf("retry applies only what was left: %d %s", rec.Code, rec.Body.String())
	}
	if entries, _ := e.entries.List(context.Background(), projHOS); len(entries) != 1 {
		t.Errorf("%d memory entries after the retry, want 1", len(entries))
	}
}

func TestScout_AC4_ApplySkipsWhatItCannotCreate(t *testing.T) {
	e := newEnv(t, func(c *memoryapi.Config) { c.Applier = nil })
	id := startScout(t, e, "")
	report := workerReport([]common.ScoutProposal{
		{Kind: "memory", Section: "made_up", Body: "bad section"},
		{Kind: "environment", Body: "staging"},
	}, nil)
	if err := e.runs.Update(context.Background(), projHOS, id, report); err != nil {
		t.Fatal(err)
	}
	d := getScout(t, e, authtest.TokenT1Viewer, projHOS, id)
	rec := e.do(authtest.TokenT1Approver, projHOS, "POST", "/v1/scout/"+id+"/apply", applyBody(d.Proposals[0].ID, d.Proposals[1].ID))
	var out applied
	rec.json(t, &out)
	if rec.Code != http.StatusOK || len(out.Applied) != 0 || len(out.Skipped) != 2 || out.Skipped[0].Reason != "invalid_section" || out.Skipped[1].Reason != "not_supported" {
		t.Errorf("skips: %d %s", rec.Code, rec.Body.String())
	}
}

func TestScout_EveryMountedRouteHasARoleRule(t *testing.T) {
	e := newEnv(t)
	var n int
	err := chi.Walk(e.router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		n++
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s is mounted but has no rule in pkg/lib/auth/routes.go", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 12 {
		t.Errorf("mounted %d routes, want the 12 of the ticket", n)
	}
}
