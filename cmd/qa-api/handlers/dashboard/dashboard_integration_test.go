//go:build integration

package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// Needs the compose Postgres with db/migrations applied through 008
// (make schema); DATABASE_URL overrides the default URL.

var (
	now       = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	ctx       = context.Background()
	claimsT1  = dbtest.Claims(dbtest.TenantOne, "")
	claimsT2  = dbtest.Claims(dbtest.TenantTwo, "")
	hour      = time.Hour
	day       = 24 * time.Hour
	ledgerSeq int
)

func ledger(t *testing.T, tx *gorm.DB, project string, at time.Time, micros int64) {
	t.Helper()
	ledgerSeq++
	in, out := 100, 50
	row := models.WorkLedger{ID: fmt.Sprintf("led-%d", ledgerSeq), ProjectID: project, Kind: "model", TokensIn: &in, TokensOut: &out, CostUSDMicros: &micros, CreatedAt: at}
	if err := tx.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
}

func TestDashboardIntegration_AC3_CostFromTheDailyRollupUsesTheIndex(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		ledger(t, tx, dbtest.ProjectHOS, now.Add(-3*hour), 1_000_000)
		ledger(t, tx, dbtest.ProjectHOS, now.Add(-hour), 250_000)
		ledger(t, tx, dbtest.ProjectHOS, now.Add(-13*hour), 5_000_000)
		ledger(t, tx, dbtest.ProjectHOS, time.Date(2026, 9, 30, 22, 0, 0, 0, time.UTC), 9_000_000)
		ledger(t, tx, dbtest.ProjectLoom, now.Add(-hour), 7_000_000)
	})
	store := NewGormStore(env.DB)

	c, err := store.Counters(ctx, claimsT1, dbtest.ProjectHOS, now)
	if err != nil {
		t.Fatal(err)
	}
	if c.CostTodayUSDMicros != 1_250_000 {
		t.Errorf("costTodayUsdMicros = %d, want 1250000", c.CostTodayUSDMicros)
	}
	if c.CostMonthUSDMicros != 6_250_000 {
		t.Errorf("costMonthUsdMicros = %d, want 6250000 (today and yesterday, not September, not p-loom)", c.CostMonthUSDMicros)
	}

	var plan []string
	err = env.WithTenant(ctx, claimsT1, func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL enable_seqscan = off").Error; err != nil {
			return err
		}
		return tx.Raw("EXPLAIN "+costSQL, "2026-10-15", dbtest.ProjectHOS, "2026-10-01", "2026-10-15").Scan(&plan).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(plan, "\n")
	if !strings.Contains(text, "Index") || !strings.Contains(text, "qa_ledger_daily_pkey") {
		t.Errorf("cost query does not use the (project_id, day) index:\n%s", text)
	}
	if strings.Contains(text, "qa_work_ledger") || strings.Contains(text, "Seq Scan") {
		t.Errorf("cost query touches the ledger table or scans:\n%s", text)
	}
}

func TestDashboardIntegration_AC3_TriggerKeepsTheRollupInStep(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		ledger(t, tx, dbtest.ProjectHOS, now, 100)
		ledger(t, tx, dbtest.ProjectHOS, now.Add(-time.Minute), 23)
		zero := models.WorkLedger{ID: "led-nil", ProjectID: dbtest.ProjectHOS, Kind: "wall", CreatedAt: now}
		if err := tx.Create(&zero).Error; err != nil {
			t.Fatal(err)
		}
		var d models.LedgerDaily
		if err := tx.Where("project_id = ? AND day = ?", dbtest.ProjectHOS, "2026-10-15").Take(&d).Error; err != nil {
			t.Fatal(err)
		}
		if d.CostUSDMicros != 123 || d.TokensIn != 200 || d.TokensOut != 100 {
			t.Errorf("rollup = %+v, want cost 123, tokens 200/100 (a row without cost adds zero)", d)
		}
	})
}

