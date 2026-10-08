package reports_test

import (
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
)

var update = flag.Bool("update", false, "rewrite the golden files")

var generated = regexp.MustCompile(`Generated: \d{4}-\d{2}-\d{2}`)

func normalize(s string) string { return generated.ReplaceAllString(s, "Generated: <DATE>") }

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update to create it): %v", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from the golden file (run with -update to accept):\n--- got ---\n%s", name, got)
	}
}

func TestReports_AC1_MonthlyTotalsMatchTheSumsToTheMicro(t *testing.T) {
	src := &fakeSource{monthly: septemberInputs()}
	e := newEngine(t, src, newMemStore(), &fakePDF{}, nil)

	rep, err := e.Monthly(context.Background(), proj, "2026-09")
	if err != nil {
		t.Fatalf("Monthly: %v", err)
	}
	m := rep.Model
	var sum int64
	for _, r := range septemberLedger() {
		sum += r.CostUSDMicros
	}
	if sum != 9_784_577 {
		t.Fatalf("fixture sum = %d, the test arithmetic is stale", sum)
	}
	if m.Cost.TotalUSDMicros != sum || m.Cost.Total != "$9.784577" {
		t.Errorf("total = %d %q, want %d $9.784577", m.Cost.TotalUSDMicros, m.Cost.Total, sum)
	}
	for name, groups := range map[string][]reports.LedgerGroup{"stage": m.Cost.ByStage, "model": m.Cost.ByModel, "skill": m.Cost.BySkill} {
		var s int64
		for _, g := range groups {
			s += g.CostUSDMicros
		}
		if s != sum {
			t.Errorf("by %s sums to %d, want %d", name, s, sum)
		}
	}
	wantStage := map[string]int64{"S02": 2_234_573, "S06": 6_600_004, "S09": 950_000}
	for _, g := range m.Cost.ByStage {
		if g.CostUSDMicros != wantStage[g.Key] {
			t.Errorf("stage %s = %d, want %d", g.Key, g.CostUSDMicros, wantStage[g.Key])
		}
	}
	if len(m.Cost.ByStage) != 3 || len(m.Cost.ByModel) != 3 {
		t.Errorf("stages %d, models %d; want 3 stages and 3 model keys (fast, deep, none)", len(m.Cost.ByStage), len(m.Cost.ByModel))
	}

	if m.Runs != 5 || m.ByOverall.Pass != 1 || m.ByOverall.Fail != 1 || m.ByOverall.Risk != 1 || m.ByOverall.KickedBack != 1 || m.ByOverall.Running != 1 {
		t.Errorf("runs %d by overall %+v", m.Runs, m.ByOverall)
	}
	if m.KickedBackRate != 0.2 {
		t.Errorf("kickedBackRate = %v, want 0.2", m.KickedBackRate)
	}
	// 60, 60, 30 and 120 minutes: the open run is not a verdict.
	if want := int64(67*60*1000 + 30*1000); m.MeanTimeToVerdict != want {
		t.Errorf("meanTimeToVerdict = %d, want %d", m.MeanTimeToVerdict, want)
	}
	if m.IntegrityFailures != 3 {
		t.Errorf("integrityFailures = %d, want 3", m.IntegrityFailures)
	}
	if len(m.TopFlaky) != 2 || m.TopFlaky[0].Path != "tests/e2e/checkout.spec.ts" {
		t.Errorf("topFlaky = %+v, want two scored tests, worst first", m.TopFlaky)
	}
	if got := m.ManualQueue; got.Total != 3 || got.Decided != 2 || got.Open != 1 || got.Breached != 2 {
		t.Errorf("manualQueue = %+v, want 3 items, 2 decided, 1 open, 2 breached", got)
	}
	if len(m.StrategyOutcomes) != 3 || m.StrategyOutcomes[0].Strategy != "ui-first" || m.StrategyOutcomes[0].Pass != 1 || m.StrategyOutcomes[0].Fail != 1 {
		t.Errorf("strategyOutcomes = %+v", m.StrategyOutcomes)
	}
	if len(m.TopAreas) != 3 || m.TopAreas[0].Area != "billing" || m.TopAreas[0].Runs != 3 {
		t.Errorf("topAreas = %+v", m.TopAreas)
	}
	if len(m.CoverageTrend) != 3 {
		t.Errorf("coverageTrend = %+v, want 3 ISO weeks", m.CoverageTrend)
	}
	if !src.gotFrom.Equal(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)) || !src.gotTo.Equal(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("window = %v to %v", src.gotFrom, src.gotTo)
	}
}

