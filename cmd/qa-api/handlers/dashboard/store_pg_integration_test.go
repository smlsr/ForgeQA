//go:build integration

package dashboard

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
)

var at = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)

func mustExec(t *testing.T, tx *gorm.DB, q string, args ...any) {
	t.Helper()
	if err := tx.Exec(q, args...).Error; err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func ledger(t *testing.T, tx *gorm.DB, id, project string, micros int64, when time.Time) {
	t.Helper()
	mustExec(t, tx, `INSERT INTO qa_work_ledger (id, project_id, kind, tokens_in, tokens_out, cost_usd_micros, created_at)
		VALUES (?, ?, 'model', 10, 5, ?, ?)`, id, project, micros, when)
}

func run(t *testing.T, tx *gorm.DB, id, project, ticket string, pass int, started time.Time) {
	t.Helper()
	mustExec(t, tx, `INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger, started_at)
		VALUES (?, ?, ?, ?, 'server', 'done', 'api', ?)`, id, project, ticket, pass, started)
}

func verdict(t *testing.T, tx *gorm.DB, runID, overall, payload string) {
	t.Helper()
	mustExec(t, tx, `INSERT INTO qa_verdicts (id, run_id, overall, payload) VALUES (?, ?, ?, ?::jsonb)`, "v-"+runID, runID, overall, payload)
}

func TestDashboard_AC3_CostTodayAndMonthFromTheIndexedLedgerRange(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		ledger(t, tx, "l1", dbtest.ProjectHOS, 1_000_000, at.Add(-3*time.Hour))
		ledger(t, tx, "l2", dbtest.ProjectHOS, 250_000, at.Add(-1*time.Hour))
		ledger(t, tx, "l3", dbtest.ProjectHOS, 5_000_000, at.Add(-24*time.Hour))
		ledger(t, tx, "l-prev-month", dbtest.ProjectHOS, 9_000_000, time.Date(2026, 9, 30, 23, 59, 59, 0, time.UTC))
		ledger(t, tx, "l-next-month", dbtest.ProjectHOS, 9_000_000, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
		ledger(t, tx, "l-other", dbtest.ProjectLoom, 7_000_000, at)
	})

	d, err := NewPGStore(env.DB).Counters(context.Background(), dbtest.Claims(dbtest.TenantOne, ""), dbtest.ProjectHOS, WindowsAt(at))
	if err != nil {
		t.Fatal(err)
	}
	if d.CostTodayUsdMicros != 1_250_000 {
		t.Errorf("costTodayUsdMicros = %d, want 1250000", d.CostTodayUsdMicros)
	}
	if d.CostMonthUsdMicros != 6_250_000 {
		t.Errorf("costMonthUsdMicros = %d, want 6250000 (today plus yesterday, nothing from other months or projects)", d.CostMonthUsdMicros)
	}

	var daily []struct {
		Day  time.Time
		Cost int64
	}
	err = env.DB.WithTenant(context.Background(), dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT day, cost_usd_micros AS cost FROM qa_ledger_daily WHERE project_id = ? AND day >= '2026-10-01' AND day < '2026-11-01' ORDER BY day`, dbtest.ProjectHOS).Scan(&daily).Error
	})
	if err != nil || len(daily) != 2 || daily[0].Cost != 5_000_000 || daily[1].Cost != 1_250_000 {
		t.Errorf("qa_ledger_daily = %+v, %v", daily, err)
	}
	var other int
	_ = env.DB.WithTenant(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM qa_ledger_daily WHERE project_id = ?`, dbtest.ProjectHOS).Scan(&other).Error
	})
	if other != 0 {
		t.Errorf("tenant t2 reads %d daily rollup rows of a t1 project: the view must run with the caller's row level security", other)
	}
}

// explain returns the plan of query with sequential scans disabled, so a scan
// that remains is one no index can serve.
func explain(t *testing.T, env *dbtest.Env, query string, args ...any) string {
	t.Helper()
	var lines []string
	err := env.DB.WithTenant(context.Background(), dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL enable_seqscan = off").Error; err != nil {
			return err
		}
		return tx.Raw("EXPLAIN "+query, args...).Scan(&lines).Error
	})
	if err != nil {
		t.Fatalf("EXPLAIN %s: %v", query, err)
	}
	return strings.Join(lines, "\n")
}

