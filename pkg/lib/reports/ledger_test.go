package reports_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
)

func TestReports_AC5_FormatUSD(t *testing.T) {
	for micros, want := range map[int64]string{
		0:           "$0.00",
		1:           "$0.000001",
		1_234:       "$0.001234",
		10_000:      "$0.01",
		500_000:     "$0.50",
		12_500_000:  "$12.50",
		9_784_577:   "$9.784577",
		100_000_000: "$100.00",
		-2_500_000:  "-$2.50",
	} {
		if got := reports.FormatUSD(micros); got != want {
			t.Errorf("FormatUSD(%d) = %q, want %q", micros, got, want)
		}
	}
}

func TestReports_AC5_AggregationMathPerDimension(t *testing.T) {
	rows := septemberLedger()
	for _, c := range []struct {
		by   reports.GroupBy
		want map[string]int64
	}{
		{reports.GroupByStage, map[string]int64{"S02": 2_234_573, "S06": 6_600_004, "S09": 950_000}},
		{reports.GroupByModel, map[string]int64{"fast": 2_234_573, "deep": 6_600_004, reports.NoGroup: 950_000}},
		{reports.GroupBySkill, map[string]int64{"playwright": 830_000, "k6": 120_000, reports.NoGroup: 8_834_577}},
		{reports.GroupByPR, map[string]int64{"pr-1": 4_784_568, "pr-2": 3_120_002, "pr-3": 1_500_007, "pr-4": 380_000}},
		{reports.GroupByTicket, map[string]int64{"T-1": 4_784_568, "T-2": 3_120_002, "T-3": 1_500_007, "T-4": 380_000}},
		{reports.GroupByRun, map[string]int64{"r1": 4_784_568, "r2": 3_120_002, "r3": 1_500_007, "r4": 380_000}},
		{reports.GroupByDay, map[string]int64{"2026-09-02": 4_784_568, "2026-09-09": 3_120_002, "2026-09-16": 1_500_007, "2026-09-23": 380_000}},
	} {
		groups, total := reports.Aggregate(rows, c.by)
		var sum int64
		got := map[string]int64{}
		for _, g := range groups {
			got[g.Key] = g.CostUSDMicros
			sum += g.CostUSDMicros
			if g.CostUSD != reports.FormatUSD(g.CostUSDMicros) {
				t.Errorf("%s/%s: costUsd %q does not format %d", c.by, g.Key, g.CostUSD, g.CostUSDMicros)
			}
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: groups %v, want %v", c.by, got, c.want)
		}
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%s/%s = %d, want %d", c.by, k, got[k], v)
			}
		}
		if sum != total.CostUSDMicros || total.CostUSDMicros != 9_784_577 || total.Entries != 9 {
			t.Errorf("%s: groups sum %d, total %+v", c.by, sum, total)
		}
	}
}

func TestReports_AC5_AggregationSumsTokensAndWallTime(t *testing.T) {
	_, total := reports.Aggregate(septemberLedger(), reports.GroupByStage)
	if total.TokensIn != 14_200 || total.TokensOut != 3_740 || total.WallMs != 146_950 {
		t.Errorf("total = %+v", total)
	}
}

func TestReports_AC5_GroupsAreOrderedBySpendThenKey(t *testing.T) {
	groups, _ := reports.Aggregate([]reports.LedgerRow{
		{Stage: "b", CostUSDMicros: 5}, {Stage: "a", CostUSDMicros: 5}, {Stage: "c", CostUSDMicros: 9},
	}, reports.GroupByStage)
	if keys := []string{groups[0].Key, groups[1].Key, groups[2].Key}; keys[0] != "c" || keys[1] != "a" || keys[2] != "b" {
		t.Errorf("order = %v, want c a b", keys)
	}
}

func TestReports_AC5_LedgerReadsTheWindowAndGroups(t *testing.T) {
	src := &fakeSource{ledger: septemberLedger()}
	e := newEngine(t, src, newMemStore(), nil, nil)
	from, to := ts(1, 0), time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

	rep, err := e.Ledger(context.Background(), proj, from, to, reports.GroupByStage)
	if err != nil {
		t.Fatalf("Ledger: %v", err)
	}
	if rep.ProjectID != proj || rep.GroupBy != reports.GroupByStage || len(rep.Groups) != 3 || rep.Totals.CostUSD != "$9.784577" {
		t.Errorf("report = %+v", rep)
	}
	if !src.gotFrom.Equal(from) || !src.gotTo.Equal(to) {
		t.Errorf("source window = %v to %v", src.gotFrom, src.gotTo)
	}
}

func TestReports_AC5_LedgerRejectsBadArguments(t *testing.T) {
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, nil)
	for name, call := range map[string]func() error{
		"no project": func() error {
			_, err := e.Ledger(context.Background(), "", ts(1, 0), ts(2, 0), reports.GroupByPR)
			return err
		},
		"empty window": func() error {
			_, err := e.Ledger(context.Background(), proj, ts(2, 0), ts(2, 0), reports.GroupByPR)
			return err
		},
		"unknown dim": func() error { _, err := e.Ledger(context.Background(), proj, ts(1, 0), ts(2, 0), "color"); return err },
	} {
		if err := call(); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	bad := newEngine(t, &fakeSource{err: errBoom}, newMemStore(), nil, nil)
	if _, err := bad.Ledger(context.Background(), proj, ts(1, 0), ts(2, 0), reports.GroupByPR); !errors.Is(err, errBoom) {
		t.Errorf("source error = %v", err)
	}
}

func TestReports_AC5_ParseGroupBy(t *testing.T) {
	for _, s := range []string{"pr", "ticket", "run", "stage", "model", "skill", "day"} {
		if g, err := reports.ParseGroupBy(s); err != nil || string(g) != s {
			t.Errorf("ParseGroupBy(%q) = %q, %v", s, g, err)
		}
	}
	if _, err := reports.ParseGroupBy("Stage"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("ParseGroupBy(Stage) = %v, want ErrInvalid", err)
	}
}
