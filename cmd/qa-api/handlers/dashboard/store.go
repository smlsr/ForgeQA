package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

const dayLayout = "2006-01-02"

// activeStates are counted in full: they are the live queue and stay small.
var activeStates = []string{
	string(common.WorkStateQueued), string(common.WorkStateRunning),
	string(common.WorkStateAwaitingClarification), string(common.WorkStateAwaitingPlanApproval),
	string(common.WorkStateAwaitingStepsAccept), string(common.WorkStateWaitingAuthor),
}

// finishedStates only grow, so they are counted over FinalWindow.
var finishedStates = []string{
	string(common.WorkStateDone), string(common.WorkStateKickedBack), string(common.WorkStateFailed),
}

// inFlightStates are the states of work an agent holds right now.
var inFlightStates = map[common.WorkState]bool{
	common.WorkStateRunning:               true,
	common.WorkStateAwaitingClarification: true,
	common.WorkStateAwaitingPlanApproval:  true,
	common.WorkStateAwaitingStepsAccept:   true,
}

// costSQL reads the cost counters from the daily rollup: a range over the
// (project_id, day) primary key, so the work is O(days of the month).
const costSQL = `SELECT
	COALESCE(SUM(cost_usd_micros) FILTER (WHERE day = ?::date), 0) AS today,
	COALESCE(SUM(cost_usd_micros), 0) AS month
FROM qa_ledger_daily WHERE project_id = ? AND day >= ?::date AND day <= ?::date`

// GormStore reads the counters through db.WithTenant, so row level security
// limits every query to the caller's tenant; each query also names the project.
type GormStore struct{ db *db.DB }

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

type stateCount struct {
	State string `gorm:"column:state"`
	N     int    `gorm:"column:n"`
}

type manualCounts struct {
	Pending   int `gorm:"column:pending"`
	InReview  int `gorm:"column:in_review"`
	SLAAtRisk int `gorm:"column:sla_at_risk"`
}

type verdictRow struct {
	TicketRef string    `gorm:"column:ticket_ref"`
	Pass      int       `gorm:"column:pass"`
	Overall   string    `gorm:"column:overall"`
	At        time.Time `gorm:"column:at"`
}

type verdictStats struct {
	Passed            int `gorm:"column:passed"`
	Finished          int `gorm:"column:finished"`
	IntegrityFailures int `gorm:"column:integrity_failures"`
}

type costRow struct {
	Today int64 `gorm:"column:today"`
	Month int64 `gorm:"column:month"`
}

