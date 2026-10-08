package dashboard_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/dashboard"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
)

type fakeStore struct {
	d     dashboard.Dashboard
	calls []dashboard.Windows
	err   error
}

func (f *fakeStore) Counters(_ context.Context, _ common.Claims, _ string, w dashboard.Windows) (dashboard.Dashboard, error) {
	f.calls = append(f.calls, w)
	return f.d, f.err
}

var now = time.Date(2026, 10, 15, 12, 30, 0, 0, time.UTC)

func newHandler(t *testing.T, store dashboard.Store) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		g.Use(auth.Require(auth.Routes, nil))
		dashboard.Mount(g, dashboard.Config{Store: store, Now: func() time.Time { return now }})
	})
	return r
}

func get(h http.Handler, token, project string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, dashboard.Path, http.NoBody)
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

func TestDashboard_CountersAreServedWithEveryDocumentedKey(t *testing.T) {
	store := &fakeStore{d: dashboard.Dashboard{
		InFlight:           3,
		WorkQueue:          dashboard.WorkQueue{ByState: map[common.WorkState]int{common.WorkStateRunning: 2, common.WorkStateQueued: 4}},
		ManualQueue:        dashboard.ManualQueue{Pending: 5, InReview: 1, SLAAtRisk: 2},
		LastVerdicts:       []dashboard.Verdict{{TicketRef: "FQA-1", Pass: 2, Overall: common.OverallPass, At: now}},
		CostTodayUsdMicros: 1_250_000, CostMonthUsdMicros: 6_250_000, BudgetMonthUsdMicros: 310_000_000,
		IntegrityFailures7d: 1, OpenClarifications: 2, OpenApprovals: 3, KickedBack7d: 4, PassRate30d: 0.75,
	}}
	rec := get(newHandler(t, store), authtest.TokenT1Viewer, authtest.ProjectHOS)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"inFlight", "workQueue", "manualQueue", "lastVerdicts", "costTodayUsdMicros", "costMonthUsdMicros",
		"budgetMonthUsdMicros", "integrityFailures7d", "openClarifications", "openApprovals", "kickedBack7d", "passRate30d"} {
		if _, ok := got[key]; !ok {
			t.Errorf("response has no %q: %s", key, rec.Body)
		}
	}
	by := got["workQueue"].(map[string]any)["byState"].(map[string]any)
	for _, s := range common.WorkState("").Values() {
		if _, ok := by[string(s)]; !ok {
			t.Errorf("byState has no %q", s)
		}
	}
	if by["running"] != float64(2) || by["queued"] != float64(4) || by["done"] != float64(0) {
		t.Errorf("byState = %v", by)
	}
	mq := got["manualQueue"].(map[string]any)
	if mq["pending"] != float64(5) || mq["inReview"] != float64(1) || mq["slaAtRisk"] != float64(2) {
		t.Errorf("manualQueue = %v", mq)
	}
	v := got["lastVerdicts"].([]any)[0].(map[string]any)
	if v["ticketRef"] != "FQA-1" || v["pass"] != float64(2) || v["overall"] != "pass" || v["at"] == nil {
		t.Errorf("lastVerdicts[0] = %v", v)
	}
	if got["costTodayUsdMicros"] != float64(1_250_000) || got["passRate30d"] != 0.75 {
		t.Errorf("counters = %v", got)
	}
}

func TestDashboard_EmptyProjectHasZeroCountersAndAnEmptyVerdictList(t *testing.T) {
	rec := get(newHandler(t, &fakeStore{}), authtest.TokenT1QA, authtest.ProjectHOS)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"lastVerdicts":[]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got dashboard.Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.InFlight != 0 || got.CostMonthUsdMicros != 0 || len(got.WorkQueue.ByState) != len(common.WorkState("").Values()) {
		t.Errorf("empty dashboard = %+v", got)
	}
}

