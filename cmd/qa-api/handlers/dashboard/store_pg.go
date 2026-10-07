package dashboard

import (
	"context"
	"database/sql"
	"math"
	"strconv"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	workq "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/queue"
)

// The counter queries. Each one starts from a project prefix and a state or a
// time range, so it runs on an index of 004 or 008 and its cost follows the
// window, not the table. SQLCost is exported so a test can EXPLAIN it.
const (
	// SQLCost sums the ledger of the current UTC month once, and the part of it
	// since midnight with a FILTER: one range scan on qa_work_ledger_project_day.
	SQLCost = `
SELECT COALESCE(SUM(cost_usd_micros) FILTER (WHERE created_at >= @day_start), 0)::bigint AS today,
       COALESCE(SUM(cost_usd_micros), 0)::bigint AS month
  FROM qa_work_ledger
 WHERE project_id = @project AND created_at >= @month_start AND created_at < @month_end`

	sqlWorkByState = `
SELECT state, count(*) AS n FROM qa_work_queue WHERE project_id = @project GROUP BY state`

	sqlKickedBack = `
SELECT count(*) FROM qa_work_queue
 WHERE project_id = @project AND state = 'kicked-back' AND updated_at >= @since`

	sqlManual = `
SELECT count(*) FILTER (WHERE state = 'pending') AS pending,
       count(*) FILTER (WHERE state = 'in_review') AS in_review,
       count(*) FILTER (WHERE sla_due_at IS NOT NULL AND sla_due_at <= @sla_before) AS sla_at_risk
  FROM qa_manual_queue
 WHERE project_id = @project AND state IN ('pending', 'in_review')`

	sqlLastVerdicts = `
SELECT r.ticket_ref, r.pass, v.overall, COALESCE(r.ended_at, r.started_at) AS at
  FROM qa_runs r JOIN qa_verdicts v ON v.run_id = r.id
 WHERE r.project_id = @project
 ORDER BY r.started_at DESC, r.id DESC
 LIMIT 10`

	// sqlVerdictStats reads the verdicts of the 30 day window once: the pass
	// rate over the decided ones and, within the last 7 days, the runs whose
	// integrity checks did not all pass.
	sqlVerdictStats = `
SELECT count(*) FILTER (WHERE v.overall IN ('pass', 'fail', 'risk', 'kicked_back')) AS decided,
       count(*) FILTER (WHERE v.overall = 'pass') AS passed,
       count(*) FILTER (WHERE r.started_at >= @integrity_since
                          AND v.payload -> 'integrity' @> '[{"passed": false}]'::jsonb) AS integrity_failures
  FROM qa_runs r JOIN qa_verdicts v ON v.run_id = r.id
 WHERE r.project_id = @project AND r.started_at >= @since`

	sqlOpenClarifications = `SELECT count(*) FROM qa_clarifications WHERE project_id = @project AND status = 'open'`
	sqlOpenApprovals      = `SELECT count(*) FROM qa_approvals WHERE project_id = @project AND state = 'pending'`
	sqlBudget             = `SELECT settings -> 'budget' ->> 'perDayUsd' FROM qa_projects WHERE id = @project`
)

// PGStore reads the counters from Postgres in one tenant transaction, so every
// counter sees the same snapshot and row level security applies.
type PGStore struct {
	db *db.DB
}

// NewPGStore returns a Store over d.
func NewPGStore(d *db.DB) *PGStore { return &PGStore{db: d} }

// Counters implements Store.
func (s *PGStore) Counters(ctx context.Context, claims common.Claims, projectID string, w Windows) (Dashboard, error) {
	var d Dashboard
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return load(tx, projectID, w, &d)
	})
	return d, err
}

func load(tx *gorm.DB, projectID string, w Windows, d *Dashboard) error {
	project := sql.Named("project", projectID)

	var states []struct {
		State string
		N     int
	}
	if err := tx.Raw(sqlWorkByState, project).Scan(&states).Error; err != nil {
		return err
	}
	d.WorkQueue.ByState = map[common.WorkState]int{}
	for _, row := range states {
		state := common.WorkState(row.State)
		d.WorkQueue.ByState[state] = row.N
		if workq.InFlight(state) {
			d.InFlight += row.N
		}
	}

	var manual struct{ Pending, InReview, SLAAtRisk int }
	if err := tx.Raw(sqlManual, project, sql.Named("sla_before", w.SLABefore)).Scan(&manual).Error; err != nil {
		return err
	}
	d.ManualQueue = ManualQueue{Pending: manual.Pending, InReview: manual.InReview, SLAAtRisk: manual.SLAAtRisk}

	var verdicts []struct {
		TicketRef string
		Pass      int
		Overall   string
		At        time.Time
	}
	if err := tx.Raw(sqlLastVerdicts, project).Scan(&verdicts).Error; err != nil {
		return err
	}
	d.LastVerdicts = make([]Verdict, 0, len(verdicts))
	for _, v := range verdicts {
		d.LastVerdicts = append(d.LastVerdicts, Verdict{TicketRef: v.TicketRef, Pass: v.Pass, Overall: common.Overall(v.Overall), At: v.At.UTC()})
	}

	var cost struct{ Today, Month int64 }
	err := tx.Raw(SQLCost, project, sql.Named("day_start", w.DayStart),
		sql.Named("month_start", w.MonthStart), sql.Named("month_end", w.MonthEnd)).Scan(&cost).Error
	if err != nil {
		return err
	}
	d.CostTodayUsdMicros, d.CostMonthUsdMicros = cost.Today, cost.Month

	var perDay sql.NullString
	if err := tx.Raw(sqlBudget, project).Scan(&perDay).Error; err != nil {
		return err
	}
	d.BudgetMonthUsdMicros = monthBudgetMicros(perDay.String, w.DaysInMonth)

	var stats struct{ Decided, Passed, IntegrityFailures int }
	err = tx.Raw(sqlVerdictStats, project, sql.Named("since", w.PassRateSince),
		sql.Named("integrity_since", w.IntegritySince)).Scan(&stats).Error
	if err != nil {
		return err
	}
	d.IntegrityFailures7d = stats.IntegrityFailures
	if stats.Decided > 0 {
		d.PassRate30d = float64(stats.Passed) / float64(stats.Decided)
	}

	if err := tx.Raw(sqlOpenClarifications, project).Scan(&d.OpenClarifications).Error; err != nil {
		return err
	}
	if err := tx.Raw(sqlOpenApprovals, project).Scan(&d.OpenApprovals).Error; err != nil {
		return err
	}
	return tx.Raw(sqlKickedBack, project, sql.Named("since", w.KickedBackSince)).Scan(&d.KickedBack7d).Error
}

// monthBudgetMicros turns the per-day budget of the project settings
// (budget.perDayUsd, US dollars) into micros for the whole month. An unset or
// unreadable budget is 0, meaning no budget is configured.
func monthBudgetMicros(perDayUsd string, daysInMonth int) int64 {
	if perDayUsd == "" {
		return 0
	}
	usd, err := strconv.ParseFloat(perDayUsd, 64)
	if err != nil || usd <= 0 || math.IsInf(usd, 0) || math.IsNaN(usd) {
		return 0
	}
	return int64(math.Round(usd*1e6)) * int64(daysInMonth)
}