// Counters implements Store.
func (s *GormStore) Counters(ctx context.Context, claims common.Claims, projectID string, now time.Time) (Counters, error) {
	now = now.UTC()
	today := now.Format(dayLayout)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	c := Counters{WorkQueue: WorkQueue{ByState: map[common.WorkState]int{}}}

	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		var active, finished []stateCount
		if err := tx.Raw(`SELECT state, count(*) AS n FROM qa_work_queue
			WHERE project_id = ? AND state IN ? GROUP BY state`, projectID, activeStates).Scan(&active).Error; err != nil {
			return fmt.Errorf("work queue depths: %w", err)
		}
		if err := tx.Raw(`SELECT state, count(*) AS n FROM qa_work_queue
			WHERE project_id = ? AND updated_at >= ? AND state IN ? GROUP BY state`,
			projectID, now.Add(-FinalWindow), finishedStates).Scan(&finished).Error; err != nil {
			return fmt.Errorf("finished work: %w", err)
		}
		for _, sc := range append(active, finished...) {
			state := common.WorkState(sc.State)
			c.WorkQueue.ByState[state] = sc.N
			if inFlightStates[state] {
				c.InFlight += sc.N
			}
		}
		c.KickedBack7d = c.WorkQueue.ByState[common.WorkStateKickedBack]

		var manual manualCounts
		if err := tx.Raw(`SELECT
				count(*) FILTER (WHERE state = 'pending') AS pending,
				count(*) FILTER (WHERE state = 'in_review') AS in_review,
				count(*) FILTER (WHERE sla_due_at IS NOT NULL AND sla_due_at <= ?) AS sla_at_risk
			FROM qa_manual_queue WHERE project_id = ? AND state IN ('pending', 'in_review')`,
			now.Add(SLAAtRiskWindow), projectID).Scan(&manual).Error; err != nil {
			return fmt.Errorf("manual queue: %w", err)
		}
		c.ManualQueue = ManualQueue{Pending: manual.Pending, InReview: manual.InReview, SLAAtRisk: manual.SLAAtRisk}

		var last []verdictRow
		if err := tx.Raw(`SELECT r.ticket_ref, r.pass, v.overall, r.ended_at AS at
			FROM qa_runs r JOIN qa_verdicts v ON v.run_id = r.id
			WHERE r.project_id = ? AND r.ended_at IS NOT NULL AND v.overall <> 'running'
			ORDER BY r.ended_at DESC, r.id DESC LIMIT ?`, projectID, LastVerdicts).Scan(&last).Error; err != nil {
			return fmt.Errorf("last verdicts: %w", err)
		}
		for _, v := range last {
			c.LastVerdicts = append(c.LastVerdicts, Verdict{TicketRef: v.TicketRef, Pass: v.Pass, Overall: v.Overall, At: v.At.UTC()})
		}

		var stats verdictStats
		if err := tx.Raw(`SELECT
				count(*) FILTER (WHERE v.overall = 'pass') AS passed,
				count(*) FILTER (WHERE v.overall IN ('pass', 'fail', 'risk', 'kicked_back')) AS finished,
				count(*) FILTER (WHERE r.ended_at >= ? AND EXISTS (
					SELECT 1 FROM jsonb_array_elements(
						CASE WHEN jsonb_typeof(v.payload -> 'integrity') = 'array' THEN v.payload -> 'integrity' ELSE '[]'::jsonb END
					) AS e WHERE e ->> 'passed' = 'false')) AS integrity_failures
			FROM qa_runs r JOIN qa_verdicts v ON v.run_id = r.id
			WHERE r.project_id = ? AND r.ended_at >= ?`,
			now.Add(-IntegrityWindow), projectID, now.Add(-PassRateWindow)).Scan(&stats).Error; err != nil {
			return fmt.Errorf("verdict stats: %w", err)
		}
		c.IntegrityFailures7d = stats.IntegrityFailures
		if stats.Finished > 0 {
			rate := float64(stats.Passed) / float64(stats.Finished)
			c.PassRate30d = &rate
		}

		var cost costRow
		if err := tx.Raw(costSQL,
			today, projectID, monthStart.Format(dayLayout), today).Scan(&cost).Error; err != nil {
			return fmt.Errorf("ledger rollup: %w", err)
		}
		c.CostTodayUSDMicros, c.CostMonthUSDMicros = cost.Today, cost.Month

		var project models.Project
		if err := tx.Select("quotas", "settings").Where("id = ?", projectID).Take(&project).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("project budget: %w", err)
		}
		c.BudgetMonthUSDMicros = monthlyBudget(project.Quotas, project.Settings, daysIn(monthStart))

		counts := struct {
			Clarifications int `gorm:"column:clarifications"`
			Approvals      int `gorm:"column:approvals"`
		}{}
		if err := tx.Raw(`SELECT
				(SELECT count(*) FROM qa_clarifications WHERE project_id = ? AND status = 'open') AS clarifications,
				(SELECT count(*) FROM qa_approvals WHERE project_id = ? AND state = 'pending') AS approvals`,
			projectID, projectID).Scan(&counts).Error; err != nil {
			return fmt.Errorf("open requests: %w", err)
		}
		c.OpenClarifications, c.OpenApprovals = counts.Clarifications, counts.Approvals
		return nil
	})
	if err != nil {
		return Counters{}, fmt.Errorf("dashboard: project %s: %w", projectID, err)
	}
	return c, nil
}

func daysIn(monthStart time.Time) int {
	return monthStart.AddDate(0, 1, 0).Add(-time.Hour).Day()
}

// monthlyBudget is quotas.budgetMonthUsdMicros when set, otherwise
// settings.budget.perDayUsd for every day of the month, otherwise 0.
func monthlyBudget(quotas, settings []byte, days int) int64 {
	var q struct {
		BudgetMonthUSDMicros *int64 `json:"budgetMonthUsdMicros"`
	}
	if len(quotas) > 0 && json.Unmarshal(quotas, &q) == nil && q.BudgetMonthUSDMicros != nil && *q.BudgetMonthUSDMicros > 0 {
		return *q.BudgetMonthUSDMicros
	}
	var st struct {
		Budget struct {
			PerDayUSD float64 `json:"perDayUsd"`
		} `json:"budget"`
	}
	if len(settings) > 0 && json.Unmarshal(settings, &st) == nil && st.Budget.PerDayUSD > 0 {
		return int64(math.Round(st.Budget.PerDayUSD * 1e6 * float64(days)))
	}
	return 0
}
