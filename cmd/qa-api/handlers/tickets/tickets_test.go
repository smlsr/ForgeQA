package tickets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
)

const (
	testdata = "../../../../pkg/lib/tickets/testdata/"
	passGate = "../../../../fixtures/data/tickets/gate/pass-01-retry-count-default-in-settings.md"
	project  = "p1"
)

type harness struct {
	t       *testing.T
	h       http.Handler
	store   *tickets.MemoryStore
	tracker *fakes.Tracker
	audit   *auth.MemoryAuditor
	routes  chi.Router
}

type option func(*Config)

func withoutTracker() option { return func(c *Config) { c.Tracker = nil } }

func newHarness(t *testing.T, opts ...option) *harness {
	t.Helper()
	h := &harness{t: t, store: tickets.NewMemoryStore(), tracker: fakes.NewTracker(), audit: &auth.MemoryAuditor{}}
	claims := func(context.Context) (common.Claims, bool) {
		return common.Claims{TenantID: "t1", Subject: "u-1", Roles: []common.Role{common.RoleQa}}, true
	}
	cfg := Config{
		Store: h.store, Claims: claims, Auditor: h.audit,
		Tracker: func(context.Context, string) (ports.Tracker, error) { return h.tracker, nil },
	}
	for _, o := range opts {
		o(&cfg)
	}
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.WithProject(req.Context(), project)))
		})
	})
	Mount(r, cfg)
	h.h, h.routes = r, r
	return h
}

type response struct {
	*httptest.ResponseRecorder
}

func (h *harness) do(method, path string, body any, headers ...string) response {
	h.t.Helper()
	var rd *bytes.Reader
	switch b := body.(type) {
	case nil:
		rd = bytes.NewReader(nil)
	case string:
		rd = bytes.NewReader([]byte(b))
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			h.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rd)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	return response{rec}
}

func (r response) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q is not a JSON object: %v", r.Body.String(), err)
	}
	return m
}

func (r response) want(t *testing.T, status int) map[string]any {
	t.Helper()
	if r.Code != status {
		t.Fatalf("status = %d, want %d; body: %s", r.Code, status, r.Body.String())
	}
	return r.json(t)
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (h *harness) createPass() string {
	h.t.Helper()
	res := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "pasted", "markdown": read(h.t, passGate)})
	return res.want(h.t, http.StatusCreated)["ref"].(string)
}

func TestTickets_AC1_PostPastedTicketIs201WithLocal1(t *testing.T) {
	h := newHarness(t)
	res := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "pasted", "markdown": read(t, testdata+"pasted-ticket.md")})
	body := res.want(t, http.StatusCreated)
	if body["ref"] != "LOCAL-1" || body["source"] != "pasted" {
		t.Errorf("ref %v source %v", body["ref"], body["source"])
	}
	if loc := res.Header().Get("Location"); loc != "/v1/tickets/LOCAL-1" {
		t.Errorf("Location = %q", loc)
	}
	if res.Header().Get("ETag") == "" {
		t.Error("no ETag")
	}
	payload := body["payload"].(map[string]any)
	if payload["why"] == "" || payload["what"] == "" {
		t.Errorf("why/what: %v / %v", payload["why"], payload["what"])
	}
	acs := payload["acceptanceCriteria"].([]any)
	if len(acs) != 3 || acs[2].(map[string]any)["kind"] != "negative" || acs[0].(map[string]any)["kind"] != "happy" {
		t.Errorf("acceptance criteria: %v", acs)
	}
	if payload["environment"] == nil || payload["nfrs"] == nil {
		t.Errorf("sections in the markdown must be present: %v", payload)
	}
	for _, absent := range []string{"featureFlag", "releaseNotes", "userInterface", "logging", "metrics", "technicalDetails"} {
		if payload[absent] != nil {
			t.Errorf("%s must be null where the markdown has none, got %v", absent, payload[absent])
		}
	}
	if raw := body["raw"].(string); !strings.Contains(raw, "HOS-42") {
		t.Error("raw text not kept")
	}
	second := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "pasted", "markdown": read(t, testdata+"pasted-ticket.md")})
	if second.want(t, http.StatusCreated)["ref"] != "LOCAL-2" {
		t.Error("second local ticket must be LOCAL-2")
	}
}

