// Package dashboard serves GET /v1/dashboard: the counters of screen 01 in one
// read-only response. Every counter is a bounded query (a project prefix plus a
// state or a time range on an index from db/migrations 004 and 008); none of
// them scans qa_work_ledger.
package dashboard

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

const (
	// Path is the route of the dashboard counters.
	Path = "/v1/dashboard"

	// LastVerdicts is how many verdicts the response lists.
	LastVerdicts = 10
	// SLAAtRiskWindow is how close to its deadline an open manual item counts as
	// at risk. An item past its deadline is at risk too.
	SLAAtRiskWindow = 4 * time.Hour
)

// Rolling windows of the counters.
const (
	integrityWindow  = 7 * 24 * time.Hour
	kickedBackWindow = 7 * 24 * time.Hour
	passRateWindow   = 30 * 24 * time.Hour
)

// ManualQueue counts the open items of the manual QA inbox.
type ManualQueue struct {
	Pending   int `json:"pending"`
	InReview  int `json:"inReview"`
	SLAAtRisk int `json:"slaAtRisk"`
}

// WorkQueue counts the agent work queue.
type WorkQueue struct {
	// ByState holds one entry per work state, zero when empty.
	ByState map[common.WorkState]int `json:"byState"`
}

// Verdict is one of the last verdicts.
type Verdict struct {
	TicketRef string         `json:"ticketRef"`
	Pass      int            `json:"pass"`
	Overall   common.Overall `json:"overall"`
	At        time.Time      `json:"at"`
}

// Dashboard is the response body.
type Dashboard struct {
	// InFlight counts runs being worked or parked: running and awaiting_*.
	InFlight             int         `json:"inFlight"`
	WorkQueue            WorkQueue   `json:"workQueue"`
	ManualQueue          ManualQueue `json:"manualQueue"`
	LastVerdicts         []Verdict   `json:"lastVerdicts"`
	CostTodayUsdMicros   int64       `json:"costTodayUsdMicros"`
	CostMonthUsdMicros   int64       `json:"costMonthUsdMicros"`
	BudgetMonthUsdMicros int64       `json:"budgetMonthUsdMicros"`
	IntegrityFailures7d  int         `json:"integrityFailures7d"`
	OpenClarifications   int         `json:"openClarifications"`
	OpenApprovals        int         `json:"openApprovals"`
	KickedBack7d         int         `json:"kickedBack7d"`
	// PassRate30d is passes over decided verdicts of the last 30 days, 0 to 1,
	// and 0 when there were none.
	PassRate30d float64 `json:"passRate30d"`
}

// Windows are the instants every counter is measured between. All are UTC.
type Windows struct {
	Now        time.Time
	DayStart   time.Time
	MonthStart time.Time
	MonthEnd   time.Time
	// DaysInMonth is the length of the month of Now.
	DaysInMonth     int
	SLABefore       time.Time
	IntegritySince  time.Time
	KickedBackSince time.Time
	PassRateSince   time.Time
}

// WindowsAt computes the windows of now. The day and the month start at UTC
// midnight, so the cost counters are an indexed range over created_at.
func WindowsAt(now time.Time) Windows {
	now = now.UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := month.AddDate(0, 1, 0)
	return Windows{
		Now: now, DayStart: day, MonthStart: month, MonthEnd: end,
		DaysInMonth:     int(end.Sub(month).Hours() / 24),
		SLABefore:       now.Add(SLAAtRiskWindow),
		IntegritySince:  now.Add(-integrityWindow),
		KickedBackSince: now.Add(-kickedBackWindow),
		PassRateSince:   now.Add(-passRateWindow),
	}
}

// Store reads the counters of one project.
type Store interface {
	// Counters returns the dashboard of the project measured at w.Now.
	Counters(ctx context.Context, claims common.Claims, projectID string, w Windows) (Dashboard, error)
}

// Config is what Mount needs.
type Config struct {
	// Store reads the counters. A nil Store leaves the route unmounted.
	Store Store
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Mount registers GET /v1/dashboard on r, which sits inside the auth group.
func Mount(r chi.Router, cfg Config) {
	if cfg.Store == nil {
		return
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	r.Get(Path, httpx.Handle(handler(cfg.Store, now)))
}

func handler(store Store, now func() time.Time) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		claims, ok := auth.ClaimsFrom(r.Context())
		if !ok {
			return httpx.Unauthorized("authentication required")
		}
		projectID := auth.ProjectFrom(r.Context())
		if projectID == "" {
			return httpx.BadRequest("a project is required: use the X-Forge-Project header")
		}
		d, err := store.Counters(r.Context(), claims, projectID, WindowsAt(now()))
		if err != nil {
			return fmt.Errorf("dashboard: counters: %w", err)
		}
		return httpx.WriteJSON(w, http.StatusOK, normalise(d))
	}
}

// normalise makes the body complete: every work state present and the verdict
// list an array, whatever the store returned.
func normalise(d Dashboard) Dashboard {
	by := make(map[common.WorkState]int, len(common.WorkState("").Values()))
	for _, s := range common.WorkState("").Values() {
		by[s] = d.WorkQueue.ByState[s]
	}
	d.WorkQueue.ByState = by
	if d.LastVerdicts == nil {
		d.LastVerdicts = []Verdict{}
	}
	return d
}
