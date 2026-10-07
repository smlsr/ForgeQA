package queue_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/queue"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

// fakeStore is an in-memory work queue. It applies the same filter, order and
// keyset the SQL does, so the handler is tested end to end without Postgres;
// the SQL itself runs in the integration test.
type fakeStore struct {
	byProject map[string][]queue.Item
	calls     []queue.Filter
	err       error
}

func (f *fakeStore) List(_ context.Context, _ common.Claims, projectID string, flt queue.Filter) ([]queue.Item, error) {
	f.calls = append(f.calls, flt)
	if f.err != nil {
		return nil, f.err
	}
	var out []queue.Item
	for _, it := range f.byProject[projectID] {
		if flt.State != "" && it.State != flt.State {
			continue
		}
		if flt.Phase != "" && it.Phase != string(flt.Phase) {
			continue
		}
		out = append(out, it)
	}
	slices.SortFunc(out, func(a, b queue.Item) int {
		if c := b.UpdatedAt.Compare(a.UpdatedAt); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	if flt.After != nil {
		out = slices.DeleteFunc(out, func(it queue.Item) bool {
			return it.UpdatedAt.After(flt.After.UpdatedAt) || (it.UpdatedAt.Equal(flt.After.UpdatedAt) && it.ID >= flt.After.ID)
		})
	}
	if flt.Limit > 0 && len(out) > flt.Limit {
		out = out[:flt.Limit]
	}
	return out, nil
}

var epoch = time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)

func item(id, ticket string, state common.WorkState, age time.Duration) queue.Item {
	return queue.Item{ID: id, RunID: "run-" + id, TicketRef: ticket, Pass: 1, Mode: "server", Phase: "B", Stage: "S05",
		State: state, UpdatedAt: epoch.Add(-age)}
}

// newHandler mounts the work queue behind the real auth chain and the real
// route table, so the project check and the role check run as in qa-api.
func newHandler(t *testing.T, store queue.Store) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		g.Use(auth.Require(auth.Routes, nil))
		queue.Mount(g, queue.Config{Store: store})
	})
	return r
}

func get(h http.Handler, target, token, project string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, http.NoBody)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if project != "" {
		req.Header.Set("X-Forge-Project", project)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type page struct {
	Items      []map[string]any `json:"items"`
	NextCursor *string          `json:"nextCursor"`
}

func decodePage(t *testing.T, rec *httptest.ResponseRecorder) page {
	t.Helper()
	var p page
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %q is not a page: %v", rec.Body.String(), err)
	}
	return p
}

func TestWork_AC1_RunningAndClarificationParkedItems(t *testing.T) {
	running := item("w1", "FQA-1", common.WorkStateRunning, time.Minute)
	parked := item("w2", "FQA-2", workqueue.AwaitingState("clarification"), 2*time.Minute)
	parked.Reason = "clarification"
	parked.ClarificationID = "clar-9"
	h := newHandler(t, &fakeStore{byProject: map[string][]queue.Item{authtest.ProjectHOS: {running, parked}}})

	rec := get(h, "/v1/queue/work", authtest.TokenT1QA, authtest.ProjectHOS)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	p := decodePage(t, rec)
	if len(p.Items) != 2 || p.NextCursor != nil {
		t.Fatalf("page = %+v", p)
	}
	first := p.Items[0]
	if first["ticketRef"] != "FQA-1" || first["state"] != "running" || first["stage"] != "S05" || first["pass"] != float64(1) || first["runId"] != "run-w1" {
		t.Errorf("running item = %v", first)
	}
	if _, set := first["clarificationId"]; set {
		t.Errorf("a running item carries clarificationId: %v", first)
	}
	second := p.Items[1]
	if second["state"] != "awaiting_clarification" || second["clarificationId"] != "clar-9" || second["reason"] != "clarification" {
		t.Errorf("parked item = %v", second)
	}
}