func TestTickets_AC1_PostValidation(t *testing.T) {
	h := newHarness(t)
	md := read(t, passGate)
	cases := map[string]struct {
		body   any
		status int
		code   string
	}{
		"unknown source":   {map[string]any{"source": "pr", "markdown": md}, 400, "bad_request"},
		"no body":          {"", 400, "bad_request"},
		"unknown field":    {map[string]any{"source": "pasted", "markdown": md, "colour": "red"}, 400, "bad_request"},
		"nothing to parse": {map[string]any{"source": "pasted"}, 400, "bad_request"},
		"two inputs":       {map[string]any{"source": "pasted", "markdown": md, "json": map[string]any{}}, 400, "bad_request"},
		"bad jira key":     {map[string]any{"source": "pasted", "markdown": md, "jiraKey": "nope"}, 400, "bad_request"},
		"unparsable":       {map[string]any{"source": "pasted", "markdown": "just words"}, 422, "unprocessable"},
		"schema violation": {map[string]any{"source": "api", "json": map[string]any{
			"summary": "s", "why": "w", "what": "x", "releaseNotes": map[string]any{"title": "t", "description": strings.Repeat("x", 300), "audience": "both", "visibility": "silent"},
			"acceptanceCriteria": []any{map[string]any{"id": "AC-1", "kind": "happy", "text": "Given a, when b, then c."}}}}, 422, "unprocessable"},
	}
	for name, c := range cases {
		res := h.do(http.MethodPost, "/v1/tickets", c.body)
		if res.Code != c.status {
			t.Errorf("%s: status %d, want %d (%s)", name, res.Code, c.status, res.Body.String())
			continue
		}
		if got := res.json(t)["code"]; got != c.code {
			t.Errorf("%s: code %v, want %s", name, got, c.code)
		}
	}
	if _, _, err := h.store.List(context.Background(), project, tickets.ListFilter{}); err != nil {
		t.Fatal(err)
	}
	if recs, _, _ := h.store.List(context.Background(), project, tickets.ListFilter{}); len(recs) != 0 {
		t.Errorf("a refused request stored %d tickets", len(recs))
	}
}

func TestTickets_AC1_JiraKeyAndReposAndFile(t *testing.T) {
	h := newHarness(t)
	res := h.do(http.MethodPost, "/v1/tickets", map[string]any{
		"source": "file", "file": map[string]any{"name": "t.md", "content": read(t, passGate)},
		"jiraKey": "FQA-77", "repos": []string{"https://x/a", "https://x/b"},
	})
	body := res.want(t, http.StatusCreated)
	if body["ref"] != "FQA-77" || body["jiraKey"] != "FQA-77" {
		t.Errorf("ref %v jiraKey %v", body["ref"], body["jiraKey"])
	}
	payload := body["payload"].(map[string]any)
	if payload["key"] != "FQA-77" || payload["forgeRepo"] != "https://x/a" {
		t.Errorf("payload key %v forgeRepo %v", payload["key"], payload["forgeRepo"])
	}
	if ws, _ := body["warnings"].([]any); len(ws) != 1 || ws[0].(map[string]any)["code"] != "repos_ignored" {
		t.Errorf("warnings: %v", body["warnings"])
	}
	dup := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "pasted", "markdown": read(t, passGate), "jiraKey": "FQA-77"})
	if dup.want(t, http.StatusConflict)["code"] != "conflict" {
		t.Error("a second ticket with the same Jira key must be a 409")
	}
	if got := h.do(http.MethodGet, "/v1/tickets/FQA-77", nil).want(t, 200)["ref"]; got != "FQA-77" {
		t.Errorf("get by key: %v", got)
	}
}

func jsonTicket(t *testing.T, tempID string) json.RawMessage {
	t.Helper()
	var file struct {
		Tickets []json.RawMessage `json:"tickets"`
	}
	if err := json.Unmarshal([]byte(read(t, testdata+"jira-tickets.example.json")), &file); err != nil {
		t.Fatal(err)
	}
	for _, raw := range file.Tickets {
		if strings.Contains(string(raw), `"tempId": "`+tempID+`"`) {
			return raw
		}
	}
	t.Fatalf("no ticket %s", tempID)
	return nil
}