func TestReports_AC1_MonthlyHTMLMatchesTheGolden(t *testing.T) {
	e := newEngine(t, &fakeSource{monthly: septemberInputs()}, newMemStore(), nil, nil)
	rep, err := e.Monthly(context.Background(), proj, "2026-09")
	if err != nil {
		t.Fatalf("Monthly: %v", err)
	}
	if rep.PDF != nil {
		t.Errorf("PDF = %d bytes without a renderer, want none", len(rep.PDF))
	}
	golden(t, "monthly-2026-09.golden.html", normalize(rep.HTML))
}

func TestReports_AC1_MonthlyHTMLHasNoExternalAssetsAndNoPeople(t *testing.T) {
	in := septemberInputs()
	e := newEngine(t, &fakeSource{monthly: in}, newMemStore(), nil, nil)
	rep, err := e.Monthly(context.Background(), proj, "2026-09")
	if err != nil {
		t.Fatalf("Monthly: %v", err)
	}
	for _, bad := range []string{"<link", "<script", "<img", "src=", "href=", "url(", "@import", "http://", "https://"} {
		if strings.Contains(rep.HTML, bad) {
			t.Errorf("monthly HTML contains %q, it must be self-contained", bad)
		}
	}
	if !strings.Contains(rep.HTML, "@page") {
		t.Errorf("monthly HTML has no print CSS")
	}
}

func TestReports_AC1_PDFRendersOnceAndIsCached(t *testing.T) {
	store, pdf := newMemStore(), &fakePDF{}
	e := newEngine(t, &fakeSource{monthly: septemberInputs()}, store, pdf, nil)

	first, err := e.Monthly(context.Background(), proj, "2026-09")
	if err != nil {
		t.Fatalf("Monthly: %v", err)
	}
	second, err := e.Monthly(context.Background(), proj, "2026-09")
	if err != nil {
		t.Fatalf("Monthly again: %v", err)
	}
	if pdf.calls != 1 {
		t.Fatalf("PDF renderer called %d times, want once", pdf.calls)
	}
	if first.Cached || !second.Cached {
		t.Errorf("cached = %v then %v, want false then true", first.Cached, second.Cached)
	}
	if string(first.PDF) != string(second.PDF) || first.HTML != second.HTML || len(second.PDF) == 0 {
		t.Errorf("cached render differs from the first")
	}
	if _, ok := store.renders[proj+"/"+reports.KindMonthlyReport+"/2026-09"]; !ok {
		t.Errorf("html not stored under kind monthly_report and key project+month: %v", keys(store.renders))
	}
	if _, ok := store.renders[proj+"/"+reports.KindMonthlyReportPDF+"/2026-09"]; !ok {
		t.Errorf("pdf not stored under kind monthly_report_pdf: %v", keys(store.renders))
	}
	if !strings.Contains(string(pdf.html[0]), "QA quality report 2026-09") {
		t.Errorf("renderer got another document")
	}
}

func TestReports_AC1_OtherMonthsAndProjectsDoNotShareACacheEntry(t *testing.T) {
	store, pdf := newMemStore(), &fakePDF{}
	e := newEngine(t, &fakeSource{monthly: septemberInputs()}, store, pdf, nil)
	for _, c := range []struct{ project, month string }{{proj, "2026-09"}, {proj, "2026-08"}, {"p-loom", "2026-09"}} {
		if _, err := e.Monthly(context.Background(), c.project, c.month); err != nil {
			t.Fatalf("Monthly(%s, %s): %v", c.project, c.month, err)
		}
	}
	if pdf.calls != 3 {
		t.Errorf("renderer called %d times for three distinct keys, want 3", pdf.calls)
	}
}