func TestDashboard_AC2_OtherTenantGets404AndNoCountersLeak(t *testing.T) {
	store := &fakeStore{d: dashboard.Dashboard{InFlight: 99, CostMonthUsdMicros: 123456789}}
	h := newHandler(t, store)
	rec := get(h, authtest.TokenT2QA, authtest.ProjectHOS)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("tok-t2-qa on p-hos = %d %s", rec.Code, rec.Body)
	}
	for _, leak := range []string{"99", "123456789", "inFlight", authtest.ProjectHOS} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("the 404 leaks %q: %s", leak, rec.Body)
		}
	}
	if len(store.calls) != 0 {
		t.Errorf("the store was read %d times for another tenant", len(store.calls))
	}
	if rec := get(h, authtest.TokenT1Loom, authtest.ProjectHOS); rec.Code != http.StatusForbidden {
		t.Errorf("a token of another project in the same tenant = %d, want 403", rec.Code)
	}
	if rec := get(h, authtest.TokenT1QA, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("no project = %d, want 400", rec.Code)
	}
	if rec := get(h, "", authtest.ProjectHOS); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token = %d, want 401", rec.Code)
	}
}

func TestDashboard_StoreFailureIs500WithoutDetail(t *testing.T) {
	rec := get(newHandler(t, &fakeStore{err: context.Canceled}), authtest.TokenT1QA, authtest.ProjectHOS)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "canceled") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestDashboard_NilStoreLeavesTheRouteUnmounted(t *testing.T) {
	r := chi.NewRouter()
	dashboard.Mount(r, dashboard.Config{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, dashboard.Path, http.NoBody))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
}

// AC-3: today's cost and the month's cost are two bounds of one UTC range, so
// yesterday is in the month but not in today.
func TestDashboard_AC3_WindowsSplitTodayFromTheMonth(t *testing.T) {
	w := dashboard.WindowsAt(now.In(time.FixedZone("UTC+9", 9*3600)))
	if !w.Now.Equal(now) || w.Now.Location() != time.UTC {
		t.Errorf("Now = %v, want %v in UTC", w.Now, now)
	}
	if want := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC); !w.DayStart.Equal(want) {
		t.Errorf("DayStart = %v, want %v", w.DayStart, want)
	}
	if want := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC); !w.MonthStart.Equal(want) {
		t.Errorf("MonthStart = %v, want %v", w.MonthStart, want)
	}
	if want := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC); !w.MonthEnd.Equal(want) {
		t.Errorf("MonthEnd = %v, want %v", w.MonthEnd, want)
	}
	yesterday := now.Add(-24 * time.Hour)
	if yesterday.Before(w.MonthStart) || !yesterday.Before(w.DayStart) {
		t.Errorf("yesterday %v must be inside the month and before today", yesterday)
	}
}

func TestDashboard_WindowsOfShortAndLeapMonths(t *testing.T) {
	cases := map[time.Time]int{
		time.Date(2026, 2, 28, 23, 59, 59, 0, time.UTC): 28,
		time.Date(2028, 2, 1, 0, 0, 0, 0, time.UTC):     29,
		time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC):  31,
		time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC):   30,
	}
	for at, days := range cases {
		w := dashboard.WindowsAt(at)
		if w.DaysInMonth != days {
			t.Errorf("%v: DaysInMonth = %d, want %d", at, w.DaysInMonth, days)
		}
		if !at.Before(w.MonthEnd) || at.Before(w.MonthStart) {
			t.Errorf("%v is outside [%v, %v)", at, w.MonthStart, w.MonthEnd)
		}
	}
	w := dashboard.WindowsAt(now)
	if got := now.Sub(w.PassRateSince); got != 30*24*time.Hour {
		t.Errorf("pass rate window = %v", got)
	}
	if got := now.Sub(w.IntegritySince); got != 7*24*time.Hour {
		t.Errorf("integrity window = %v", got)
	}
	if got := w.SLABefore.Sub(now); got != dashboard.SLAAtRiskWindow {
		t.Errorf("SLA window = %v", got)
	}
}