func TestTickets_AC2_PostJSONStoresTheNormalizedPayload(t *testing.T) {
	h := newHarness(t)
	raw := jsonTicket(t, "PRD-01")
	res := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "api", "json": raw})
	body := res.want(t, http.StatusCreated)

	var want common.Ticket
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	want.Source = common.TicketSourceApi
	wantJSON, _ := json.Marshal(tickets.Normalize(want))
	gotJSON, _ := json.Marshal(body["payload"])
	var a, b any
	_ = json.Unmarshal(wantJSON, &a)
	_ = json.Unmarshal(gotJSON, &b)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("stored payload differs from the normalized JSON\ngot:  %s\nwant: %s", gotJSON, wantJSON)
	}

	rendered := tickets.Render(want)
	again, _, err := tickets.Parse(common.TicketSourceApi, []byte(rendered))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, tickets.Normalize(want)) {
		t.Error("Render does not re-parse to an equal payload")
	}
}

func putJSON(t *testing.T, h *harness, ref string, body any, headers ...string) response {
	t.Helper()
	return h.do(http.MethodPut, "/v1/tickets/"+ref, body, headers...)
}

func TestTickets_AC3_PutStrictShortWhyIs422AndUnchanged(t *testing.T) {
	h := newHarness(t)
	ref := h.createPass()
	before := h.do(http.MethodGet, "/v1/tickets/"+ref, nil).want(t, 200)

	res := putJSON(t, h, ref, map[string]any{"why": "three short words", "strict": true})
	body := res.want(t, http.StatusUnprocessableEntity)
	if body["code"] != "gate_failed" {
		t.Errorf("code = %v", body["code"])
	}
	missing := body["missing"].([]any)
	if len(missing) != 1 {
		t.Fatalf("missing = %v", missing)
	}
	m := missing[0].(map[string]any)
	if m["field"] != "why" || m["kind"] != "malformed" || m["expected"] != "40–150 words" || m["found"] != "3 words" {
		t.Errorf("missing[0] = %v", m)
	}

	after := h.do(http.MethodGet, "/v1/tickets/"+ref, nil).want(t, 200)
	if !reflect.DeepEqual(before["payload"], after["payload"]) || before["updatedAt"] != after["updatedAt"] || after["gateStatus"] != "pass" {
		t.Error("a refused strict PUT must leave the stored ticket unchanged")
	}
}

func TestTickets_AC3_PutLenientIs200WithGateFail(t *testing.T) {
	h := newHarness(t)
	ref := h.createPass()
	res := putJSON(t, h, ref, map[string]any{"why": "three short words", "strict": false})
	body := res.want(t, http.StatusOK)
	if body["gateStatus"] != "fail" {
		t.Errorf("gateStatus = %v", body["gateStatus"])
	}
	if body["payload"].(map[string]any)["why"] != "three short words" {
		t.Error("the lenient PUT must store the new why")
	}
	gate := body["gate"].(map[string]any)
	if gate["passed"] != false || gate["missing"].(float64) != 1 {
		t.Errorf("gate summary = %v", gate)
	}
	if raw := body["raw"].(string); !strings.Contains(raw, "three short words") {
		t.Error("raw text must follow the edit")
	}
	if got := h.do(http.MethodGet, "/v1/tickets?gateStatus=fail", nil).want(t, 200)["items"].([]any); len(got) != 1 {
		t.Errorf("gateStatus=fail lists %d tickets", len(got))
	}
	fixed := putJSON(t, h, ref, map[string]any{"why": strings.Repeat("because ", 45), "strict": true})
	if fixed.want(t, 200)["gateStatus"] != "pass" {
		t.Error("a PUT that fixes the why must pass the gate again")
	}
}

func TestTickets_AC3_PutIfMatchAndErrors(t *testing.T) {
	h := newHarness(t)
	ref := h.createPass()
	get := h.do(http.MethodGet, "/v1/tickets/"+ref, nil)
	etag := get.Header().Get("ETag")
	get.want(t, 200)

	ok := putJSON(t, h, ref, map[string]any{"notes": "first"}, "If-Match", etag)
	ok.want(t, 200)
	stale := putJSON(t, h, ref, map[string]any{"notes": "second"}, "If-Match", etag)
	if stale.want(t, http.StatusConflict)["code"] != "conflict" {
		t.Error("a stale If-Match must be a 409")
	}
	if putJSON(t, h, ref, map[string]any{"notes": "x"}, "If-Match", "garbage").Code != 400 {
		t.Error("an unreadable If-Match must be a 400")
	}
	if putJSON(t, h, "NOPE-1", map[string]any{"notes": "x"}).Code != 404 {
		t.Error("an unknown ref must be a 404")
	}
	if putJSON(t, h, ref, map[string]any{"colour": "x"}).Code != 422 {
		t.Error("an unknown field must be a 422")
	}
	if putJSON(t, h, ref, map[string]any{"key": "X-1"}).Code != 422 {
		t.Error("an immutable field must be a 422")
	}
	if putJSON(t, h, ref, map[string]any{"strict": "yes"}).Code != 400 {
		t.Error("a non-boolean strict must be a 400")
	}
	if putJSON(t, h, ref, map[string]any{"releaseNotes": map[string]any{"title": "t", "description": strings.Repeat("x", 300), "audience": "both", "visibility": "silent"}}).Code != 422 {
		t.Error("a payload that breaks schemas/ticket.json must be a 422")
	}
	if got := h.do(http.MethodGet, "/v1/tickets/"+ref, nil).want(t, 200)["payload"].(map[string]any)["notes"]; got != "first" {
		t.Errorf("notes = %v", got)
	}
}