func TestWork_AC1_ApprovalParkedItemCarriesTheApprovalID(t *testing.T) {
	it := item("w3", "FQA-3", workqueue.AwaitingState("plan_approval"), time.Minute)
	it.ApprovalID = "appr-4"
	h := newHandler(t, &fakeStore{byProject: map[string][]queue.Item{authtest.ProjectHOS: {it}}})
	p := decodePage(t, get(h, "/v1/queue/work", authtest.TokenT1Viewer, authtest.ProjectHOS))
	if len(p.Items) != 1 || p.Items[0]["state"] != "awaiting_plan_approval" || p.Items[0]["approvalId"] != "appr-4" {
		t.Errorf("items = %v", p.Items)
	}
}

func TestWork_EmptyProjectIsAnEmptyList(t *testing.T) {
	h := newHandler(t, &fakeStore{})
	rec := get(h, "/v1/queue/work", authtest.TokenT1QA, authtest.ProjectHOS)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if p := decodePage(t, rec); p.NextCursor != nil {
		t.Errorf("nextCursor = %v on an empty list", *p.NextCursor)
	}
}

func TestWork_AC2_OtherTenantGets404AndNothingLeaks(t *testing.T) {
	store := &fakeStore{byProject: map[string][]queue.Item{authtest.ProjectHOS: {item("w1", "FQA-SECRET", common.WorkStateRunning, 0)}}}
	h := newHandler(t, store)

	rec := get(h, "/v1/queue/work", authtest.TokenT2QA, authtest.ProjectHOS)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("tok-t2-qa on p-hos = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "FQA-SECRET") || strings.Contains(rec.Body.String(), authtest.ProjectHOS) {
		t.Errorf("the 404 names something of the other tenant: %s", rec.Body)
	}
	if len(store.calls) != 0 {
		t.Errorf("the store was queried %d times for another tenant's project", len(store.calls))
	}
	if rec := get(h, "/v1/queue/work", authtest.TokenT1QA, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("no project = %d, want 400", rec.Code)
	}
	if rec := get(h, "/v1/queue/work", "", authtest.ProjectHOS); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token = %d, want 401", rec.Code)
	}
}