func seedCounters(t *testing.T, env *dbtest.Env) {
	t.Helper()
	env.Admin(func(tx *gorm.DB) {
		create := func(v any) {
			t.Helper()
			if err := tx.Create(v).Error; err != nil {
				t.Fatal(err)
			}
		}
		item := func(id string, state common.WorkState, age time.Duration) {
			t.Helper()
			create(&models.WorkQueueItem{ID: id, ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-" + id, State: string(state), UpdatedAt: now.Add(-age)})
		}
		item("q1", common.WorkStateQueued, hour)
		item("q2", common.WorkStateQueued, 40*day)
		item("r1", common.WorkStateRunning, hour)
		item("c1", common.WorkStateAwaitingClarification, 2*hour)
		item("p1", common.WorkStateAwaitingPlanApproval, 2*hour)
		item("w1", common.WorkStateWaitingAuthor, 20*day)
		item("d1", common.WorkStateDone, hour)
		item("d2", common.WorkStateDone, 3*day)
		item("d3", common.WorkStateDone, 30*day)
		item("k1", common.WorkStateKickedBack, 2*day)
		item("k2", common.WorkStateKickedBack, 10*day)
		item("f1", common.WorkStateFailed, 6*day)
		create(&models.WorkQueueItem{ID: "other", ProjectID: dbtest.ProjectLoom, TicketRef: "LOOM-1", State: "running", UpdatedAt: now})

		newRun := func(id, ticket string, pass int, ended *time.Time) {
			t.Helper()
			create(&models.Run{ID: id, ProjectID: dbtest.ProjectHOS, TicketRef: ticket, Pass: pass, Mode: "fresh", Status: "done", Trigger: "manual", StartedAt: now.Add(-48 * day), EndedAt: ended})
		}
		manual := func(id, state string, sla *time.Time) {
			t.Helper()
			newRun("mr-"+id, "FQA-M"+id, 1, nil)
			create(&models.ManualQueueItem{ID: id, ProjectID: dbtest.ProjectHOS, RunID: "mr-" + id, State: state, SLADueAt: sla})
		}
		at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
		manual("m1", "pending", at(hour))
		manual("m2", "pending", at(10*hour))
		manual("m3", "in_review", at(-hour))
		manual("m4", "accepted", at(-hour))
		manual("m5", "pending", nil)

		verdict := func(i int, overall string, ended time.Time, integrityFailed bool) {
			t.Helper()
			id := fmt.Sprintf("v%d", i)
			newRun(id, "FQA-V"+fmt.Sprint(i), i, &ended)
			payload := map[string]any{"overall": overall, "pass": i, "projectId": dbtest.ProjectHOS, "runId": id, "ticketRef": "FQA-V" + fmt.Sprint(i)}
			if integrityFailed {
				payload["integrity"] = []map[string]any{{"check": "path-allowlist", "passed": true}, {"check": "assertion-density", "passed": false}}
			} else {
				payload["integrity"] = []map[string]any{{"check": "path-allowlist", "passed": true}}
			}
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			create(&models.Verdict{ID: "vd-" + id, RunID: id, Overall: overall, Payload: raw})
		}
		overall := []string{"pass", "fail", "pass", "risk", "pass", "kicked_back", "pass", "pass", "pass", "pass", "pass", "pass"}
		for i, o := range overall {
			verdict(i+1, o, now.Add(-time.Duration(i+1)*hour), i == 1)
		}
		verdict(20, "fail", now.Add(-10*day), true)
		verdict(21, "pass", now.Add(-40*day), true)

		for _, c := range []models.Clarification{
			{ID: "cl1", ProjectID: dbtest.ProjectHOS, RunID: "v1", Stage: "S02", Questions: []byte(`[]`), Status: "open"},
			{ID: "cl2", ProjectID: dbtest.ProjectHOS, RunID: "v2", Stage: "S02", Questions: []byte(`[]`), Status: "open"},
			{ID: "cl3", ProjectID: dbtest.ProjectHOS, RunID: "v3", Stage: "S02", Questions: []byte(`[]`), Status: "answered"},
		} {
			create(&c)
		}
		for i, state := range []string{"pending", "pending", "pending", "approved", "rejected"} {
			create(&models.Approval{ID: fmt.Sprintf("ap%d", i), ProjectID: dbtest.ProjectHOS, Kind: "memory", State: state, RequestedBy: "agent"})
		}
		if err := tx.Model(&models.Project{}).Where("id = ?", dbtest.ProjectHOS).Update("quotas", []byte(`{"budgetMonthUsdMicros":200000000}`)).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Model(&models.Project{}).Where("id = ?", dbtest.ProjectLoom).Update("settings", []byte(`{"budget":{"perDayUsd":4}}`)).Error; err != nil {
			t.Fatal(err)
		}
	})
}

func TestDashboardIntegration_AC5_CountersComeFromTheRows(t *testing.T) {
	env := dbtest.New(t)
	seedCounters(t, env)
	store := NewGormStore(env.DB)

	c, err := store.Counters(ctx, claimsT1, dbtest.ProjectHOS, now)
	if err != nil {
		t.Fatal(err)
	}
	wantStates := map[common.WorkState]int{
		common.WorkStateQueued: 2, common.WorkStateRunning: 1, common.WorkStateAwaitingClarification: 1,
		common.WorkStateAwaitingPlanApproval: 1, common.WorkStateWaitingAuthor: 1,
		common.WorkStateDone: 2, common.WorkStateKickedBack: 1, common.WorkStateFailed: 1,
	}
	for _, s := range common.WorkState("").Values() {
		if c.WorkQueue.ByState[s] != wantStates[s] {
			t.Errorf("byState[%s] = %d, want %d", s, c.WorkQueue.ByState[s], wantStates[s])
		}
	}
	if c.InFlight != 3 || c.KickedBack7d != 1 {
		t.Errorf("inFlight %d (want 3), kickedBack7d %d (want 1)", c.InFlight, c.KickedBack7d)
	}
	if c.ManualQueue != (ManualQueue{Pending: 3, InReview: 1, SLAAtRisk: 2}) {
		t.Errorf("manualQueue = %+v, want pending 3, inReview 1, slaAtRisk 2", c.ManualQueue)
	}
	if len(c.LastVerdicts) != LastVerdicts {
		t.Fatalf("lastVerdicts = %d, want %d", len(c.LastVerdicts), LastVerdicts)
	}
	for i, v := range c.LastVerdicts {
		if v.TicketRef != fmt.Sprintf("FQA-V%d", i+1) || v.Pass != i+1 || !v.At.Equal(now.Add(-time.Duration(i+1)*hour)) {
			t.Errorf("lastVerdicts[%d] = %+v, want the %dth newest", i, v, i+1)
		}
	}
	if c.LastVerdicts[0].Overall != "pass" || c.LastVerdicts[1].Overall != "fail" {
		t.Errorf("overall of the first two = %s, %s", c.LastVerdicts[0].Overall, c.LastVerdicts[1].Overall)
	}
	if c.IntegrityFailures7d != 1 {
		t.Errorf("integrityFailures7d = %d, want 1 (the run 10 days ago is outside)", c.IntegrityFailures7d)
	}
	if c.PassRate30d == nil || *c.PassRate30d != 9.0/13.0 {
		t.Errorf("passRate30d = %v, want 9/13 (the 40 day old pass is outside)", c.PassRate30d)
	}
	if c.OpenClarifications != 2 || c.OpenApprovals != 3 {
		t.Errorf("open clarifications %d (want 2), approvals %d (want 3)", c.OpenClarifications, c.OpenApprovals)
	}
	if c.BudgetMonthUSDMicros != 200_000_000 {
		t.Errorf("budget = %d, want the project quota", c.BudgetMonthUSDMicros)
	}
	if c.CostTodayUSDMicros != 0 || c.CostMonthUSDMicros != 0 {
		t.Errorf("cost = %d/%d, want 0 without ledger rows", c.CostTodayUSDMicros, c.CostMonthUSDMicros)
	}

	loom, err := store.Counters(ctx, claimsT1, dbtest.ProjectLoom, now)
	if err != nil {
		t.Fatal(err)
	}
	if loom.InFlight != 1 || loom.BudgetMonthUSDMicros != 124_000_000 || loom.PassRate30d != nil || len(loom.LastVerdicts) != 0 {
		t.Errorf("p-loom = %+v, want its own running item, 4 USD x 31 days, no verdicts", loom)
	}
}

func TestDashboardIntegration_AC2_OtherTenantSeesZeroCounters(t *testing.T) {
	env := dbtest.New(t)
	seedCounters(t, env)
	env.Admin(func(tx *gorm.DB) { ledger(t, tx, dbtest.ProjectHOS, now.Add(-hour), 1_000_000) })
	store := NewGormStore(env.DB)

	c, err := store.Counters(ctx, claimsT2, dbtest.ProjectHOS, now)
	if err != nil {
		t.Fatal(err)
	}
	if c.InFlight != 0 || c.ManualQueue != (ManualQueue{}) || len(c.LastVerdicts) != 0 || c.CostMonthUSDMicros != 0 ||
		c.OpenApprovals != 0 || c.OpenClarifications != 0 || c.IntegrityFailures7d != 0 || c.BudgetMonthUSDMicros != 0 || c.PassRate30d != nil {
		t.Errorf("tenant t2 reads counters of p-hos: %+v", c)
	}
	for s, n := range c.WorkQueue.ByState {
		if n != 0 {
			t.Errorf("byState[%s] = %d leaks across tenants", s, n)
		}
	}
}

func TestDashboardIntegration_AC3_HTTPOverPostgres(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		ledger(t, tx, dbtest.ProjectHOS, now.Add(-3*hour), 1_000_000)
		ledger(t, tx, dbtest.ProjectHOS, now.Add(-hour), 250_000)
		ledger(t, tx, dbtest.ProjectHOS, now.Add(-13*hour), 5_000_000)
	})
	h := router(t, NewGormStore(env.DB))

	rec := get(h, "tok-t1-qa", dbtest.ProjectHOS)
	var body struct {
		Today int64 `json:"costTodayUsdMicros"`
		Month int64 `json:"costMonthUsdMicros"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
	}
	if body.Today != 1_250_000 || body.Month != 6_250_000 {
		t.Errorf("cost = %+v, want today 1250000 and month 6250000", body)
	}
	if rec := get(h, "tok-t2-qa", dbtest.ProjectHOS); rec.Code != 404 || strings.Contains(rec.Body.String(), "cost") {
		t.Errorf("other tenant: %d %s", rec.Code, rec.Body)
	}
}