const taggedMarkdown = `# T-9 — tagged criteria

## Why
Support agents lose time when the default retry value is not visible in the settings page, so they open a ticket for every failed call. Showing the default and letting an admin change it removes that ticket volume, keeps behaviour consistent across tenants and gives the team a way to reason about failures without reading the code. The change is small but it affects every customer on the voice platform every day.

## What
Add a retry-count row to the settings page.

## Acceptance Criteria
- [ ] AC-1: Given the settings page, when an admin opens it, then the row shows 30.
- [ ] AC-2 (negative): Given retry-count 0, when the admin saves, then the API answers 422.
- [ ] AC-3 (declined): Given a, when b, then c.
- [ ] AC-4: Given a, when b, then d.
- [ ] AC-5 (edge, proposed): Given a, when b, then e.
`

func TestTickets_AC4_DeclinedAndProposedAreKeptAndNumbersNotReused(t *testing.T) {
	h := newHarness(t)
	created := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "pasted", "markdown": taggedMarkdown}).want(t, 201)
	acs := created["payload"].(map[string]any)["acceptanceCriteria"].([]any)
	if len(acs) != 5 {
		t.Fatalf("kept %d criteria", len(acs))
	}
	tagsOf := func(i int) any { return acs[i].(map[string]any)["tags"] }
	if !reflect.DeepEqual(tagsOf(2), []any{"declined"}) || !reflect.DeepEqual(tagsOf(4), []any{"proposed"}) {
		t.Errorf("tags: %v %v", tagsOf(2), tagsOf(4))
	}
	if got := created["gate"].(map[string]any)["passed"]; got != true {
		t.Errorf("the gate counts only untagged criteria: %v", created["gate"])
	}

	res := putJSON(t, h, "LOCAL-1", map[string]any{"acceptanceCriteria": []any{
		map[string]any{"id": "AC-1"}, map[string]any{"id": "AC-2"}, map[string]any{"id": "AC-4"},
		map[string]any{"text": "Given x, when y, then z.", "kind": "edge"},
	}})
	body := res.want(t, 200)
	got := body["payload"].(map[string]any)["acceptanceCriteria"].([]any)
	var ids []string
	for _, a := range got {
		ids = append(ids, a.(map[string]any)["id"].(string))
	}
	if !reflect.DeepEqual(ids, []string{"AC-1", "AC-2", "AC-3", "AC-4", "AC-5", "AC-6"}) {
		t.Errorf("ids after PUT = %v, want the new criterion to be AC-6", ids)
	}
}

func TestTickets_AC5_PostJiraADFMatchesTheMarkdownFixture(t *testing.T) {
	h := newHarness(t)
	adf := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "jira", "json": json.RawMessage(read(t, testdata+"hos-42.adf.json")), "jiraKey": "HOS-42"}).want(t, 201)
	md := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "pasted", "markdown": read(t, testdata+"hos-42.md")}).want(t, 201)

	pa, pm := adf["payload"].(map[string]any), md["payload"].(map[string]any)
	if !reflect.DeepEqual(pa["acceptanceCriteria"], pm["acceptanceCriteria"]) || pa["why"] != pm["why"] || !reflect.DeepEqual(pa["nfrs"], pm["nfrs"]) {
		t.Errorf("ADF and markdown fixtures differ\nadf: %v\nmd:  %v", pa, pm)
	}
	if adf["ref"] != "HOS-42" || md["ref"] != "LOCAL-1" {
		t.Errorf("refs %v %v", adf["ref"], md["ref"])
	}
}

