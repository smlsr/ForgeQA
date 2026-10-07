//go:build integration

package reports_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

type lookup map[string]time.Time

func (l lookup) MergedAt(_ context.Context, ticketRef, _ string) (time.Time, bool, error) {
	at, ok := l[ticketRef]
	return at, ok, nil
}

func arrange(t *testing.T, tx *gorm.DB, sql string, args ...any) {
	t.Helper()
	if err := tx.Exec(sql, args...).Error; err != nil {
		t.Fatalf("arrange %q: %v", sql, err)
	}
}

func seedRun(t *testing.T, tx *gorm.DB, project, id, ticket, status string, started time.Time, ended *time.Time, ref string) {
	t.Helper()
	arrange(t, tx, `INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger, started_at, ended_at, ref)
		VALUES (?, ?, ?, 1, 'fresh', ?, 'manual', ?, ?, ?::jsonb)`, id, project, ticket, status, started, ended, ref)
}

func seedVerdict(t *testing.T, tx *gorm.DB, runID, overall, payload string) {
	t.Helper()
	arrange(t, tx, `INSERT INTO qa_verdicts (id, run_id, overall, payload) VALUES (?, ?, ?, ?::jsonb)`, "v-"+runID, runID, overall, payload)
}

func seedTicket(t *testing.T, tx *gorm.DB, project, ref, jiraKey, payload string) {
	t.Helper()
	arrange(t, tx, `INSERT INTO qa_tickets_local (id, project_id, temp_or_key, payload, jira_key) VALUES (?, ?, ?, ?::jsonb, ?)`,
		"tk-"+ref, project, ref, payload, jiraKey)
}

func seedLedger(t *testing.T, tx *gorm.DB, project, tag string, n int, stage, model string, micros int64, at time.Time) {
	t.Helper()
	for i := 0; i < n; i++ {
		arrange(t, tx, `INSERT INTO qa_work_ledger (id, project_id, kind, tokens_in, tokens_out, cost_usd_micros, wall_ms, created_at, stage, model, ticket_ref)
			VALUES (?, ?, 'model', 10, 5, ?, 100, ?, ?, ?, 'T-1')`, fmt.Sprintf("wl-%s-%s-%s-%05d", project, tag, stage, i), project, micros, at, stage, model)
	}
}