func TestWork_AC4_UnknownStateIs422ListingTheValidStates(t *testing.T) {
	store := &fakeStore{}
	h := newHandler(t, store)
	rec := get(h, "/v1/queue/work?state=teleporting", authtest.TokenT1QA, authtest.ProjectHOS)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var body struct{ Code, Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "invalid_state" {
		t.Errorf("code = %q", body.Code)
	}
	for _, s := range common.WorkState("").Values() {
		if !strings.Contains(body.Message, string(s)) {
			t.Errorf("message %q does not list %s", body.Message, s)
		}
	}
	if len(store.calls) != 0 {
		t.Errorf("an invalid filter reached the store")
	}
}

func TestWork_FiltersByStateAndPhase(t *testing.T) {
	a := item("w1", "FQA-1", common.WorkStateRunning, time.Minute)
	b := item("w2", "FQA-2", common.WorkStateKickedBack, 2*time.Minute)
	c := item("w3", "FQA-3", common.WorkStateRunning, 3*time.Minute)
	c.Phase = "C"
	h := newHandler(t, &fakeStore{byProject: map[string][]queue.Item{authtest.ProjectHOS: {a, b, c}}})

	ids := func(target string) []string {
		rec := get(h, target, authtest.TokenT1QA, authtest.ProjectHOS)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", target, rec.Code, rec.Body)
		}
		var out []string
		for _, it := range decodePage(t, rec).Items {
			out = append(out, it["id"].(string))
		}
		return out
	}
	if got := ids("/v1/queue/work?state=running"); !slices.Equal(got, []string{"w1", "w3"}) {
		t.Errorf("state=running = %v", got)
	}
	if got := ids("/v1/queue/work?state=kicked-back"); !slices.Equal(got, []string{"w2"}) {
		t.Errorf("state=kicked-back = %v", got)
	}
	if got := ids("/v1/queue/work?phase=C"); !slices.Equal(got, []string{"w3"}) {
		t.Errorf("phase=C = %v", got)
	}
	if got := ids("/v1/queue/work?state=running&phase=B"); !slices.Equal(got, []string{"w1"}) {
		t.Errorf("state=running&phase=B = %v", got)
	}
	rec := get(h, "/v1/queue/work?phase=Z", authtest.TokenT1QA, authtest.ProjectHOS)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"code":"invalid_phase"`) {
		t.Errorf("phase=Z = %d %s", rec.Code, rec.Body)
	}
}

func TestWork_PagesWalkEveryItemOnce(t *testing.T) {
	var items []queue.Item
	for i := 0; i < 5; i++ {
		items = append(items, item("w"+string(rune('a'+i)), "FQA-"+string(rune('1'+i)), common.WorkStateQueued, time.Duration(i)*time.Minute))
	}
	// Two items share one timestamp: the id breaks the tie, so the cursor never skips or repeats.
	items[3].UpdatedAt = items[2].UpdatedAt
	h := newHandler(t, &fakeStore{byProject: map[string][]queue.Item{authtest.ProjectHOS: items}})

	var seen []string
	target := "/v1/queue/work?limit=2"
	for range 5 {
		p := decodePage(t, get(h, target, authtest.TokenT1QA, authtest.ProjectHOS))
		for _, it := range p.Items {
			seen = append(seen, it["id"].(string))
		}
		if p.NextCursor == nil {
			break
		}
		target = "/v1/queue/work?limit=2&cursor=" + url.QueryEscape(*p.NextCursor)
	}
	want := []string{"wa", "wb", "wd", "wc", "we"}
	if !slices.Equal(seen, want) {
		t.Errorf("walk = %v, want %v", seen, want)
	}
}

func TestWork_BadCursorAndLimitAre400(t *testing.T) {
	h := newHandler(t, &fakeStore{})
	for _, target := range []string{"/v1/queue/work?cursor=!!!", "/v1/queue/work?cursor=bm90LWEtY3Vyc29y", "/v1/queue/work?limit=0", "/v1/queue/work?limit=x"} {
		if rec := get(h, target, authtest.TokenT1QA, authtest.ProjectHOS); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", target, rec.Code)
		}
	}
}

func TestWork_StoreFailureIs500WithoutDetail(t *testing.T) {
	h := newHandler(t, &fakeStore{err: context.DeadlineExceeded})
	rec := get(h, "/v1/queue/work", authtest.TokenT1QA, authtest.ProjectHOS)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "deadline") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestWork_NilStoreLeavesTheRouteUnmounted(t *testing.T) {
	r := chi.NewRouter()
	queue.Mount(r, queue.Config{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, queue.WorkPath, http.NoBody))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
}

// The handler never moves an item: the only method of the store it can call is List.
func TestWork_AC5_StateFilterFollowsTheSharedStateMachine(t *testing.T) {
	h := newHandler(t, &fakeStore{})
	for _, s := range common.WorkState("").Values() {
		rec := get(h, "/v1/queue/work?state="+url.QueryEscape(string(s)), authtest.TokenT1QA, authtest.ProjectHOS)
		if rec.Code != http.StatusOK {
			t.Errorf("state=%s = %d", s, rec.Code)
		}
	}
	for _, s := range common.WorkState("").Values() {
		for _, next := range common.WorkState("").Values() {
			if workqueue.Final(s) && workqueue.Allowed(s, next) {
				t.Errorf("final state %s allows %s", s, next)
			}
		}
	}
	if !workqueue.Allowed(common.WorkStateRunning, workqueue.AwaitingState("clarification")) {
		t.Error("running -> awaiting_clarification must be a legal move")
	}
}