func TestTickets_AC6_ListPaginatesAndFilters(t *testing.T) {
	h := newHarness(t)
	for range 3 {
		h.createPass()
	}
	h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "api", "json": jsonTicket(t, "PRD-01")}).want(t, 201)

	first := h.do(http.MethodGet, "/v1/tickets?limit=3", nil).want(t, 200)
	items := first["items"].([]any)
	if len(items) != 3 || first["nextCursor"] == nil {
		t.Fatalf("page 1: %d items, next %v", len(items), first["nextCursor"])
	}
	second := h.do(http.MethodGet, "/v1/tickets?limit=3&cursor="+first["nextCursor"].(string), nil).want(t, 200)
	if len(second["items"].([]any)) != 1 || second["nextCursor"] != nil {
		t.Errorf("page 2: %v", second)
	}
	if got := h.do(http.MethodGet, "/v1/tickets?source=api", nil).want(t, 200)["items"].([]any); len(got) != 1 {
		t.Errorf("source=api: %d", len(got))
	}
	if got := h.do(http.MethodGet, "/v1/tickets?gateStatus=pass", nil).want(t, 200)["items"].([]any); len(got) != 4 {
		t.Errorf("gateStatus=pass: %d", len(got))
	}
	row := items[0].(map[string]any)
	if row["ref"] != "LOCAL-1" || row["summary"] == "" || row["gateStatus"] != "pass" {
		t.Errorf("row: %v", row)
	}
	for _, q := range []string{"?gateStatus=maybe", "?source=nope", "?limit=0"} {
		if h.do(http.MethodGet, "/v1/tickets"+q, nil).Code != 400 {
			t.Errorf("%s must be a 400", q)
		}
	}
	empty := newHarness(t).do(http.MethodGet, "/v1/tickets", nil).want(t, 200)
	if items, ok := empty["items"].([]any); !ok || len(items) != 0 {
		t.Errorf("an empty project lists %v, want []", empty["items"])
	}
}

func TestTickets_AC6_GetReturnsPayloadRawGateStepsAndRuns(t *testing.T) {
	h := newHarness(t)
	ref := h.createPass()
	h.store.SeedRun(project, ref, tickets.RunInfo{ID: "r-1", Pass: 1, Mode: "fresh", Status: "passed"})
	h.store.SeedSteps(project, ref, tickets.StepsInfo{ID: "s-1", Revision: 2, Status: "accepted"})

	body := h.do(http.MethodGet, "/v1/tickets/"+ref, nil).want(t, 200)
	if body["raw"] == "" || body["payload"] == nil {
		t.Error("payload and raw must be present")
	}
	if g := body["gate"].(map[string]any); g["status"] != "pass" || g["passed"] != true {
		t.Errorf("gate = %v", g)
	}
	if s := body["stepsRevision"].(map[string]any); s["revision"].(float64) != 2 {
		t.Errorf("stepsRevision = %v", s)
	}
	if runs := body["runs"].([]any); len(runs) != 1 || runs[0].(map[string]any)["id"] != "r-1" {
		t.Errorf("runs = %v", runs)
	}
	bare := newHarness(t)
	bref := bare.createPass()
	b := bare.do(http.MethodGet, "/v1/tickets/"+bref, nil).want(t, 200)
	if b["stepsRevision"] != nil || len(b["runs"].([]any)) != 0 {
		t.Errorf("no steps and no runs: %v %v", b["stepsRevision"], b["runs"])
	}
	if bare.do(http.MethodGet, "/v1/tickets/LOCAL-99", nil).Code != 404 {
		t.Error("unknown ref must be a 404")
	}
}