func pgEngine(t *testing.T, env *dbtest.Env, pdf reports.PDFRenderer, merges reports.MergeLookup) (*reports.Engine, *reports.Postgres) {
	t.Helper()
	pg := reports.NewPostgres(env.DB, merges)
	e, err := reports.New(reports.Deps{Source: pg, Store: pg, Rows: pg, PDF: pdf, Clock: clock.NewFake(now)}, reports.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return e, pg
}

func TestReports_AC1_PostgresMonthlyFromStoredRowsAndCachedRender(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		seedRun(t, tx, dbtest.ProjectHOS, "r-pass", "T-1", "pass", ts(2, 10), tp(ts(2, 11)), `{}`)
		seedRun(t, tx, dbtest.ProjectHOS, "r-fail", "T-2", "fail", ts(9, 9), tp(ts(9, 10)), `{}`)
		seedRun(t, tx, dbtest.ProjectHOS, "r-open", "T-3", "running", ts(29, 9), nil, `{}`)
		seedRun(t, tx, dbtest.ProjectHOS, "r-aug", "T-0", "pass", time.Date(2026, 8, 31, 23, 0, 0, 0, time.UTC), tp(ts(1, 0)), `{}`)
		seedRun(t, tx, dbtest.ProjectLoom, "r-loom", "L-1", "pass", ts(3, 9), tp(ts(3, 10)), `{}`)
		seedVerdict(t, tx, "r-pass", "pass", `{"integrity":[{"check":"a","passed":true},{"check":"b","passed":false}],"deltas":{"coverageDeltaPct":1.5}}`)
		seedVerdict(t, tx, "r-fail", "fail", `{}`)
		seedTicket(t, tx, dbtest.ProjectHOS, "T-1", "FQA-1", `{"areasProposed":["billing"]}`)
		seedTicket(t, tx, dbtest.ProjectHOS, "T-2", "FQA-2", `{"areasProposed":["billing","auth"]}`)
		seedLedger(t, tx, dbtest.ProjectHOS, "x2", 2, "S02", "fast", 1_234_567, ts(2, 10))
		seedLedger(t, tx, dbtest.ProjectHOS, "x1", 1, "S06", "deep", 3_000_001, ts(9, 10))
		seedLedger(t, tx, dbtest.ProjectHOS, "x1b", 1, "S06", "deep", 99, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
		seedLedger(t, tx, dbtest.ProjectLoom, "x1", 1, "S02", "fast", 5_000_000, ts(3, 10))
		arrange(t, tx, `INSERT INTO qa_inventory_files (id, project_id, path, kind, flake_score) VALUES ('if1', ?, 'tests/a_test.go', 'unit', 0.5), ('if2', ?, 'tests/b_test.go', 'unit', 0)`, dbtest.ProjectHOS, dbtest.ProjectHOS)
		arrange(t, tx, `INSERT INTO qa_manual_queue (id, project_id, run_id, state, sla_due_at, ticket_ref, created_at) VALUES
			('mq1', ?, 'r-pass', 'accepted', ?, 'T-1', ?), ('mq2', ?, 'r-fail', 'pending', ?, 'T-2', ?)`,
			dbtest.ProjectHOS, ts(4, 9), ts(3, 9), dbtest.ProjectHOS, ts(11, 9), ts(10, 9))
		arrange(t, tx, `INSERT INTO qa_manual_reviews (id, queue_id, run_id, project_id, actor, submitted_at) VALUES ('mr1', 'mq1', 'r-pass', ?, 'someone', ?)`, dbtest.ProjectHOS, ts(3, 15))
		arrange(t, tx, `INSERT INTO qa_strategy_selections (id, run_id, case_id, strategy_key, gap) VALUES ('ss1', 'r-pass', 'c1', 'ui-first', false), ('ss2', 'r-fail', 'c2', NULL, true)`)
	})
	pdf := &fakePDF{}
	e, _ := pgEngine(t, env, pdf, nil)

	rep, err := e.Monthly(context.Background(), dbtest.ProjectHOS, "2026-09")
	if err != nil {
		t.Fatalf("Monthly: %v", err)
	}
	m := rep.Model
	if m.Runs != 3 || m.ByOverall.Pass != 1 || m.ByOverall.Fail != 1 || m.ByOverall.Running != 1 {
		t.Errorf("runs %d by overall %+v; the August run and the other project's run must not count", m.Runs, m.ByOverall)
	}
	if m.Cost.TotalUSDMicros != 2*1_234_567+3_000_001 {
		t.Errorf("cost = %d, want the three September rows of this project only", m.Cost.TotalUSDMicros)
	}
	if m.IntegrityFailures != 1 || len(m.CoverageTrend) != 1 || m.CoverageTrend[0].DeltaPct != 1.5 {
		t.Errorf("integrity %d coverage %+v", m.IntegrityFailures, m.CoverageTrend)
	}
	if len(m.TopFlaky) != 1 || m.TopFlaky[0].Path != "tests/a_test.go" {
		t.Errorf("topFlaky = %+v", m.TopFlaky)
	}
	if q := m.ManualQueue; q.Total != 2 || q.Decided != 1 || q.Open != 1 || q.Breached != 1 {
		t.Errorf("manualQueue = %+v", q)
	}
	if len(m.StrategyOutcomes) != 2 || m.StrategyOutcomes[0].Strategy != "(no strategy)" || m.StrategyOutcomes[0].Fail != 1 || m.StrategyOutcomes[1].Strategy != "ui-first" || m.StrategyOutcomes[1].Pass != 1 {
		t.Errorf("strategyOutcomes = %+v", m.StrategyOutcomes)
	}
	if len(m.TopAreas) != 2 || m.TopAreas[0].Area != "billing" || m.TopAreas[0].Runs != 2 {
		t.Errorf("topAreas = %+v", m.TopAreas)
	}

	again, err := e.Monthly(context.Background(), dbtest.ProjectHOS, "2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if pdf.calls != 1 || !again.Cached || again.HTML != rep.HTML || string(again.PDF) != string(rep.PDF) {
		t.Errorf("pdf calls %d cached %v: the second call must read qa_output_renders", pdf.calls, again.Cached)
	}
	var kinds []string
	env.Admin(func(tx *gorm.DB) {
		tx.Raw(`SELECT kind || ' ' || id FROM qa_output_renders ORDER BY kind`).Scan(&kinds)
	})
	if len(kinds) != 2 || kinds[0] != "monthly_report monthly_report:p-hos:2026-09" || kinds[1] != "monthly_report_pdf monthly_report_pdf:p-hos:2026-09" {
		t.Errorf("qa_output_renders rows = %v", kinds)
	}
}