func TestDashboard_AC3_ExplainShowsIndexUseForEveryCounterQuery(t *testing.T) {
	env := dbtest.New(t)
	w := WindowsAt(at)
	project := sql.Named("project", dbtest.ProjectHOS)
	cases := []struct {
		name  string
		query string
		args  []any
		index string
	}{
		{"cost", SQLCost, []any{project, sql.Named("day_start", w.DayStart), sql.Named("month_start", w.MonthStart), sql.Named("month_end", w.MonthEnd)}, "qa_work_ledger_project_day"},
		{"work by state", sqlWorkByState, []any{project}, "qa_work_queue_"},
		{"kicked back", sqlKickedBack, []any{project, sql.Named("since", w.KickedBackSince)}, "qa_work_queue_"},
		{"manual", sqlManual, []any{project, sql.Named("sla_before", w.SLABefore)}, "qa_manual_queue_project_state"},
		{"last verdicts", sqlLastVerdicts, []any{project}, "qa_runs_project_started"},
		{"verdict stats", sqlVerdictStats, []any{project, sql.Named("since", w.PassRateSince), sql.Named("integrity_since", w.IntegritySince)}, "qa_runs_project_started"},
		{"clarifications", sqlOpenClarifications, []any{project}, "qa_clarifications_project_status"},
		{"approvals", sqlOpenApprovals, []any{project}, "qa_approvals_project_state"},
	}
	for _, c := range cases {
		plan := explain(t, env, c.query, c.args...)
		if !strings.Contains(plan, c.index) {
			t.Errorf("%s: plan does not use %s:\n%s", c.name, c.index, plan)
		}
		if strings.Contains(plan, "Seq Scan") {
			t.Errorf("%s: plan scans a table sequentially even with seq scans disabled:\n%s", c.name, plan)
		}
	}
}

