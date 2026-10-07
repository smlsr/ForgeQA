package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
)

type fakeStore struct {
	byProject map[string]Counters
	calls     int
	project   string
	now       time.Time
}

func (f *fakeStore) Counters(_ context.Context, _ common.Claims, projectID string, now time.Time) (Counters, error) {
	f.calls++
	f.project, f.now = projectID, now
	return f.byProject[projectID], nil
}

var fixedNow = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)

func router(t *testing.T, store Store) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		g.Use(auth.Require(auth.Routes, nil))
		Mount(g, Config{Store: store, Claims: auth.ClaimsFrom, Project: auth.ProjectFrom, Now: func() time.Time { return fixedNow.In(time.FixedZone("x", 3600)) }})
	})
	return r
}

func get(h http.Handler, token, project string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, Path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if project != "" {
		req.Header.Set(auth.HeaderProject, project)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func rate(f float64) *float64 { return &f }

func hosCounters() Counters {
	return Counters{
		InFlight:    3,
		WorkQueue:   WorkQueue{ByState: map[common.WorkState]int{common.WorkStateRunning: 2, common.WorkStateQueued: 4}},
		ManualQueue: ManualQueue{Pending: 5, InReview: 1, SLAAtRisk: 2},
		LastVerdicts: []Verdict{
			{TicketRef: "FQA-7", Pass: 1, Overall: "pass", At: fixedNow.Add(-time.Hour)},
		},
		CostTodayUSDMicros: 1_250_000, CostMonthUSDMicros: 6_250_000, BudgetMonthUSDMicros: 100_000_000,
		IntegrityFailures7d: 1, OpenClarifications: 2, OpenApprovals: 3, KickedBack7d: 4, PassRate30d: rate(0.75),
	}
}

func TestDashboard_AC5_CountersAreTheDocumentedBody(t *testing.T) {
	store := &fakeStore{byProject: map[string]Counters{"p-hos": hosCounters()}}
	rec := get(router(t, store), "tok-t1-qa", "p-hos")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"inFlight": 3.0, "costTodayUsdMicros": 1250000.0, "costMonthUsdMicros": 6250000.0, "budgetMonthUsdMicros": 100000000.0,
		"integrityFailures7d": 1.0, "openClarifications": 2.0, "openApprovals": 3.0, "kickedBack7d": 4.0, "passRate30d": 0.75,
	}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("%s = %v, want %v", k, body[k], v)
		}
	}
	mq := body["manualQueue"].(map[string]any)
	if mq["pending"] != 5.0 || mq["inReview"] != 1.0 || mq["slaAtRisk"] != 2.0 {
		t.Errorf("manualQueue = %v", mq)
	}
	last := body["lastVerdicts"].([]any)[0].(map[string]any)
	if last["ticketRef"] != "FQA-7" || last["pass"] != 1.0 || last["overall"] != "pass" || last["at"] == nil {
		t.Errorf("lastVerdicts[0] = %v", last)
	}
	if store.project != "p-hos" || !store.now.Equal(fixedNow) || store.now.Location() != time.UTC {
		t.Errorf("store saw project %q at %v, want p-hos at the UTC clock", store.project, store.now)
	}
}

func TestDashboard_AC5_ByStateNamesEveryStateOfTheStateMachine(t *testing.T) {
	store := &fakeStore{byProject: map[string]Counters{"p-hos": hosCounters()}}
	var body struct {
		WorkQueue struct {
			ByState map[string]int `json:"byState"`
		} `json:"workQueue"`
	}
	if err := json.Unmarshal(get(router(t, store), "tok-t1-qa", "p-hos").Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, s := range common.WorkState("").Values() {
		if _, ok := body.WorkQueue.ByState[string(s)]; !ok {
			t.Errorf("byState lacks %s", s)
		}
	}
	if len(body.WorkQueue.ByState) != len(common.WorkState("").Values()) || body.WorkQueue.ByState["running"] != 2 || body.WorkQueue.ByState["queued"] != 4 || body.WorkQueue.ByState["done"] != 0 {
		t.Errorf("byState = %v", body.WorkQueue.ByState)
	}
}

func TestDashboard_AC5_EmptyProjectIsZerosNotNulls(t *testing.T) {
	rec := get(router(t, &fakeStore{}), "tok-t1-qa", "p-hos")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if v, ok := body["lastVerdicts"].([]any); !ok || len(v) != 0 {
		t.Errorf("lastVerdicts = %v, want []", body["lastVerdicts"])
	}
	if v, present := body["passRate30d"]; !present || v != nil {
		t.Errorf("passRate30d = %v (present %v), want null", v, present)
	}
	if body["inFlight"] != 0.0 || body["costTodayUsdMicros"] != 0.0 {
		t.Errorf("counters = %v", body)
	}
}

func TestDashboard_AC2_OtherTenantIs404AndNoCountersLeak(t *testing.T) {
	store := &fakeStore{byProject: map[string]Counters{"p-hos": hosCounters()}}
	rec := get(router(t, store), "tok-t2-qa", "p-hos")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404: %s", rec.Code, rec.Body)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["code"] != "not_found" {
		t.Fatalf("body %s", rec.Body)
	}
	for _, leak := range []string{"inFlight", "cost", "workQueue", "FQA-7", "p-hos"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("404 body leaks %q: %s", leak, rec.Body)
		}
	}
	if store.calls != 0 {
		t.Errorf("the store was queried %d times for a cross-tenant request", store.calls)
	}
}

func TestDashboard_AC2_AccessFollowsTheRouteRule(t *testing.T) {
	store := &fakeStore{}
	h := router(t, store)
	if rec := get(h, "tok-t1-loom", "p-hos"); rec.Code != http.StatusForbidden {
		t.Errorf("token without the project: %d", rec.Code)
	}
	if rec := get(h, "tok-t1-viewer", "p-hos"); rec.Code != http.StatusOK {
		t.Errorf("viewer: %d", rec.Code)
	}
	if rec := get(h, "tok-t1-qa", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("no project: %d", rec.Code)
	}
	if store.calls != 1 {
		t.Errorf("store calls = %d, want only the viewer request", store.calls)
	}
}

func TestDashboard_MonthlyBudgetPrefersTheQuotaThenDailyLimit(t *testing.T) {
	cases := []struct {
		name             string
		quotas, settings string
		days             int
		want             int64
	}{
		{"quota wins", `{"budgetMonthUsdMicros": 50000000}`, `{"budget":{"perDayUsd":10}}`, 31, 50_000_000},
		{"daily limit times days", `{}`, `{"budget":{"perDayUsd":2.5}}`, 30, 75_000_000},
		{"nothing set", `{}`, `{}`, 31, 0},
		{"unreadable json", `nope`, `nope`, 31, 0},
		{"empty", ``, ``, 31, 0},
		{"zero quota falls through", `{"budgetMonthUsdMicros": 0}`, `{"budget":{"perDayUsd":1}}`, 28, 28_000_000},
	}
	for _, c := range cases {
		if got := monthlyBudget([]byte(c.quotas), []byte(c.settings), c.days); got != c.want {
			t.Errorf("%s: budget = %d, want %d", c.name, got, c.want)
		}
	}
	for month, want := range map[time.Month]int{time.February: 28, time.April: 30, time.October: 31} {
		if got := daysIn(time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC)); got != want {
			t.Errorf("%s has %d days, want %d", month, got, want)
		}
	}
	if got := daysIn(time.Date(2028, time.February, 1, 0, 0, 0, 0, time.UTC)); got != 29 {
		t.Errorf("February 2028 has %d days, want 29", got)
	}
}