func TestReports_AC1_PostgresRenderCacheIsProjectScoped(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		seedRun(t, tx, dbtest.ProjectHOS, "r1", "T-1", "pass", ts(2, 10), tp(ts(2, 11)), `{}`)
	})
	pg := reports.NewPostgres(env.DB, nil)
	ctx := context.Background()
	if err := pg.PutRender(ctx, dbtest.ProjectHOS, "monthly_report", "2026-09", "first"); err != nil {
		t.Fatalf("PutRender: %v", err)
	}
	if err := pg.PutRender(ctx, dbtest.ProjectHOS, "monthly_report", "2026-09", "second"); err != nil {
		t.Fatalf("PutRender again: %v", err)
	}
	if body, ok, err := pg.GetRender(ctx, dbtest.ProjectHOS, "monthly_report", "2026-09"); err != nil || !ok || body != "second" {
		t.Errorf("GetRender = %q, %v, %v; want the replaced body", body, ok, err)
	}
	if _, ok, err := pg.GetRender(ctx, dbtest.ProjectLoom, "monthly_report", "2026-09"); err != nil || ok {
		t.Errorf("another project read the render: ok=%v err=%v", ok, err)
	}
	if err := pg.PutRender(ctx, dbtest.ProjectLoom, "monthly_report", "2026-09", "x"); err != reports.ErrNoAnchor {
		t.Errorf("PutRender for a project without runs = %v, want ErrNoAnchor", err)
	}
}

func TestReports_AC2_PostgresChangelogSelectsPersistsAndUpserts(t *testing.T) {
	env := dbtest.New(t)
	notes := func(title, aud, vis string) string {
		return fmt.Sprintf(`{"areasProposed":["billing"],"releaseNotes":{"title":%q,"description":"d","impacts":["i1"],"audience":%q,"visibility":%q}}`, title, aud, vis)
	}
	env.Admin(func(tx *gorm.DB) {
		for _, c := range []struct{ id, ticket, status string }{{"a", "T-1", "pass"}, {"b", "T-2", "pass"}, {"c", "T-3", "pass"}, {"d", "T-4", "risk"}, {"e", "T-5", "fail"}} {
			seedRun(t, tx, dbtest.ProjectHOS, "r-"+c.id, c.ticket, c.status, ts(15, 9), tp(ts(15, 10)), `{"prId":"pr-`+c.id+`"}`)
			seedVerdict(t, tx, "r-"+c.id, c.status, `{}`)
		}
		seedTicket(t, tx, dbtest.ProjectHOS, "T-1", "FQA-1", notes("One", "customer", "announce"))
		seedTicket(t, tx, dbtest.ProjectHOS, "T-2", "FQA-2", notes("Two", "customer", "announce"))
		seedTicket(t, tx, dbtest.ProjectHOS, "T-3", "FQA-3", notes("Three", "customer", "silent"))
		seedTicket(t, tx, dbtest.ProjectHOS, "T-4", "FQA-4", `{"areasProposed":["auth"]}`)
		seedTicket(t, tx, dbtest.ProjectHOS, "T-5", "FQA-5", notes("Five", "customer", "announce"))
		arrange(t, tx, `INSERT INTO qa_manual_queue (id, project_id, run_id, state, ticket_ref) VALUES ('mq4', ?, 'r-d', 'accepted', 'T-4')`, dbtest.ProjectHOS)
	})
	merged := lookup{"T-1": w39(22, 10), "T-3": w39(22, 11), "T-4": w39(23, 9), "T-5": w39(23, 10)}
	e, _ := pgEngine(t, env, nil, merged)

	res, err := e.Changelog(context.Background(), dbtest.ProjectHOS, "2026-W39", common.ReleaseAudienceCustomer)
	if err != nil {
		t.Fatalf("Changelog: %v", err)
	}
	// T-1 passed and merged; T-2 passed but is not merged; T-3 is silent; T-4 was
	// accepted by a reviewer and has no notes; T-5 failed.
	if len(res.Entries) != 1 || res.Entries[0].Key != "FQA-1" || res.Entries[0].Area != "billing" {
		t.Errorf("entries = %+v, want only FQA-1", res.Entries)
	}
	if len(res.Missing) != 1 || res.Missing[0].Key != "FQA-4" {
		t.Errorf("missing = %+v, want FQA-4", res.Missing)
	}

	count := func() (n int, title string) {
		env.Admin(func(tx *gorm.DB) {
			tx.Raw(`SELECT count(*) FROM qa_changelog_entries WHERE project_id = ?`, dbtest.ProjectHOS).Scan(&n)
			tx.Raw(`SELECT max(title) FROM qa_changelog_entries WHERE project_id = ?`, dbtest.ProjectHOS).Scan(&title)
		})
		return
	}
	if n, title := count(); n != 1 || title != "One" {
		t.Fatalf("qa_changelog_entries has %d rows, title %q; want one row", n, title)
	}
	env.Admin(func(tx *gorm.DB) {
		arrange(t, tx, `UPDATE qa_tickets_local SET payload = ?::jsonb WHERE temp_or_key = 'T-1'`, notes("One, renamed", "customer", "announce"))
	})
	if _, err := e.Changelog(context.Background(), dbtest.ProjectHOS, "2026-W39", common.ReleaseAudienceCustomer); err != nil {
		t.Fatal(err)
	}
	if n, title := count(); n != 1 || title != "One, renamed" {
		t.Errorf("after a second run: %d rows, title %q; want the same row updated", n, title)
	}
}

