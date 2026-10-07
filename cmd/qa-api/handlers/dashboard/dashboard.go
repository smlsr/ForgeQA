// Package dashboard serves the counters of screen 01: GET /v1/dashboard.
//
// Every counter is a read-only aggregation over an indexed range, never a scan
// of a table that only grows: cost comes from the qa_ledger_daily rollup, the
// verdict figures from runs that ended inside a time window, the queue depths
// from state indexes. The handler never changes a row.
package dashboard

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	libqueue "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/queue"
)

const (
	// Path is the route of the dashboard.
	Path = "/v1/dashboard"

	// SLAAtRiskWindow is how close a manual item's SLA must be, or past, to count as at risk.
	SLAAtRiskWindow = 4 * time.Hour
	// FinalWindow is how far back finished work items (done, failed, kicked-back) are counted.
	FinalWindow = 7 * 24 * time.Hour
	// IntegrityWindow is the period of integrityFailures7d.
	IntegrityWindow = 7 * 24 * time.Hour
	// PassRateWindow is the period of passRate30d.
	PassRateWindow = 30 * 24 * time.Hour
	// LastVerdicts is how many verdicts the dashboard lists.
	LastVerdicts = 10
)

// ManualQueue counts the human inbox.
type ManualQueue struct {
	Pending   int `json:"pending"`
	InReview  int `json:"inReview"`
	SLAAtRisk int `json:"slaAtRisk"`
}

// WorkQueue counts the agent queue.
type WorkQueue struct {
	// ByState has an entry for every common.WorkState. Active states count
	// every item; done, failed and kicked-back count the last seven days.
	ByState map[common.WorkState]int `json:"byState"`
}

// Verdict is one entry of lastVerdicts.
type Verdict struct {
	TicketRef string    `json:"ticketRef"`
	Pass      int       `json:"pass"`
	Overall   string    `json:"overall"`
	At        time.Time `json:"at"`
}

// Counters is the body of GET /v1/dashboard.
type Counters struct {
	InFlight             int         `json:"inFlight"`
	WorkQueue            WorkQueue   `json:"workQueue"`
	ManualQueue          ManualQueue `json:"manualQueue"`
	LastVerdicts         []Verdict   `json:"lastVerdicts"`
	CostTodayUSDMicros   int64       `json:"costTodayUsdMicros"`
	CostMonthUSDMicros   int64       `json:"costMonthUsdMicros"`
	BudgetMonthUSDMicros int64       `json:"budgetMonthUsdMicros"`
	IntegrityFailures7d  int         `json:"integrityFailures7d"`
	OpenClarifications   int         `json:"openClarifications"`
	OpenApprovals        int         `json:"openApprovals"`
	KickedBack7d         int         `json:"kickedBack7d"`
	// PassRate30d is passed verdicts over final verdicts, 0 to 1; null when no run ended in the window.
	PassRate30d *float64 `json:"passRate30d"`
}

// Store reads the counters of one project as of now.
type Store interface {
	Counters(ctx context.Context, claims common.Claims, projectID string, now time.Time) (Counters, error)
}

// Config is what Mount needs.
type Config struct {
	Store Store
	// Claims returns the caller's claims put on the context by the Bearer middleware.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project returns the project id the Project middleware verified.
	Project func(ctx context.Context) string
	// Now is the clock; nil is time.Now. Days and months are UTC.
	Now func() time.Time
}

// Mount registers GET /v1/dashboard on r.
func Mount(r chi.Router, cfg Config) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	r.Get(Path, httpx.Handle(handler(cfg)))
}

func handler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		claims, ok := cfg.Claims(r.Context())
		if !ok {
			return httpx.Unauthorized("authentication required")
		}
		projectID := cfg.Project(r.Context())
		if projectID == "" {
			return httpx.BadRequest("a project is required: use the X-Forge-Project header")
		}
		c, err := cfg.Store.Counters(r.Context(), claims, projectID, cfg.Now().UTC())
		if err != nil {
			return fmt.Errorf("dashboard counters: %w", err)
		}
		if c.LastVerdicts == nil {
			c.LastVerdicts = []Verdict{}
		}
		byState := make(map[common.WorkState]int, len(libqueue.States()))
		for _, s := range libqueue.States() {
			byState[s] = c.WorkQueue.ByState[s]
		}
		c.WorkQueue.ByState = byState
		return httpx.WriteJSON(w, http.StatusOK, c)
	}
}
