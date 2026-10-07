package reports_test

import (
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const proj = "p-hos"

var now = time.Date(2026, 10, 7, 9, 30, 0, 0, time.UTC)

func ts(day, hour int) time.Time { return time.Date(2026, 9, day, hour, 0, 0, 0, time.UTC) }

func tp(t time.Time) *time.Time { return &t }

func fp(v float64) *float64 { return &v }

// septemberLedger has rows across three stages and two models; the micros are
// chosen so a float sum would drift.
func septemberLedger() []reports.LedgerRow {
	return []reports.LedgerRow{
		{RunID: "r1", Kind: "model", Stage: "S02", Model: "fast", SkillKey: "", TicketRef: "T-1", PRRef: "pr-1", TokensIn: 1200, TokensOut: 300, CostUSDMicros: 1_234_567, WallMs: 900, CreatedAt: ts(2, 10)},
		{RunID: "r1", Kind: "model", Stage: "S06", Model: "deep", SkillKey: "", TicketRef: "T-1", PRRef: "pr-1", TokensIn: 5000, TokensOut: 1500, CostUSDMicros: 3_100_001, WallMs: 4000, CreatedAt: ts(2, 11)},
		{RunID: "r1", Kind: "sandbox", Stage: "S09", Model: "", SkillKey: "playwright", TicketRef: "T-1", PRRef: "pr-1", CostUSDMicros: 450_000, WallMs: 60_000, CreatedAt: ts(2, 12)},
		{RunID: "r2", Kind: "model", Stage: "S02", Model: "fast", TicketRef: "T-2", PRRef: "pr-2", TokensIn: 800, TokensOut: 200, CostUSDMicros: 999_999, WallMs: 700, CreatedAt: ts(9, 9)},
		{RunID: "r2", Kind: "model", Stage: "S06", Model: "deep", TicketRef: "T-2", PRRef: "pr-2", TokensIn: 4100, TokensOut: 900, CostUSDMicros: 2_000_003, WallMs: 3500, CreatedAt: ts(9, 10)},
		{RunID: "r2", Kind: "tool", Stage: "S09", SkillKey: "k6", TicketRef: "T-2", PRRef: "pr-2", CostUSDMicros: 120_000, WallMs: 30_000, CreatedAt: ts(9, 13)},
		{RunID: "r3", Kind: "model", Stage: "S02", Model: "fast", TicketRef: "T-3", PRRef: "pr-3", TokensIn: 100, TokensOut: 40, CostUSDMicros: 7, WallMs: 50, CreatedAt: ts(16, 8)},
		{RunID: "r3", Kind: "model", Stage: "S06", Model: "deep", TicketRef: "T-3", PRRef: "pr-3", TokensIn: 3000, TokensOut: 800, CostUSDMicros: 1_500_000, WallMs: 2800, CreatedAt: ts(16, 9)},
		{RunID: "r4", Kind: "sandbox", Stage: "S09", SkillKey: "playwright", TicketRef: "T-4", PRRef: "pr-4", CostUSDMicros: 380_000, WallMs: 45_000, CreatedAt: ts(23, 15)},
	}
}

func septemberInputs() reports.MonthlyInputs {
	return reports.MonthlyInputs{
		Runs: []reports.RunRecord{
			{ID: "r1", TicketRef: "T-1", Overall: common.OverallPass, StartedAt: ts(2, 10), EndedAt: tp(ts(2, 11)), Areas: []string{"billing", "auth"}, CoverageDeltaPct: fp(1.5)},
			{ID: "r2", TicketRef: "T-2", Overall: common.OverallFail, StartedAt: ts(9, 9), EndedAt: tp(ts(9, 10)), Areas: []string{"billing"}, IntegrityFailures: 2, CoverageDeltaPct: fp(-0.5)},
			{ID: "r3", TicketRef: "T-3", Overall: common.OverallKickedBack, StartedAt: ts(16, 8), EndedAt: tp(ts(16, 8).Add(30 * time.Minute)), Areas: []string{"auth"}},
			{ID: "r4", TicketRef: "T-4", Overall: common.OverallRisk, StartedAt: ts(23, 15), EndedAt: tp(ts(23, 17)), Areas: []string{"voice"}, IntegrityFailures: 1, CoverageDeltaPct: fp(2.25)},
			{ID: "r5", TicketRef: "T-5", Overall: common.OverallRunning, StartedAt: ts(29, 9), Areas: []string{"billing"}},
		},
		Ledger: septemberLedger(),
		Flaky: []reports.FlakyTest{
			{Path: "tests/e2e/checkout.spec.ts", Score: 0.42},
			{Path: "tests/api/refund_test.go", Score: 0.18},
			{Path: "tests/unit/stable_test.go", Score: 0},
		},
		Queue: []reports.QueueRecord{
			{CreatedAt: ts(3, 9), SLADueAt: tp(ts(4, 9)), DecidedAt: tp(ts(3, 15))},
			{CreatedAt: ts(10, 9), SLADueAt: tp(ts(11, 9)), DecidedAt: tp(ts(12, 9))},
			{CreatedAt: ts(28, 9), SLADueAt: tp(ts(29, 9))},
		},
		Strategies: []reports.StrategyRecord{
			{Strategy: "ui-first", Overall: common.OverallPass},
			{Strategy: "ui-first", Overall: common.OverallFail},
			{Strategy: "api-contract", Overall: common.OverallPass},
			{Strategy: "", Overall: common.OverallRisk},
		},
	}
}

func newEngine(t *testing.T, src reports.Source, store reports.Store, pdf reports.PDFRenderer, rows reports.RowSource) *reports.Engine {
	t.Helper()
	e, err := reports.New(reports.Deps{Source: src, Store: store, PDF: pdf, Rows: rows, Clock: clock.NewFake(now)}, reports.Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e
}
