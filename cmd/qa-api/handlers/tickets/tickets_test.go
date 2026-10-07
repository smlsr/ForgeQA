package tickets_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/tickets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const projectID = "p-hos"

func repoFile(t *testing.T, rel ...string) []byte {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
	b, err := os.ReadFile(filepath.Join(append([]string{root}, rel...)...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type env struct {
	t       *testing.T
	store   *tickets.MemoryStore
	tracker *fakes.Tracker
	srv     http.Handler
	clock   time.Time
	project string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, clock: time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC), project: projectID, tracker: fakes.NewTracker()}
	e.store = tickets.NewMemoryStore(func() time.Time { e.clock = e.clock.Add(time.Second); return e.clock })
	e.srv = e.mount(tickets.Config{
		Store: e.store,
		Tracker: func(context.Context, common.Claims, string) (ports.Tracker, error) {
			return e.tracker, nil
		},
	})
	return e
}

func (e *env) mount(cfg tickets.Config) http.Handler {
	cfg.Claims = func(context.Context) (common.Claims, bool) {
		return common.Claims{TenantID: "t1", Subject: "u-qa", Roles: []common.Role{common.RoleQa}}, true
	}
	cfg.Project = func(ctx context.Context) string { return e.project }
	r := chi.NewRouter()
	tickets.Mount(r, cfg)
	return r
}

func (e *env) do(method, target string, body any, hdr ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd *strings.Reader
	switch b := body.(type) {
	case nil:
		rd = strings.NewReader("")
	case string:
		rd = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, target, rd)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

func (e *env) createPasted(md string) tickets.TicketView {
	e.t.Helper()
	rec := e.do("POST", "/v1/tickets", map[string]any{"source": "pasted", "markdown": md})
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	return decode[tickets.TicketView](e.t, rec)
}

func goodMarkdown(why string) string {
	return "# T-1 — Retry count\nIssue Type: Story\n\n## Why\n" + why + "\n\n## What\nAdd a retry-count row to the settings page.\n\n" +
		"## Acceptance Criteria\n- [ ] AC-1: Given the settings page, when an admin opens it, then the retry-count row shows 30.\n" +
		"- [ ] AC-2 (negative): Given retry-count 0, when the admin saves, then the API answers 422.\n" +
		"- [ ] AC-3 (declined): Given a, when b, then c.\n- [ ] AC-4: Given d, when e, then f.\n- [ ] AC-5 (proposed): Given g, when h, then i.\n\n## Environment\nlocal-compose\n"
}

var longWhy = strings.TrimSpace(strings.Repeat("Support agents lose time when the default is not visible. ", 6))

func TestTickets_AC1_postPastedGivesLocal1(t *testing.T) {
	e := newEnv(t)
	rec := e.do("POST", "/v1/tickets", map[string]any{"source": "pasted", "markdown": string(repoFile(t, "examples", "pasted-ticket.md"))})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	v := decode[tickets.TicketView](t, rec)
	if v.Ref != "LOCAL-1" || v.Source != common.TicketSourcePasted || v.JiraKey != nil {
		t.Errorf("ref %q source %q jiraKey %v", v.Ref, v.Source, v.JiraKey)
	}
	if rec.Header().Get("Location") != "/v1/tickets/LOCAL-1" || rec.Header().Get("ETag") == "" {
		t.Errorf("headers %v", rec.Header())
	}
	p := v.Payload
	if p.Why == "" || p.What == "" || len(p.AcceptanceCriteria) != 3 || p.AcceptanceCriteria[2].Kind != common.AcKindNegative {
		t.Errorf("payload %+v", p)
	}
	var raw map[string]map[string]json.RawMessage
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	for _, k := range []string{"environment", "outOfScope", "nfrs"} {
		if _, ok := raw["payload"][k]; !ok {
			t.Errorf("payload.%s is in the markdown and must be present", k)
		}
	}
	for _, k := range []string{"technicalDetails", "featureFlag", "releaseNotes", "userInterface", "logging", "metrics", "dependenciesRisks"} {
		if _, ok := raw["payload"][k]; ok {
			t.Errorf("payload.%s is not in the markdown and must be absent (null)", k)
		}
	}
	if again := e.do("POST", "/v1/tickets", map[string]any{"source": "pasted", "markdown": goodMarkdown(longWhy)}); decode[tickets.TicketView](t, again).Ref != "LOCAL-2" {
		t.Errorf("the second local ticket is LOCAL-2: %s", again.Body.String())
	}
}

func TestTickets_AC2_postJSONStoresTheNormalizedPayload(t *testing.T) {
	e := newEnv(t)
	var doc struct {
		Tickets []json.RawMessage `json:"tickets"`
	}
	if err := json.Unmarshal(repoFile(t, "FORGEQA", "jira", "forge-qa-jira-tickets.example.json"), &doc); err != nil {
		t.Fatal(err)
	}
	rec := e.do("POST", "/v1/tickets", map[string]any{"source": "api", "json": json.RawMessage(doc.Tickets[0])})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	v := decode[tickets.TicketView](t, rec)
	var want common.Ticket
	if err := json.Unmarshal(doc.Tickets[0], &want); err != nil {
		t.Fatal(err)
	}
	want.Source = common.TicketSourceApi
	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(v.Payload)
	if string(wantJSON) != string(gotJSON) {
		t.Errorf("stored payload differs from the normalized JSON\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
	if v.Payload.TempID != "PRD-01" || len(v.Payload.AcceptanceCriteria) != 4 || v.Payload.FeatureFlag == nil {
		t.Errorf("payload %+v", v.Payload)
	}
	got := e.do("GET", "/v1/tickets/LOCAL-1", nil)
	if got.Code != http.StatusOK {
		t.Fatalf("get %d", got.Code)
	}
	detail := decode[tickets.DetailView](t, got)
	if !strings.HasPrefix(detail.Raw, "{") {
		t.Errorf("raw keeps the input text: %.40q", detail.Raw)
	}
}

func TestTickets_AC3_putStrictRefusesAndLenientSaves(t *testing.T) {
	e := newEnv(t)
	created := e.createPasted(goodMarkdown(longWhy))
	if created.GateStatus != tickets.GatePass {
		t.Fatalf("the fixture ticket must pass the gate: %+v", created)
	}
	before := e.do("GET", "/v1/tickets/LOCAL-1", nil).Body.String()

	rec := e.do("PUT", "/v1/tickets/LOCAL-1", map[string]any{"why": "Agents want retry.", "strict": true})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("strict: %d %s", rec.Code, rec.Body.String())
	}
	body := decode[struct {
		Code    string                `json:"code"`
		Missing []common.MissingField `json:"missing"`
	}](t, rec)
	if body.Code != "gate_failed" || len(body.Missing) != 1 {
		t.Fatalf("body %s", rec.Body.String())
	}
	m := body.Missing[0]
	if m.Field != "why" || m.Kind != "malformed" || m.Expected != "40–150 words" || m.Found != "3 words" {
		t.Errorf("missing %+v", m)
	}
	if after := e.do("GET", "/v1/tickets/LOCAL-1", nil).Body.String(); after != before {
		t.Errorf("a refused strict PUT must not change the ticket\nbefore: %s\n after: %s", before, after)
	}

	rec = e.do("PUT", "/v1/tickets/LOCAL-1", map[string]any{"why": "Agents want retry.", "strict": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("lenient: %d %s", rec.Code, rec.Body.String())
	}
	put := decode[tickets.PutResponse](t, rec)
	if put.GateStatus != tickets.GateFail || put.Gate.Passed || put.Payload.Why != "Agents want retry." {
		t.Errorf("put %+v", put)
	}
	if got := decode[tickets.TicketView](t, e.do("GET", "/v1/tickets/LOCAL-1", nil)); got.GateStatus != tickets.GateFail {
		t.Errorf("stored gate status %q", got.GateStatus)
	}
	if list := decode[struct {
		Items []tickets.ListItem `json:"items"`
	}](t, e.do("GET", "/v1/tickets?gateStatus=fail", nil)); len(list.Items) != 1 {
		t.Errorf("filter gateStatus=fail: %+v", list.Items)
	}
}

func TestTickets_AC3_putIfMatchGuardsStaleWrites(t *testing.T) {
	e := newEnv(t)
	created := e.do("POST", "/v1/tickets", map[string]any{"source": "pasted", "markdown": goodMarkdown(longWhy)})
	tag := created.Header().Get("ETag")
	ok := e.do("PUT", "/v1/tickets/LOCAL-1", map[string]any{"notes": "first"}, "If-Match", tag)
	if ok.Code != http.StatusOK {
		t.Fatalf("fresh If-Match: %d %s", ok.Code, ok.Body.String())
	}
	stale := e.do("PUT", "/v1/tickets/LOCAL-1", map[string]any{"notes": "second"}, "If-Match", tag)
	if stale.Code != http.StatusConflict || !strings.Contains(stale.Body.String(), `"code":"conflict"`) {
		t.Errorf("stale If-Match: %d %s", stale.Code, stale.Body.String())
	}
	if last := e.do("PUT", "/v1/tickets/LOCAL-1", map[string]any{"notes": "third"}); last.Code != http.StatusOK {
		t.Errorf("no If-Match is last write wins: %d", last.Code)
	}
	if bad := e.do("PUT", "/v1/tickets/LOCAL-1", map[string]any{}, "If-Match", "garbage"); bad.Code != http.StatusBadRequest {
		t.Errorf("bad If-Match: %d", bad.Code)
	}
}

func TestTickets_AC4_putAddsAC6AndKeepsTaggedACs(t *testing.T) {
	e := newEnv(t)
	created := e.createPasted(goodMarkdown(longWhy))
	if n := len(created.Payload.AcceptanceCriteria); n != 5 {
		t.Fatalf("declined and proposed are retained: %d ACs", n)
	}
	rec := e.do("PUT", "/v1/tickets/LOCAL-1", map[string]any{"acceptanceCriteria": []any{
		map[string]any{"id": "AC-1"}, map[string]any{"id": "AC-2"}, map[string]any{"id": "AC-4"},
		map[string]any{"kind": "edge", "text": "Given an empty list, when it is saved, then AC numbering continues."},
	}})
	if rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body.String())
	}
	var ids []string
	var kinds []common.AcKind
	for _, ac := range decode[tickets.PutResponse](t, rec).Payload.AcceptanceCriteria {
		ids = append(ids, ac.ID)
		kinds = append(kinds, ac.Kind)
	}
	if strings.Join(ids, ",") != "AC-1,AC-2,AC-3,AC-4,AC-5,AC-6" {
		t.Errorf("ids %v: the new AC gets 6 and 3 and 5 are not reused", ids)
	}
	if kinds[5] != common.AcKindEdge {
		t.Errorf("kinds %v", kinds)
	}
	// accepting a proposal: clear its tag in place
	rec = e.do("PUT", "/v1/tickets/LOCAL-1", map[string]any{"acceptanceCriteria": []any{map[string]any{"id": "AC-5", "tags": []string{}}}})
	if rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	for _, ac := range decode[tickets.PutResponse](t, rec).Payload.AcceptanceCriteria {
		if ac.ID == "AC-5" && len(ac.Tags) != 0 {
			t.Errorf("AC-5 tags %v", ac.Tags)
		}
	}
}

func TestTickets_AC5_jiraAdfEqualsThePastedMarkdown(t *testing.T) {
	e := newEnv(t)
	rec := e.do("POST", "/v1/tickets", map[string]any{"source": "jira", "json": json.RawMessage(repoFile(t, "fixtures", "data", "tickets", "hos-42.adf.json"))})
	if rec.Code != http.StatusCreated {
		t.Fatalf("jira: %d %s", rec.Code, rec.Body.String())
	}
	fromADF := decode[tickets.TicketView](t, rec)
	if fromADF.Ref != "HOS-42" || fromADF.JiraKey == nil || *fromADF.JiraKey != "HOS-42" {
		t.Errorf("a Jira ticket is addressed by its key: %+v", fromADF)
	}
	fromMD := e.createPasted("# HOS-42 — Real-time ES↔EN translation must survive agent barge-in\n\n" + string(repoFile(t, "fixtures", "data", "tickets", "hos-42.md")))
	a, b := fromADF.Payload.AcceptanceCriteria, fromMD.Payload.AcceptanceCriteria
	if len(a) != len(b) || len(a) != 6 {
		t.Fatalf("ACs %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Text != b[i].Text || a[i].Kind != b[i].Kind || strings.Join(a[i].Tags, ",") != strings.Join(b[i].Tags, ",") {
			t.Errorf("AC %d differs: %+v vs %+v", i+1, a[i], b[i])
		}
	}
	if fromADF.Payload.Why != fromMD.Payload.Why || fromADF.Payload.What != fromMD.Payload.What {
		t.Errorf("why/what differ")
	}
	if got := e.do("GET", "/v1/tickets/HOS-42", nil); got.Code != http.StatusOK {
		t.Errorf("get by Jira key: %d", got.Code)
	}
}

func TestTickets_AC6_createValidation(t *testing.T) {
	e := newEnv(t)
	cases := map[string]struct {
		body any
		want int
		code string
	}{
		"no input":        {map[string]any{"source": "pasted"}, 400, "bad_request"},
		"two inputs":      {map[string]any{"source": "pasted", "markdown": "x", "json": map[string]any{}}, 400, "bad_request"},
		"bad source":      {map[string]any{"source": "pr", "markdown": "x"}, 400, "bad_request"},
		"bad jira key":    {map[string]any{"source": "pasted", "markdown": "x", "jiraKey": "nope"}, 400, "bad_request"},
		"unknown field":   {map[string]any{"source": "pasted", "markdown": "x", "bogus": 1}, 400, "bad_request"},
		"empty markdown":  {map[string]any{"source": "pasted", "markdown": "  "}, 422, "unparsable"},
		"bad json ticket": {map[string]any{"source": "api", "json": map[string]any{"summary": "x", "issueType": "Epic"}}, 422, "unparsable"},
		"schema invalid":  {map[string]any{"source": "pasted", "markdown": "## Why\nx\n"}, 422, "invalid_ticket"},
	}
	for name, c := range cases {
		rec := e.do("POST", "/v1/tickets", c.body)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), `"code":"`+c.code+`"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	file := e.do("POST", "/v1/tickets", map[string]any{"source": "file", "file": map[string]any{"name": "t.md", "content": goodMarkdown(longWhy)}, "repos": []string{"https://example.com/r", "https://example.com/r2"}})
	if file.Code != http.StatusCreated {
		t.Fatalf("file: %d %s", file.Code, file.Body.String())
	}
	v := decode[tickets.TicketView](t, file)
	if v.Payload.ForgeRepo == nil || *v.Payload.ForgeRepo != "https://example.com/r" || len(v.Warnings) == 0 {
		t.Errorf("repos: %+v", v)
	}
	withKey := e.do("POST", "/v1/tickets", map[string]any{"source": "pasted", "markdown": goodMarkdown(longWhy), "jiraKey": "HOS-9"})
	if r := decode[tickets.TicketView](t, withKey); r.Ref != "HOS-9" || r.Payload.Key != "HOS-9" {
		t.Errorf("jiraKey becomes the ref: %+v", r)
	}
	if dup := e.do("POST", "/v1/tickets", map[string]any{"source": "pasted", "markdown": goodMarkdown(longWhy), "jiraKey": "HOS-9"}); dup.Code != http.StatusConflict {
		t.Errorf("duplicate key: %d", dup.Code)
	}
}

func TestTickets_AC6_listPagesAndFilters(t *testing.T) {
	e := newEnv(t)
	for range 3 {
		e.createPasted(goodMarkdown(longWhy))
	}
	e.createPasted(goodMarkdown("too short"))
	type page struct {
		Items      []tickets.ListItem `json:"items"`
		NextCursor *string            `json:"nextCursor"`
	}
	p1 := decode[page](t, e.do("GET", "/v1/tickets?limit=3", nil))
	if len(p1.Items) != 3 || p1.NextCursor == nil || p1.Items[0].Ref != "LOCAL-1" {
		t.Fatalf("page 1: %+v", p1)
	}
	p2 := decode[page](t, e.do("GET", "/v1/tickets?limit=3&cursor="+*p1.NextCursor, nil))
	if len(p2.Items) != 1 || p2.NextCursor != nil || p2.Items[0].Ref != "LOCAL-4" || p2.Items[0].GateStatus != "fail" {
		t.Errorf("page 2: %+v", p2)
	}
	if f := decode[page](t, e.do("GET", "/v1/tickets?gateStatus=pass&source=pasted", nil)); len(f.Items) != 3 {
		t.Errorf("filters: %+v", f.Items)
	}
	for _, bad := range []string{"gateStatus=maybe", "source=carrier-pigeon", "limit=0"} {
		if rec := e.do("GET", "/v1/tickets?"+bad, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
}

func TestTickets_AC6_otherProjectsAndUnknownRefsAre404(t *testing.T) {
	e := newEnv(t)
	e.createPasted(goodMarkdown(longWhy))
	e.project = "p-loom"
	for _, c := range [][2]string{{"GET", "/v1/tickets/LOCAL-1"}, {"GET", "/v1/tickets/LOCAL-1/gate"}, {"PUT", "/v1/tickets/LOCAL-1"}, {"POST", "/v1/tickets/LOCAL-1/link-jira"}} {
		body := any(nil)
		if c[0] != "GET" {
			body = map[string]any{"jiraKey": "LOOM-1"}
		}
		rec := e.do(c[0], c[1], body)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "Retry") {
			t.Errorf("%s %s: %d %s", c[0], c[1], rec.Code, rec.Body.String())
		}
	}
	if list := decode[struct {
		Items []tickets.ListItem `json:"items"`
	}](t, e.do("GET", "/v1/tickets", nil)); len(list.Items) != 0 {
		t.Errorf("the other project lists nothing: %+v", list.Items)
	}
	e.project = projectID
	if rec := e.do("GET", "/v1/tickets/LOCAL-99", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown ref: %d", rec.Code)
	}
}

func TestTickets_AC6_withoutAStoreTheAPIIs503(t *testing.T) {
	e := newEnv(t)
	e.srv = e.mount(tickets.Config{})
	if rec := e.do("GET", "/v1/tickets", nil); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "store_unavailable") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestTickets_AC6_getShowsGateStepsAndRuns(t *testing.T) {
	e := newEnv(t)
	e.createPasted(goodMarkdown(longWhy))
	empty := decode[tickets.DetailView](t, e.do("GET", "/v1/tickets/LOCAL-1", nil))
	if empty.Gate.Completeness != nil || empty.Steps != nil || empty.Runs == nil || len(empty.Runs) != 0 || !empty.Gate.Structural.Passed {
		t.Errorf("before any run: %+v", empty)
	}
	end := e.clock
	e.store.SetActivity(projectID, "LOCAL-1", tickets.Activity{
		Runs:         []tickets.RunSummary{{ID: "r2", Pass: 2, Mode: "server", Status: "finished", StartedAt: e.clock, EndedAt: &end}, {ID: "r1", Pass: 1}},
		Steps:        &tickets.StepsRevision{ID: "s1", Revision: 3, Status: "accepted", Source: "human", RunID: "r2"},
		GateRunID:    "r2",
		Completeness: &common.CompletenessReport{Passed: false, Score: 0.5, Missing: []common.MissingField{{Field: "why", Kind: "malformed"}}},
		Assessment:   &common.AcAssessment{Passed: true, Mean: 4.1},
	})
	d := decode[tickets.DetailView](t, e.do("GET", "/v1/tickets/LOCAL-1", nil))
	if len(d.Runs) != 2 || d.Steps == nil || d.Steps.Revision != 3 || d.Gate.RunID != "r2" || d.Gate.Completeness == nil || d.Gate.Completeness.Passed {
		t.Errorf("detail %+v", d)
	}
	g := decode[struct {
		TicketRef    string                     `json:"ticketRef"`
		Completeness *common.CompletenessReport `json:"completeness"`
		Assessment   *common.AcAssessment       `json:"assessment"`
		Status       string                     `json:"status"`
	}](t, e.do("GET", "/v1/tickets/LOCAL-1/gate", nil))
	if g.TicketRef != "LOCAL-1" || g.Completeness == nil || g.Assessment == nil || !g.Assessment.Passed || g.Status != "pass" {
		t.Errorf("gate %+v", g)
	}
}

func TestTickets_AC6_linkJiraToAnExistingIssue(t *testing.T) {
	e := newEnv(t)
	e.createPasted(goodMarkdown(longWhy))
	e.tracker.OnGetIssue("HOS-77", common.RawIssue{Summary: "existing"})
	e.store.SetActivity(projectID, "LOCAL-1", tickets.Activity{
		Steps:        &tickets.StepsRevision{ID: "s1", Revision: 2, Status: "accepted", Body: json.RawMessage(`{"steps":[{"id":"st1","acId":"AC-1","order":1,"action":"Open settings","expected":"30 is shown","kind":"manual"}]}`)},
		Completeness: &common.CompletenessReport{Passed: false, Score: 0.6, Missing: []common.MissingField{{Field: "why", Kind: "malformed", Expected: "40–150 words", Found: "3 words"}}},
		Assessment:   &common.AcAssessment{Passed: true, Mean: 4.2, PerAC: []common.AcAssessmentItem{{ACID: "AC-1", Verdict: "ok"}}},
	})

	rec := e.do("POST", "/v1/tickets/LOCAL-1/link-jira", map[string]any{"jiraKey": "HOS-77", "writeBack": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("link: %d %s", rec.Code, rec.Body.String())
	}
	resp := decode[tickets.LinkResponse](t, rec)
	if resp.Ref != "LOCAL-1" || resp.JiraKey == nil || *resp.JiraKey != "HOS-77" || resp.Payload.Key != "HOS-77" || resp.Linked.Created {
		t.Errorf("response %+v", resp)
	}
	wb := resp.Linked.WriteBack
	if wb == nil || !wb.GateComment || !wb.StepsComment || len(wb.LabelsAdded) != 1 || wb.LabelsAdded[0] != tickets.LabelNeedsClarification {
		t.Errorf("write back %+v", wb)
	}
	comments, err := e.tracker.ListComments(context.Background(), "HOS-77", time.Time{})
	if err != nil || len(comments) != 2 {
		t.Fatalf("comments %+v %v", comments, err)
	}
	if !strings.Contains(comments[0].Body, "S01 completeness: FAIL") || !strings.Contains(comments[0].Body, "why (malformed)") || !strings.Contains(comments[1].Body, "QA Test Steps (rev 2") {
		t.Errorf("comment bodies: %q / %q", comments[0].Body, comments[1].Body)
	}
	issue, _ := e.tracker.GetIssue(context.Background(), "HOS-77")
	if len(issue.Labels) != 1 || issue.Labels[0] != tickets.LabelNeedsClarification {
		t.Errorf("labels %v", issue.Labels)
	}

	// both refs resolve, runs keep the local ref
	for _, ref := range []string{"LOCAL-1", "HOS-77"} {
		if got := e.do("GET", "/v1/tickets/"+ref, nil); got.Code != http.StatusOK || decode[tickets.TicketView](t, got).Ref != "LOCAL-1" {
			t.Errorf("get %s: %d %s", ref, got.Code, got.Body.String())
		}
	}
	// replaying the same link is idempotent: no second comment
	if again := e.do("POST", "/v1/tickets/LOCAL-1/link-jira", map[string]any{"jiraKey": "HOS-77", "writeBack": true}); again.Code != http.StatusOK {
		t.Errorf("replay: %d %s", again.Code, again.Body.String())
	}
	if comments, _ = e.tracker.ListComments(context.Background(), "HOS-77", time.Time{}); len(comments) != 2 {
		t.Errorf("a replay adds no comment: %d", len(comments))
	}
	if other := e.do("POST", "/v1/tickets/LOCAL-1/link-jira", map[string]any{"jiraKey": "HOS-78"}); other.Code != http.StatusConflict || !strings.Contains(other.Body.String(), "already_linked") {
		t.Errorf("a different key: %d %s", other.Code, other.Body.String())
	}
	log := e.store.AuditLog()
	if len(log) != 2 || log[0].Action != tickets.ActionLinkJira || log[0].Payload["jiraKey"] != "HOS-77" || log[0].ProjectID != projectID {
		t.Errorf("audit %+v", log)
	}
}

func TestTickets_AC6_linkJiraCreatesTheIssueFromRender(t *testing.T) {
	e := newEnv(t)
	e.createPasted(goodMarkdown(longWhy))
	rec := e.do("POST", "/v1/tickets/LOCAL-1/link-jira", map[string]any{"create": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	resp := decode[tickets.LinkResponse](t, rec)
	if !resp.Linked.Created || resp.Linked.JiraKey != "FAKE-1" || resp.Linked.WriteBack != nil {
		t.Errorf("linked %+v", resp.Linked)
	}
	issue, err := e.tracker.GetIssue(context.Background(), "FAKE-1")
	if err != nil {
		t.Fatal(err)
	}
	if issue.Summary != "Retry count" || !strings.Contains(issue.Description, "## Acceptance Criteria") || !strings.Contains(issue.Description, "AC-3 (declined)") {
		t.Errorf("created issue %+v", issue)
	}
}

func TestTickets_AC6_linkJiraRefusals(t *testing.T) {
	e := newEnv(t)
	e.createPasted(goodMarkdown(longWhy))
	e.createPasted(goodMarkdown(longWhy))
	e.tracker.OnGetIssue("HOS-5", common.RawIssue{})
	for name, c := range map[string]struct {
		ref  string
		body any
		want int
		code string
	}{
		"neither":        {"LOCAL-1", map[string]any{}, 400, "bad_request"},
		"both":           {"LOCAL-1", map[string]any{"jiraKey": "HOS-5", "create": true}, 400, "bad_request"},
		"bad key":        {"LOCAL-1", map[string]any{"jiraKey": "x"}, 400, "bad_request"},
		"unknown issue":  {"LOCAL-1", map[string]any{"jiraKey": "HOS-404"}, 404, "jira_issue_not_found"},
		"unknown ticket": {"LOCAL-9", map[string]any{"jiraKey": "HOS-5"}, 404, "not_found"},
		"unknown field":  {"LOCAL-1", map[string]any{"jiraKey": "HOS-5", "bogus": 1}, 400, "bad_request"},
	} {
		rec := e.do("POST", "/v1/tickets/"+c.ref+"/link-jira", c.body)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), `"code":"`+c.code+`"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := e.do("POST", "/v1/tickets/LOCAL-1/link-jira", map[string]any{"jiraKey": "HOS-5"}); rec.Code != 200 {
		t.Fatalf("link: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("POST", "/v1/tickets/LOCAL-2/link-jira", map[string]any{"jiraKey": "HOS-5"}); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "key_in_use") {
		t.Errorf("a key another ticket uses: %d %s", rec.Code, rec.Body.String())
	}
	e.tracker.FailWith("GetIssue", context.DeadlineExceeded)
	e.tracker.OnGetIssue("HOS-6", common.RawIssue{})
	if rec := e.do("POST", "/v1/tickets/LOCAL-2/link-jira", map[string]any{"jiraKey": "HOS-6"}); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "tracker_error") {
		t.Errorf("tracker down: %d %s", rec.Code, rec.Body.String())
	}
	noTracker := e.mount(tickets.Config{Store: e.store})
	e.srv = noTracker
	if rec := e.do("POST", "/v1/tickets/LOCAL-2/link-jira", map[string]any{"jiraKey": "HOS-6"}); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "tracker_not_connected") {
		t.Errorf("no connector: %d %s", rec.Code, rec.Body.String())
	}
}
