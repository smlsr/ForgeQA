package queue

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
)

// memStore answers like the SQL store: filtered by project, state and phase,
// newest first, after the keyset position, one item over the limit.
type memStore struct {
	items map[string][]Item
	calls int
	last  Query
}

func (m *memStore) List(_ context.Context, _ common.Claims, q Query) ([]Item, error) {
	m.calls++
	m.last = q
	var out []Item
	for _, it := range m.items[q.ProjectID] {
		if q.State != "" && it.State != q.State {
			continue
		}
		if q.Phase != "" && it.Phase != string(q.Phase) {
			continue
		}
		out = append(out, it)
	}
	slices.SortFunc(out, func(a, b Item) int {
		if c := b.UpdatedAt.Compare(a.UpdatedAt); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	if q.After != nil {
		out = slices.DeleteFunc(out, func(it Item) bool {
			return it.UpdatedAt.After(q.After.UpdatedAt) || (it.UpdatedAt.Equal(q.After.UpdatedAt) && it.ID >= q.After.ID)
		})
	}
	if len(out) > q.Limit+1 {
		out = out[:q.Limit+1]
	}
	return out, nil
}

// router runs the real Bearer, Project and Require chain over the route table
// and the handler under test.
func router(t *testing.T, store Store) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		g.Use(auth.Require(auth.Routes, nil))
		Mount(g, Config{Store: store, Claims: auth.ClaimsFrom, Project: auth.ProjectFrom})
	})
	return r
}