func TestDashboard_PostgresCounters(t *testing.T) {
	env := dbtest.New(t)
	started := at.Add(-2 * time.Hour)
	env.Admin(func(tx *gorm.DB) {
		mustExec(t, tx, `UPDATE qa_projects SET settings = '{"budget": {"perDayUsd": 10}}' WHERE id = ?`, dbtest.ProjectHOS)

		for i, s := range []string{"queued", "running", "running", "awaiting_clarification", "awaiting_plan_approval", "done", "failed"} {
			id := "w" + string(rune('a'+i))
			run(t, tx, "r-"+id, dbtest.ProjectHOS, "FQA-W"+id, 1, started)
			mustExec(t, tx, `INSERT INTO qa_work_queue (id, project_id, run_id, ticket_ref, state, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
				id, dbtest.ProjectHOS, "r-"+id, "FQA-W"+id, s, at)
		}
		mustExec(t, tx, `INSERT INTO qa_work_queue (id, project_id, ticket_ref, state, updated_at) VALUES
			('kb-new', ?, 'FQA-K1', 'kicked-back', ?), ('kb-old', ?, 'FQA-K2', 'kicked-back', ?)`,
			dbtest.ProjectHOS, at.Add(-24*time.Hour), dbtest.ProjectHOS, at.Add(-10*24*time.Hour))

		for i, q := range []struct {
			state string
			due   time.Time
		}{{"pending", at.Add(2 * time.Hour)}, {"pending", at.Add(30 * time.Hour)}, {"in_review", at.Add(-time.Hour)}, {"accepted", at.Add(-time.Hour)}} {
			id := "m" + string(rune('a'+i))
			run(t, tx, "r-"+id, dbtest.ProjectHOS, "FQA-"+id, 1, started)
			mustExec(t, tx, `INSERT INTO qa_manual_queue (id, project_id, run_id, state, sla_due_at) VALUES (?, ?, ?, ?, ?)`, id, dbtest.ProjectHOS, "r-"+id, q.state, q.due)
		}

		for i := 0; i < 12; i++ {
			id := "v" + string(rune('a'+i))
			run(t, tx, "r-"+id, dbtest.ProjectHOS, "FQA-"+id, i+1, at.Add(-time.Duration(i+1)*time.Hour))
			overall := "pass"
			if i%4 == 3 {
				overall = "fail"
			}
			verdict(t, tx, "r-"+id, overall, `{"integrity":[{"check":"path-allowlist","passed":true}]}`)
		}
		run(t, tx, "r-intg", dbtest.ProjectHOS, "FQA-INTG", 1, at.Add(-3*24*time.Hour))
		verdict(t, tx, "r-intg", "risk", `{"integrity":[{"check":"assertion-density","passed":false}]}`)
		run(t, tx, "r-intg-old", dbtest.ProjectHOS, "FQA-INTG2", 1, at.Add(-20*24*time.Hour))
		verdict(t, tx, "r-intg-old", "fail", `{"integrity":[{"check":"assertion-density","passed":false}]}`)
		run(t, tx, "r-running", dbtest.ProjectHOS, "FQA-RUN", 1, at.Add(-time.Hour))
		verdict(t, tx, "r-running", "running", `{}`)
		run(t, tx, "r-ancient", dbtest.ProjectHOS, "FQA-OLD", 1, at.Add(-45*24*time.Hour))
		verdict(t, tx, "r-ancient", "fail", `{}`)

		mustExec(t, tx, `INSERT INTO qa_clarifications (id, project_id, run_id, stage, questions, status) VALUES
			('c1', ?, 'r-wa', 'S01', '[]', 'open'), ('c2', ?, 'r-wa', 'S01', '[]', 'open'), ('c3', ?, 'r-wa', 'S01', '[]', 'answered')`,
			dbtest.ProjectHOS, dbtest.ProjectHOS, dbtest.ProjectHOS)
		mustExec(t, tx, `INSERT INTO qa_approvals (id, project_id, run_id, kind, state, requested_by) VALUES
			('a1', ?, 'r-wa', 'plan', 'pending', 'agent'), ('a2', ?, NULL, 'memory', 'pending', 'agent'), ('a3', ?, 'r-wa', 'plan', 'approved', 'agent')`,
			dbtest.ProjectHOS, dbtest.ProjectHOS, dbtest.ProjectHOS)
	})

	d, err := NewPGStore(env.DB).Counters(context.Background(), dbtest.Claims(dbtest.TenantOne, ""), dbtest.ProjectHOS, WindowsAt(at))
	if err != nil {
		t.Fatal(err)
	}
	if d.InFlight != 4 {
		t.Errorf("inFlight = %d, want 4 (2 running + 2 awaiting)", d.InFlight)
	}
	by := d.WorkQueue.ByState
	if by[common.WorkStateQueued] != 1 || by[common.WorkStateRunning] != 2 || by[common.WorkStateAwaitingClarification] != 1 ||
		by[common.WorkStateAwaitingPlanApproval] != 1 || by[common.WorkStateDone] != 1 || by[common.WorkStateFailed] != 1 || by[common.WorkStateKickedBack] != 2 {
		t.Errorf("byState = %v", by)
	}
	if d.KickedBack7d != 1 {
		t.Errorf("kickedBack7d = %d, want 1", d.KickedBack7d)
	}
	if d.ManualQueue != (ManualQueue{Pending: 2, InReview: 1, SLAAtRisk: 2}) {
		t.Errorf("manualQueue = %+v, want 2 pending, 1 in review, 2 at risk (due in 2h, overdue)", d.ManualQueue)
	}
	if len(d.LastVerdicts) != LastVerdicts {
		t.Fatalf("lastVerdicts has %d entries, want %d", len(d.LastVerdicts), LastVerdicts)
	}
	if first := d.LastVerdicts[0]; first.TicketRef != "FQA-va" && first.TicketRef != "FQA-RUN" || first.At.IsZero() {
		t.Errorf("lastVerdicts[0] = %+v", first)
	}
	if d.IntegrityFailures7d != 1 {
		t.Errorf("integrityFailures7d = %d, want 1 (the 20 day old one is outside the window)", d.IntegrityFailures7d)
	}
	// 30 day window, decided only: 9 pass + 3 fail (the twelve), 1 risk, 1 fail (20 days old); running and the 45 day old verdict are out.
	if want := 9.0 / 14.0; d.PassRate30d < want-1e-9 || d.PassRate30d > want+1e-9 {
		t.Errorf("passRate30d = %v, want %v", d.PassRate30d, want)
	}
	if d.OpenClarifications != 2 || d.OpenApprovals != 2 {
		t.Errorf("open clarifications %d approvals %d, want 2 and 2", d.OpenClarifications, d.OpenApprovals)
	}
	if want := int64(10_000_000 * 31); d.BudgetMonthUsdMicros != want {
		t.Errorf("budgetMonthUsdMicros = %d, want %d (10 USD a day, 31 days)", d.BudgetMonthUsdMicros, want)
	}

	empty, err := NewPGStore(env.DB).Counters(context.Background(), dbtest.Claims(dbtest.TenantOne, ""), dbtest.ProjectLoom, WindowsAt(at))
	if err != nil {
		t.Fatal(err)
	}
	if empty.InFlight != 0 || empty.CostMonthUsdMicros != 0 || empty.BudgetMonthUsdMicros != 0 || empty.PassRate30d != 0 || len(empty.LastVerdicts) != 0 {
		t.Errorf("empty project = %+v", empty)
	}
	hidden, err := NewPGStore(env.DB).Counters(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""), dbtest.ProjectHOS, WindowsAt(at))
	if err != nil || hidden.InFlight != 0 || hidden.OpenApprovals != 0 || hidden.BudgetMonthUsdMicros != 0 {
		t.Errorf("tenant t2 reads %+v, %v from a t1 project", hidden, err)
	}
}

func TestDashboard_MonthBudgetFromTheDailyBudget(t *testing.T) {
	cases := []struct {
		in   string
		days int
		want int64
	}{
		{"", 31, 0}, {"0", 31, 0}, {"-5", 30, 0}, {"abc", 30, 0}, {"NaN", 30, 0}, {"Inf", 30, 0},
		{"10", 31, 310_000_000}, {"0.5", 28, 14_000_000}, {"12.345678", 30, 12_345_678 * 30},
	}
	for _, c := range cases {
		if got := monthBudgetMicros(c.in, c.days); got != c.want {
			t.Errorf("monthBudgetMicros(%q, %d) = %d, want %d", c.in, c.days, got, c.want)
		}
	}
}