func TestReports_AC2_PostgresChangelogWithoutAMergeLookupIsEmpty(t *testing.T) {
	env := dbtest.New(t)
	e, _ := pgEngine(t, env, nil, nil)
	res, err := e.Changelog(context.Background(), dbtest.ProjectHOS, "2026-W39", common.ReleaseAudienceBoth)
	if err != nil || len(res.Entries) != 0 || len(res.Missing) != 0 {
		t.Errorf("Changelog = %+v, %v", res, err)
	}
}

func TestReports_AC4_PostgresCSVPagesThroughEveryTable(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		seedLedger(t, tx, dbtest.ProjectHOS, "x1203", 1203, "S02", "fast", 7, ts(2, 10))
		seedLedger(t, tx, dbtest.ProjectHOS, "x5", 5, "S06", "deep", 9, ts(20, 10))
		seedLedger(t, tx, dbtest.ProjectLoom, "x3", 3, "S02", "fast", 7, ts(2, 10))
		seedRun(t, tx, dbtest.ProjectHOS, "r1", "T-1", "pass", ts(2, 10), nil, `{}`)
		seedRun(t, tx, dbtest.ProjectHOS, "r2", "T-2", "fail", ts(3, 10), nil, `{}`)
		arrange(t, tx, `INSERT INTO qa_manual_queue (id, project_id, run_id, state, sla_due_at) VALUES ('mq1', ?, 'r1', 'pending', ?)`, dbtest.ProjectHOS, ts(9, 9))
		arrange(t, tx, `INSERT INTO qa_test_assets (id, project_id, skill_key, path, name, fingerprint, origin, reusable, retired) VALUES
			('ta1', ?, 'playwright', 'tests/a.spec.ts', 'a', 'f1', 'authored', true, false), ('ta2', ?, 'k6', 'tests/b.js', 'b', 'f2', 'authored', false, false)`, dbtest.ProjectHOS, dbtest.ProjectHOS)
		arrange(t, tx, `INSERT INTO qa_inventory_files (id, project_id, path, kind, flake_score) VALUES ('if1', ?, 'tests/a_test.go', 'unit', 0.25)`, dbtest.ProjectHOS)
		arrange(t, tx, `INSERT INTO qa_audit (id, tenant_id, project_id, actor, action, created_at) VALUES ('au1', 't1', ?, 'svc-a', 'run.start', ?), ('au2', 't1', ?, 'svc-b', 'queue.accept', ?)`, dbtest.ProjectHOS, ts(2, 9), dbtest.ProjectHOS, ts(3, 9))
	})
	e, _ := pgEngine(t, env, nil, nil)
	read := func(table reports.Table, f reports.Filters) [][]string {
		t.Helper()
		var buf bytes.Buffer
		n, err := e.CSV(context.Background(), &buf, dbtest.ProjectHOS, table, f)
		if err != nil {
			t.Fatalf("CSV(%s): %v", table, err)
		}
		recs, err := csv.NewReader(&buf).ReadAll()
		if err != nil || len(recs) != n+1 {
			t.Fatalf("CSV(%s): %d records for %d rows, err %v", table, len(recs), n, err)
		}
		cols, _ := reports.Columns(table)
		if strings.Join(recs[0], ",") != strings.Join(cols, ",") {
			t.Fatalf("CSV(%s) header = %v, want %v", table, recs[0], cols)
		}
		return recs[1:]
	}

	ledger := read(reports.TableLedger, nil)
	if len(ledger) != 1208 {
		t.Errorf("ledger rows = %d, want 1208 across three pages and none from the other project", len(ledger))
	}
	seen := map[string]bool{}
	for _, r := range ledger {
		if seen[r[0]] {
			t.Fatalf("ledger row %s appears twice across pages", r[0])
		}
		seen[r[0]] = true
	}
	if got := read(reports.TableLedger, reports.Filters{"stage": "S06"}); len(got) != 5 {
		t.Errorf("ledger stage filter = %d rows, want 5", len(got))
	}
	if got := read(reports.TableLedger, reports.Filters{"from": "2026-09-10", "to": "2026-09-30"}); len(got) != 5 {
		t.Errorf("ledger window filter = %d rows, want 5", len(got))
	}
	if got := read(reports.TableRuns, reports.Filters{"status": "fail"}); len(got) != 1 || got[0][0] != "r2" {
		t.Errorf("runs status filter = %v", got)
	}
	if got := read(reports.TableRuns, nil); len(got) != 2 {
		t.Errorf("runs = %d", len(got))
	}
	if got := read(reports.TableQueue, reports.Filters{"state": "pending"}); len(got) != 1 || got[0][2] != "pending" || got[0][3] != "2026-09-09T09:00:00Z" {
		t.Errorf("queue = %v", got)
	}
	if got := read(reports.TableLibrary, reports.Filters{"skill": "k6"}); len(got) != 1 || got[0][1] != "k6" || got[0][4] != "false" {
		t.Errorf("library = %v", got)
	}
	if got := read(reports.TableInventory, reports.Filters{"kind": "unit"}); len(got) != 1 || got[0][3] != "0.25" {
		t.Errorf("inventory = %v", got)
	}
	if got := read(reports.TableAudit, reports.Filters{"actor": "svc-b"}); len(got) != 1 || got[0][2] != "queue.accept" {
		t.Errorf("audit = %v", got)
	}
	if got := read(reports.TableAudit, nil); len(got) != 2 {
		t.Errorf("audit = %d rows", len(got))
	}

	var buf bytes.Buffer
	if _, err := e.CSV(context.Background(), &buf, dbtest.ProjectHOS, reports.TableRuns, reports.Filters{"from": "yesterday"}); err == nil {
		t.Error("an unparsable from filter succeeded")
	}
}