func get(h http.Handler, target, token, project string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if project != "" {
		req.Header.Set(auth.HeaderProject, project)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type page struct {
	Items      []map[string]any `json:"items"`
	NextCursor *string          `json:"nextCursor"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) page {
	t.Helper()
	var p page
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return p
}

func intp(n int) *int       { return &n }
func strp(s string) *string { return &s }

var at = time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)

func fixture() *memStore {
	return &memStore{items: map[string][]Item{
		"p-hos": {
			{ID: "w1", RunID: "r1", TicketRef: "FQA-1", Pass: intp(1), Mode: strp("fresh"), Phase: "B", Stage: "S05", State: common.WorkStateRunning, UpdatedAt: at.Add(5 * time.Minute)},
			{ID: "w2", RunID: "r2", TicketRef: "FQA-2", Pass: intp(2), Mode: strp("retest"), Phase: "A", Stage: "S02", State: common.WorkStateAwaitingClarification,
				Reason: "need the target environment", AwaitingReason: "need the target environment", ClarificationID: "cl-1", UpdatedAt: at.Add(4 * time.Minute)},
			{ID: "w3", RunID: "r3", TicketRef: "FQA-3", Pass: intp(1), Mode: strp("fresh"), Phase: "B", State: common.WorkStateAwaitingPlanApproval, ApprovalID: "ap-1", UpdatedAt: at.Add(3 * time.Minute)},
			{ID: "w4", RunID: "r4", TicketRef: "FQA-4", Pass: intp(1), Mode: strp("fresh"), Phase: "C", State: common.WorkStateKickedBack, UpdatedAt: at.Add(2 * time.Minute)},
		},
		"p-loom": {{ID: "w9", RunID: "r9", TicketRef: "LOOM-1", State: common.WorkStateQueued, UpdatedAt: at}},
	}}
}

func TestWork_AC1_RunningItemShowsTicketStageAndPass(t *testing.T) {
	store := fixture()
	rec := get(router(t, store), WorkPath+"?state=running", "tok-t1-qa", "p-hos")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	p := decode(t, rec)
	if len(p.Items) != 1 {
		t.Fatalf("items = %v, want one running item", p.Items)
	}
	it := p.Items[0]
	if it["ticketRef"] != "FQA-1" || it["state"] != "running" || it["stage"] != "S05" || it["pass"] != float64(1) || it["runId"] != "r1" || it["mode"] != "fresh" {
		t.Errorf("item = %v", it)
	}
	if store.last.ProjectID != "p-hos" {
		t.Errorf("queried project %q, want the verified project p-hos", store.last.ProjectID)
	}
	if _, has := it["clarificationId"]; has {
		t.Errorf("a running item must not carry clarificationId: %v", it)
	}
}

func TestWork_AC1_ParkedRunCarriesItsClarificationOrApproval(t *testing.T) {
	h := router(t, fixture())
	p := decode(t, get(h, WorkPath+"?state=awaiting_clarification", "tok-t1-qa", "p-hos"))
	if len(p.Items) != 1 || p.Items[0]["state"] != "awaiting_clarification" || p.Items[0]["clarificationId"] != "cl-1" || p.Items[0]["awaitingReason"] != "need the target environment" {
		t.Fatalf("clarification item = %v", p.Items)
	}
	p = decode(t, get(h, WorkPath+"?state=awaiting_plan_approval", "tok-t1-qa", "p-hos"))
	if len(p.Items) != 1 || p.Items[0]["approvalId"] != "ap-1" {
		t.Fatalf("approval item = %v", p.Items)
	}
}

func TestWork_AC2_OtherTenantIs404AndNothingLeaks(t *testing.T) {
	store := fixture()
	rec := get(router(t, store), WorkPath, "tok-t2-qa", "p-hos")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404: %s", rec.Code, rec.Body)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["code"] != "not_found" {
		t.Fatalf("body %s", rec.Body)
	}
	for _, leak := range []string{"FQA-", "items", "p-hos", "r1"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("404 body leaks %q: %s", leak, rec.Body)
		}
	}
	if store.calls != 0 {
		t.Errorf("the store was queried %d times for a cross-tenant request", store.calls)
	}
}

func TestWork_AC2_ProjectOutsideTheTokenIs403(t *testing.T) {
	store := fixture()
	if rec := get(router(t, store), WorkPath, "tok-t1-loom", "p-hos"); rec.Code != http.StatusForbidden || store.calls != 0 {
		t.Fatalf("status %d, store calls %d", rec.Code, store.calls)
	}
	if rec := get(router(t, store), WorkPath, "tok-t1-viewer", "p-hos"); rec.Code != http.StatusOK {
		t.Fatalf("viewer: status %d", rec.Code)
	}
	if rec := get(router(t, store), WorkPath, "tok-t1-qa", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("no project: status %d", rec.Code)
	}
	if rec := get(router(t, store), WorkPath, "tok-expired", "p-hos"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired token: status %d", rec.Code)
	}
}

func TestWork_AC4_UnknownStateIs422ListingTheValidStates(t *testing.T) {
	store := fixture()
	rec := get(router(t, store), WorkPath+"?state=teleporting", "tok-t1-qa", "p-hos")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Code    string   `json:"code"`
		Message string   `json:"message"`
		Valid   []string `json:"valid"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "invalid_state" {
		t.Errorf("code = %q", body.Code)
	}
	var want []string
	for _, s := range common.WorkState("").Values() {
		want = append(want, string(s))
		if !strings.Contains(body.Message, string(s)) {
			t.Errorf("message %q does not name %s", body.Message, s)
		}
	}
	if !slices.Equal(body.Valid, want) {
		t.Errorf("valid = %v, want the shared state machine %v", body.Valid, want)
	}
	if store.calls != 0 {
		t.Error("the store was queried for an invalid state")
	}
}

func TestWork_AC5_EveryStateOfTheStateMachineIsAFilter(t *testing.T) {
	h := router(t, fixture())
	for _, s := range common.WorkState("").Values() {
		if rec := get(h, WorkPath+"?state="+string(s), "tok-t1-qa", "p-hos"); rec.Code != http.StatusOK {
			t.Errorf("state %s: status %d", s, rec.Code)
		}
	}
	if rec := get(h, WorkPath+"?state=Running", "tok-t1-qa", "p-hos"); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("state names are exact: Running got %d", rec.Code)
	}
}

func TestWork_AC5_ListFiltersAndEmptyProject(t *testing.T) {
	h := router(t, fixture())

	all := decode(t, get(h, WorkPath, "tok-t1-qa", "p-hos"))
	var order []string
	for _, it := range all.Items {
		order = append(order, it["ticketRef"].(string))
	}
	if !slices.Equal(order, []string{"FQA-1", "FQA-2", "FQA-3", "FQA-4"}) || all.NextCursor != nil {
		t.Errorf("unfiltered list = %v next %v, want newest first on one page", order, all.NextCursor)
	}

	phaseB := decode(t, get(h, WorkPath+"?phase=B", "tok-t1-qa", "p-hos"))
	if len(phaseB.Items) != 2 {
		t.Errorf("phase=B items = %d, want 2", len(phaseB.Items))
	}
	both := decode(t, get(h, WorkPath+"?phase=B&state=running", "tok-t1-qa", "p-hos"))
	if len(both.Items) != 1 || both.Items[0]["ticketRef"] != "FQA-1" {
		t.Errorf("phase=B&state=running = %v", both.Items)
	}
	if rec := get(h, WorkPath+"?phase=Z", "tok-t1-qa", "p-hos"); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"invalid_phase"`) {
		t.Errorf("phase=Z: %d %s", rec.Code, rec.Body)
	}

	empty := get(h, WorkPath, "tok-t1-loom", "p-loom")
	loom := decode(t, empty)
	if len(loom.Items) != 1 || loom.Items[0]["ticketRef"] != "LOOM-1" {
		t.Errorf("p-loom list = %v", loom.Items)
	}
	rec := get(router(t, &memStore{}), WorkPath, "tok-t1-qa", "p-hos")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"items":[],"nextCursor":null}` {
		t.Errorf("empty project: %d %s", rec.Code, rec.Body)
	}
}

func TestWork_AC5_PagesFollowTheCursorWithoutRepeats(t *testing.T) {
	h := router(t, fixture())
	var seen []string
	target := WorkPath + "?limit=3"
	for range 5 {
		p := decode(t, get(h, target, "tok-t1-qa", "p-hos"))
		for _, it := range p.Items {
			seen = append(seen, it["id"].(string))
		}
		if p.NextCursor == nil {
			break
		}
		target = WorkPath + "?limit=3&cursor=" + *p.NextCursor
	}
	if !slices.Equal(seen, []string{"w1", "w2", "w3", "w4"}) {
		t.Errorf("pages gave %v", seen)
	}
	if rec := get(h, WorkPath+"?cursor=%21%21", "tok-t1-qa", "p-hos"); rec.Code != http.StatusBadRequest {
		t.Errorf("garbled cursor: %d", rec.Code)
	}
	if rec := get(h, WorkPath+"?limit=0", "tok-t1-qa", "p-hos"); rec.Code != http.StatusBadRequest {
		t.Errorf("limit=0: %d", rec.Code)
	}
}

func TestWork_AC5_CursorRoundTrips(t *testing.T) {
	p := Position{UpdatedAt: time.Date(2026, 10, 7, 9, 0, 0, 123456000, time.UTC), ID: "w|1"}
	got, err := decodeCursor(encodeCursor(p))
	if err != nil || !got.UpdatedAt.Equal(p.UpdatedAt) || got.ID != p.ID {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	for _, bad := range []string{"", "!!", "bm9wZQ", "MjAyNi0xMC0wN3xv"} {
		if _, err := decodeCursor(bad); err == nil {
			t.Errorf("cursor %q accepted", bad)
		}
	}
}