func TestTickets_AC6_GateReadsStageOutputsOrFallsBackToStructural(t *testing.T) {
	h := newHarness(t)
	ref := h.createPass()
	fallback := h.do(http.MethodGet, "/v1/tickets/"+ref+"/gate", nil).want(t, 200)
	if fallback["completenessSource"] != "structural" || fallback["acAssessment"] != nil || fallback["completeness"].(map[string]any)["passed"] != true {
		t.Errorf("fallback: %v", fallback)
	}

	s1, _ := json.Marshal(common.CompletenessReport{Passed: false, Score: 0.5, Missing: []common.MissingField{{Field: "why", Kind: "malformed", Expected: "40–150 words", Found: "9 words"}}})
	s2, _ := json.Marshal(common.AcAssessment{Passed: true, Mean: 4.2, PerAC: []common.AcAssessmentItem{{ACID: "AC-1", Verdict: "ok"}}})
	h.store.SeedStage(project, ref, tickets.StageOutput{RunID: "r-9", Stage: common.StageS01, Status: "passed", Output: s1})
	h.store.SeedStage(project, ref, tickets.StageOutput{RunID: "r-9", Stage: common.StageS02, Status: "passed", Output: s2})
	staged := h.do(http.MethodGet, "/v1/tickets/"+ref+"/gate", nil).want(t, 200)
	if staged["completenessSource"] != "stage" || staged["runId"] != "r-9" || staged["completeness"].(map[string]any)["passed"] != false {
		t.Errorf("staged: %v", staged)
	}
	if as := staged["acAssessment"].(map[string]any); as["mean"].(float64) != 4.2 {
		t.Errorf("acAssessment: %v", as)
	}
	if h.do(http.MethodGet, "/v1/tickets/NOPE-1/gate", nil).Code != 404 {
		t.Error("unknown ref must be a 404")
	}
}

func TestTickets_AC6_LinkJiraToAnExistingIssue(t *testing.T) {
	h := newHarness(t)
	ref := h.createPass()
	h.tracker.OnGetIssue("FQA-5", common.RawIssue{Summary: "linked"})
	res := h.do(http.MethodPost, "/v1/tickets/"+ref+"/link-jira", map[string]any{"jiraKey": "FQA-5"})
	body := res.want(t, 200)
	if body["jiraKey"] != "FQA-5" || body["created"] != false || len(body["replayed"].([]any)) != 0 {
		t.Errorf("body = %v", body)
	}
	got := h.do(http.MethodGet, "/v1/tickets/FQA-5", nil).want(t, 200)
	if got["ref"] != ref || got["jiraKey"] != "FQA-5" || got["payload"].(map[string]any)["key"] != "FQA-5" {
		t.Errorf("after link: %v", got)
	}
	events := h.audit.Events()
	if len(events) != 1 || events[0].Action != ActionLinkJira || events[0].Actor != "u-1" || events[0].TenantID != "t1" ||
		events[0].ProjectID != project || events[0].Payload["jiraKey"] != "FQA-5" {
		t.Errorf("audit = %+v", events)
	}

	again := h.do(http.MethodPost, "/v1/tickets/"+ref+"/link-jira", map[string]any{"jiraKey": "FQA-5"})
	again.want(t, 200)
	other := h.do(http.MethodPost, "/v1/tickets/"+ref+"/link-jira", map[string]any{"jiraKey": "FQA-6"})
	if other.want(t, 409)["code"] != "conflict" {
		t.Error("a ticket linked to another key must be a 409")
	}
	if h.do(http.MethodPost, "/v1/tickets/"+ref+"/link-jira", map[string]any{"create": true}).Code != 409 {
		t.Error("create on a linked ticket must be a 409")
	}
}

func TestTickets_AC6_LinkJiraErrors(t *testing.T) {
	h := newHarness(t)
	ref := h.createPass()
	link := func(h *harness, ref string, body any) response {
		return h.do(http.MethodPost, "/v1/tickets/"+ref+"/link-jira", body)
	}
	if link(h, ref, map[string]any{"jiraKey": "FQA-404"}).want(t, 404)["code"] != "not_found" {
		t.Error("an unknown Jira issue must be a 404")
	}
	if link(h, "LOCAL-77", map[string]any{"jiraKey": "FQA-5"}).Code != 404 {
		t.Error("an unknown ticket must be a 404")
	}
	for name, body := range map[string]any{"neither": map[string]any{}, "both": map[string]any{"jiraKey": "FQA-1", "create": true}, "bad key": map[string]any{"jiraKey": "x"}, "unknown field": map[string]any{"create": true, "x": 1}} {
		if link(h, ref, body).Code != 400 {
			t.Errorf("%s must be a 400", name)
		}
	}
	bare := newHarness(t, withoutTracker())
	bref := bare.createPass()
	nc := link(bare, bref, map[string]any{"create": true}).want(t, 409)
	if nc["code"] != "tracker_not_connected" {
		t.Errorf("code = %v", nc["code"])
	}
	if got := bare.do(http.MethodGet, "/v1/tickets/"+bref, nil).want(t, 200)["jiraKey"]; got != nil {
		t.Errorf("a refused link must leave the ticket unlinked, jiraKey = %v", got)
	}
	failing := newHarness(t)
	fref := failing.createPass()
	failing.tracker.FailWith("CreateIssue", http.ErrHandlerTimeout)
	if got := link(failing, fref, map[string]any{"create": true}).want(t, 502)["code"]; got != "tracker_unavailable" {
		t.Errorf("code = %v", got)
	}
}