func TestReports_AC5_PostgresLedgerGroupsTheProjectsRowsInTheWindow(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		seedLedger(t, tx, dbtest.ProjectHOS, "a", 3, "S02", "fast", 1_000_001, ts(2, 10))
		seedLedger(t, tx, dbtest.ProjectHOS, "b", 1, "S06", "deep", 2_500_000, ts(30, 23))
		seedLedger(t, tx, dbtest.ProjectHOS, "c", 1, "S06", "deep", 9, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
		seedLedger(t, tx, dbtest.ProjectLoom, "d", 2, "S02", "fast", 4_000_000, ts(2, 10))
	})
	e, _ := pgEngine(t, env, nil, nil)
	rep, err := e.Ledger(context.Background(), dbtest.ProjectHOS, ts(1, 0), time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), reports.GroupByStage)
	if err != nil {
		t.Fatalf("Ledger: %v", err)
	}
	if rep.Totals.CostUSDMicros != 3*1_000_001+2_500_000 || rep.Totals.CostUSD != "$5.500003" || rep.Totals.Entries != 4 {
		t.Errorf("totals = %+v", rep.Totals)
	}
	if len(rep.Groups) != 2 || rep.Groups[0].Key != "S02" || rep.Groups[0].TokensIn != 30 || rep.Groups[0].WallMs != 300 || rep.Groups[1].Key != "S06" || rep.Groups[1].CostUSD != "$2.50" {
		t.Errorf("groups = %+v", rep.Groups)
	}
}