func TestReports_AC1_TheCurrentMonthIsNeverCached(t *testing.T) {
	store, pdf := newMemStore(), &fakePDF{}
	e := newEngine(t, &fakeSource{}, store, pdf, nil)
	for i := 0; i < 2; i++ {
		if _, err := e.Monthly(context.Background(), proj, "2026-10"); err != nil {
			t.Fatalf("Monthly: %v", err)
		}
	}
	if pdf.calls != 2 || store.puts != 0 {
		t.Errorf("renderer calls %d, cache writes %d; an open month renders every time and caches nothing", pdf.calls, store.puts)
	}
}

func TestReports_AC1_AProjectWithNoRunToAnchorStillGetsItsReport(t *testing.T) {
	store := newMemStore()
	store.noAnchor = true
	e := newEngine(t, &fakeSource{}, store, &fakePDF{}, nil)
	rep, err := e.Monthly(context.Background(), proj, "2026-09")
	if err != nil || len(rep.PDF) == 0 {
		t.Fatalf("Monthly = %v, %d pdf bytes; want a report without a cache entry", err, len(rep.PDF))
	}
}

func TestReports_AC1_MonthlyErrors(t *testing.T) {
	for _, month := range []string{"", "2026-9", "2026-13", "September", "2026-09-01"} {
		e := newEngine(t, &fakeSource{}, newMemStore(), nil, nil)
		if _, err := e.Monthly(context.Background(), proj, month); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Monthly(%q) = %v, want ErrInvalid", month, err)
		}
	}
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, nil)
	if _, err := e.Monthly(context.Background(), "", "2026-09"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Monthly without a project = %v, want ErrInvalid", err)
	}
	if _, err := newEngine(t, &fakeSource{err: errBoom}, newMemStore(), nil, nil).Monthly(context.Background(), proj, "2026-09"); !errors.Is(err, errBoom) {
		t.Errorf("source error = %v, want it wrapped", err)
	}
	if _, err := newEngine(t, &fakeSource{}, newMemStore(), &fakePDF{err: errBoom}, nil).Monthly(context.Background(), proj, "2026-09"); !errors.Is(err, errBoom) {
		t.Errorf("pdf error = %v, want it wrapped", err)
	}
}

func TestReports_AC5_MonthlyOfAnEmptyMonthIsWellFormed(t *testing.T) {
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, nil)
	rep, err := e.Monthly(context.Background(), proj, "2026-09")
	if err != nil {
		t.Fatalf("Monthly: %v", err)
	}
	m := rep.Model
	if m.Runs != 0 || m.KickedBackRate != 0 || m.MeanTimeToVerdict != 0 || m.Cost.Total != "$0.00" {
		t.Errorf("empty model = %+v", m)
	}
	for _, want := range []string{"No flaky tests scored.", "No spend recorded.", "No runs.", "n/a"} {
		if !strings.Contains(rep.HTML, want) {
			t.Errorf("empty report lacks %q", want)
		}
	}
}

func TestReports_AC5_MonthWindowFollowsTheProjectTimeZone(t *testing.T) {
	loc, err := time.LoadLocation("Pacific/Auckland")
	if err != nil {
		t.Skipf("no tzdata: %v", err)
	}
	src := &fakeSource{}
	e, err := reports.New(reports.Deps{Source: src, Store: newMemStore()}, reports.Options{Location: loc})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Monthly(context.Background(), proj, "2026-09"); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 9, 1, 0, 0, 0, 0, loc); !src.gotFrom.Equal(want) {
		t.Errorf("from = %v, want %v", src.gotFrom, want)
	}
}

func TestReports_AC5_NewNeedsASourceAndAStore(t *testing.T) {
	if _, err := reports.New(reports.Deps{Store: newMemStore()}, reports.Options{}); err == nil {
		t.Error("New without a Source succeeded")
	}
	if _, err := reports.New(reports.Deps{Source: &fakeSource{}}, reports.Options{}); err == nil {
		t.Error("New without a Store succeeded")
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