func TestTickets_AC6_LinkJiraCreateAndWriteBackReplaysStoredOutputs(t *testing.T) {
	h := newHarness(t)
	ref := h.createPass()
	s1, _ := json.Marshal(common.CompletenessReport{Passed: true, Score: 1})
	s2, _ := json.Marshal(common.AcAssessment{Passed: true, Mean: 4.5, PerAC: []common.AcAssessmentItem{{ACID: "AC-1", Verdict: "ok"}}})
	h.store.SeedStage(project, ref, tickets.StageOutput{RunID: "r-1", Stage: common.StageS01, Output: s1})
	h.store.SeedStage(project, ref, tickets.StageOutput{RunID: "r-1", Stage: common.StageS02, Output: s2})
	steps, _ := json.Marshal(common.TestStepSet{Revision: 1, Steps: []common.Step{{ID: "st-1", ACID: "AC-1", Order: 1, Action: "open the settings page", Expected: "the row shows 30", Kind: common.StepKindManual}}})
	h.store.SeedSteps(project, ref, tickets.StepsInfo{ID: "ss-1", Revision: 1, Status: "accepted", Body: steps})

	body := h.do(http.MethodPost, "/v1/tickets/"+ref+"/link-jira", map[string]any{"create": true, "writeBack": true}).want(t, 200)
	key := body["jiraKey"].(string)
	if body["created"] != true || key == "" {
		t.Fatalf("body = %v", body)
	}
	if got := body["replayed"].([]any); !reflect.DeepEqual(got, []any{"gate", "labels", "steps"}) {
		t.Errorf("replayed = %v", got)
	}
	issue, err := h.tracker.GetIssue(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(issue.Labels, "qa:gate-pass") {
		t.Errorf("labels = %v", issue.Labels)
	}
	comments, _ := h.tracker.ListComments(context.Background(), key, time.Time{})
	var gateBody, stepsBody string
	for _, c := range comments {
		switch c.Marker {
		case MarkerGate:
			gateBody = c.Body
		case MarkerSteps:
			stepsBody = c.Body
		}
	}
	if !strings.Contains(gateBody, "gate: pass") || !strings.Contains(gateBody, "AC-1: ok") || !strings.Contains(stepsBody, "open the settings page -> the row shows 30") {
		t.Errorf("gate comment %q steps comment %q", gateBody, stepsBody)
	}
	if !strings.Contains(issue.Description, "## Acceptance Criteria") {
		t.Errorf("created issue description is not the rendered ticket: %q", issue.Description)
	}

	h2 := newHarness(t)
	ref2 := h2.createPass()
	h2.tracker.OnGetIssue("FQA-8", common.RawIssue{})
	res := h2.do(http.MethodPost, "/v1/tickets/"+ref2+"/link-jira", map[string]any{"jiraKey": "FQA-8", "writeBack": true}).want(t, 200)
	if len(res["replayed"].([]any)) != 0 {
		t.Errorf("nothing stored, nothing to replay: %v", res["replayed"])
	}
	h3 := newHarness(t)
	ref3 := h3.createPass()
	h3.store.SeedStage(project, ref3, tickets.StageOutput{RunID: "r-1", Stage: common.StageS01, Output: s1})
	h3.tracker.FailWith("UpsertComment", http.ErrHandlerTimeout)
	partial := h3.do(http.MethodPost, "/v1/tickets/"+ref3+"/link-jira", map[string]any{"create": true, "writeBack": true}).want(t, 200)
	if partial["writeBackError"] == nil || partial["jiraKey"] == "" {
		t.Errorf("a failed replay is reported next to the link: %v", partial)
	}
}

// flakyStore fails the first failUpdates calls to Update.
type flakyStore struct {
	tickets.Store
	failUpdates int
	updates     int
}

func (f *flakyStore) Update(ctx context.Context, projectID, ref string, ifMatch *time.Time, mutate func(*tickets.Record) error) (tickets.Record, error) {
	f.updates++
	if f.updates <= f.failUpdates {
		return tickets.Record{}, errors.New("store unavailable")
	}
	return f.Store.Update(ctx, projectID, ref, ifMatch, mutate)
}

func issueCount(t *testing.T, h *harness) int {
	t.Helper()
	found, err := h.tracker.Search(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	return len(found)
}

func TestTickets_AC6_LinkJiraCreateRetryAfterFailedStoreUpdateMakesNoSecondIssue(t *testing.T) {
	h := newHarness(t)
	flaky := &flakyStore{Store: h.store, failUpdates: linkAttempts}
	h2 := newHarness(t, func(c *Config) { c.Store = flaky })
	h2.store, h2.tracker = h.store, h.tracker
	ref := h2.createPass()
	link := func() response {
		return h2.do(http.MethodPost, "/v1/tickets/"+ref+"/link-jira", map[string]any{"create": true})
	}

	if got := link().Code; got != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 when the link cannot be stored", got)
	}
	if got := issueCount(t, h2); got != 1 {
		t.Fatalf("issues after the failed call = %d, want 1", got)
	}
	rec, _ := h.store.Get(context.Background(), project, ref)
	if rec.JiraKey != "" {
		t.Fatalf("ticket is linked to %q although the store failed", rec.JiraKey)
	}

	body := link().want(t, http.StatusOK)
	if got := issueCount(t, h2); got != 1 {
		t.Errorf("issues after the retry = %d, want 1 (the orphan is adopted, not duplicated)", got)
	}
	rec, _ = h.store.Get(context.Background(), project, ref)
	if rec.JiraKey == "" || rec.JiraKey != body["jiraKey"] || body["created"] != false {
		t.Errorf("stored key %q, body %v", rec.JiraKey, body)
	}
}

func TestTickets_AC6_LinkJiraCreateRetriesTheStoreUpdate(t *testing.T) {
	h := newHarness(t)
	flaky := &flakyStore{Store: h.store, failUpdates: linkAttempts - 1}
	h2 := newHarness(t, func(c *Config) { c.Store = flaky })
	h2.store, h2.tracker = h.store, h.tracker
	ref := h2.createPass()
	body := h2.do(http.MethodPost, "/v1/tickets/"+ref+"/link-jira", map[string]any{"create": true}).want(t, http.StatusOK)
	if body["created"] != true || issueCount(t, h2) != 1 {
		t.Errorf("a transient store failure must still link the one created issue: %v", body)
	}
}

func TestTickets_AC6_EveryRouteHasARoleRule(t *testing.T) {
	h := newHarness(t)
	var walked int
	err := chi.Walk(h.routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		walked++
		rule, ok := auth.Routes.Lookup(method, route)
		if !ok || !rule.Project || len(rule.Roles) == 0 {
			t.Errorf("%s %s has no project-scoped role rule", method, route)
		}
		if method == http.MethodGet && !rule.Allows([]common.Role{common.RoleViewer}) {
			t.Errorf("%s %s must be readable by a viewer", method, route)
		}
		if method != http.MethodGet && rule.Allows([]common.Role{common.RoleViewer}) {
			t.Errorf("%s %s must not be open to a viewer", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if walked != 6 {
		t.Errorf("mounted %d routes, want 6", walked)
	}
}

func TestTickets_AC6_MountWithoutAStoreMountsNothing(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, Config{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tickets", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestTickets_AC6_RequestWithoutAProjectIs400(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, Config{Store: tickets.NewMemoryStore()})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tickets", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestTickets_AC6_TemplateConfigChangesTheGate(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Template = func(context.Context, string) (tickets.Options, tickets.GateOptions) {
			return tickets.Options{}, tickets.GateOptions{Environments: []string{"moonbase-staging"}}
		}
	})
	md := strings.Replace(read(t, passGate), "local-compose", "moonbase-staging", 1)
	body := h.do(http.MethodPost, "/v1/tickets", map[string]any{"source": "pasted", "markdown": md}).want(t, 201)
	if body["gateStatus"] != "pass" {
		t.Errorf("a project environment from the template config must pass: %v", body["gate"])
	}
	plain := newHarness(t).do(http.MethodPost, "/v1/tickets", map[string]any{"source": "pasted", "markdown": md}).want(t, 201)
	if plain["gateStatus"] != "fail" {
		t.Errorf("without the template config the same ticket fails: %v", plain["gate"])
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
