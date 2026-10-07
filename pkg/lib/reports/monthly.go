package reports

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Render kinds the monthly report is cached under in qa_output_renders.
const (
	KindMonthlyReport    = "monthly_report"
	KindMonthlyReportPDF = "monthly_report_pdf"
)

const topN = 10

var monthRE = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// RunRecord is one run that started in the month.
type RunRecord struct {
	ID        string
	TicketRef string
	Overall   common.Overall
	StartedAt time.Time
	// EndedAt is nil while the run is open.
	EndedAt *time.Time
	// Areas are the area slugs of the run's ticket.
	Areas []string
	// IntegrityFailures counts the failed authoring integrity checks of the verdict.
	IntegrityFailures int
	// CoverageDeltaPct is the verdict's change in changed-line coverage, if it has one.
	CoverageDeltaPct *float64
}

// FlakyTest is an inventory file with its flake score.
type FlakyTest struct {
	Path  string  `json:"path"`
	Score float64 `json:"score"`
}

// QueueRecord is one manual queue item created in the month.
type QueueRecord struct {
	CreatedAt time.Time
	SLADueAt  *time.Time
	// DecidedAt is nil while the item is open.
	DecidedAt *time.Time
}

// StrategyRecord is one strategy selection of a run that started in the month.
type StrategyRecord struct {
	// Strategy is the strategy key; empty for a gap, a case no strategy matched.
	Strategy string
	Overall  common.Overall
}

// MonthlyInputs is what Source.MonthlyInputs returns.
type MonthlyInputs struct {
	Runs       []RunRecord
	Ledger     []LedgerRow
	Flaky      []FlakyTest
	Queue      []QueueRecord
	Strategies []StrategyRecord
}

// OverallCounts counts runs per verdict outcome.
type OverallCounts struct {
	Pass       int `json:"pass"`
	Fail       int `json:"fail"`
	Risk       int `json:"risk"`
	KickedBack int `json:"kickedBack"`
	Running    int `json:"running"`
}

// CostBreakdown is the month's spend and where it went.
type CostBreakdown struct {
	TotalUSDMicros int64         `json:"totalUsdMicros"`
	Total          string        `json:"total"`
	TokensIn       int64         `json:"tokensIn"`
	TokensOut      int64         `json:"tokensOut"`
	ByStage        []LedgerGroup `json:"byStage"`
	ByModel        []LedgerGroup `json:"byModel"`
	BySkill        []LedgerGroup `json:"bySkill"`
}

// CoveragePoint is the summed coverage change of the runs that ended in one ISO week.
type CoveragePoint struct {
	Week     string  `json:"week"`
	DeltaPct float64 `json:"deltaPct"`
	Runs     int     `json:"runs"`
}

// QueueStats summarises the manual queue.
type QueueStats struct {
	Total      int   `json:"total"`
	Decided    int   `json:"decided"`
	Open       int   `json:"open"`
	Breached   int   `json:"breached"`
	MeanWaitMs int64 `json:"meanWaitMs"`
}

// StrategyOutcome is how the cases a strategy selected ended.
type StrategyOutcome struct {
	Strategy   string `json:"strategy"`
	Selections int    `json:"selections"`
	Pass       int    `json:"pass"`
	Fail       int    `json:"fail"`
	Risk       int    `json:"risk"`
}

// AreaCount is the number of runs that touched an area.
type AreaCount struct {
	Area string `json:"area"`
	Runs int    `json:"runs"`
}

// MonthlyModel is the data the monthly report prints.
type MonthlyModel struct {
	ProjectID          string            `json:"projectId"`
	Month              string            `json:"month"`
	From               time.Time         `json:"from"`
	To                 time.Time         `json:"to"`
	Runs               int               `json:"runs"`
	ByOverall          OverallCounts     `json:"byOverall"`
	KickedBackRate     float64           `json:"kickedBackRate"`
	MeanTimeToVerdict  int64             `json:"meanTimeToVerdictMs"`
	Cost               CostBreakdown     `json:"cost"`
	TopFlaky           []FlakyTest       `json:"topFlaky"`
	CoverageTrend      []CoveragePoint   `json:"coverageTrend"`
	IntegrityFailures  int               `json:"integrityFailures"`
	ManualQueue        QueueStats        `json:"manualQueue"`
	StrategyOutcomes   []StrategyOutcome `json:"strategyOutcomes"`
	TopAreas           []AreaCount       `json:"topAreas"`
	GeneratedAtDisplay string            `json:"-"`
}

// MonthlyReport is the result of Monthly.
type MonthlyReport struct {
	Model MonthlyModel
	HTML  string
	// PDF is nil when the engine has no PDFRenderer.
	PDF []byte
	// Cached is true when HTML and PDF came from qa_output_renders.
	Cached bool
}

// Monthly builds the quality report of one project and month ("2026-09"). The
// model is always computed from the stored rows. HTML and PDF of a closed month
// are rendered once and cached by project and month; the PDF renderer runs only
// on a cache miss. The current month is never cached.
func (e *Engine) Monthly(ctx context.Context, projectID, month string) (MonthlyReport, error) {
	from, to, err := e.monthWindow(month)
	if err != nil {
		return MonthlyReport{}, err
	}
	if projectID == "" {
		return MonthlyReport{}, fmt.Errorf("%w: monthly needs a project", ports.ErrInvalid)
	}
	in, err := e.src.MonthlyInputs(ctx, projectID, from, to)
	if err != nil {
		return MonthlyReport{}, fmt.Errorf("reports: monthly inputs: %w", err)
	}
	model := BuildMonthly(projectID, month, from, to, in)
	model.GeneratedAtDisplay = e.clk.Now().In(e.loc).Format("2006-01-02")

	closed := !e.clk.Now().Before(to)
	key := month
	if closed {
		if rep, ok, err := e.cachedMonthly(ctx, projectID, key, model); err != nil || ok {
			return rep, err
		}
	}

	var html bytes.Buffer
	if err := e.tpl.monthly.Execute(&html, model); err != nil {
		return MonthlyReport{}, fmt.Errorf("reports: render monthly: %w", err)
	}
	rep := MonthlyReport{Model: model, HTML: html.String()}
	if e.pdf != nil {
		if rep.PDF, err = e.pdf.HTMLToPDF(ctx, html.Bytes()); err != nil {
			return MonthlyReport{}, fmt.Errorf("reports: monthly pdf: %w", err)
		}
	}
	if closed {
		if err := e.cacheMonthly(ctx, projectID, key, rep); err != nil {
			return MonthlyReport{}, err
		}
	}
	return rep, nil
}

func (e *Engine) cachedMonthly(ctx context.Context, projectID, key string, model MonthlyModel) (MonthlyReport, bool, error) {
	html, ok, err := e.store.GetRender(ctx, projectID, KindMonthlyReport, key)
	if err != nil || !ok {
		return MonthlyReport{}, false, err
	}
	rep := MonthlyReport{Model: model, HTML: html, Cached: true}
	if e.pdf == nil {
		return rep, true, nil
	}
	enc, ok, err := e.store.GetRender(ctx, projectID, KindMonthlyReportPDF, key)
	if err != nil || !ok {
		return MonthlyReport{}, false, err
	}
	if rep.PDF, err = base64.StdEncoding.DecodeString(enc); err != nil {
		return MonthlyReport{}, false, fmt.Errorf("reports: cached pdf is corrupt: %w", err)
	}
	return rep, true, nil
}

func (e *Engine) cacheMonthly(ctx context.Context, projectID, key string, rep MonthlyReport) error {
	puts := []struct{ kind, body string }{{KindMonthlyReport, rep.HTML}}
	if rep.PDF != nil {
		puts = append(puts, struct{ kind, body string }{KindMonthlyReportPDF, base64.StdEncoding.EncodeToString(rep.PDF)})
	}
	for _, p := range puts {
		if err := e.store.PutRender(ctx, projectID, p.kind, key, p.body); err != nil {
			if isNoAnchor(err) {
				return nil
			}
			return fmt.Errorf("reports: cache %s: %w", p.kind, err)
		}
	}
	return nil
}

func (e *Engine) monthWindow(month string) (time.Time, time.Time, error) {
	if !monthRE.MatchString(month) {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: month %q, want YYYY-MM", ports.ErrInvalid, month)
	}
	first, err := time.ParseInLocation("2006-01", month, e.loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: month %q: %v", ports.ErrInvalid, month, err)
	}
	return first, first.AddDate(0, 1, 0), nil
}

// BuildMonthly computes the model from the rows. It is pure: equal inputs give an equal model.
func BuildMonthly(projectID, month string, from, to time.Time, in MonthlyInputs) MonthlyModel {
	m := MonthlyModel{ProjectID: projectID, Month: month, From: from, To: to, Runs: len(in.Runs)}

	var verdictMs, verdicts int64
	areas := map[string]int{}
	weeks := map[string]*CoveragePoint{}
	for _, r := range in.Runs {
		countOverall(&m.ByOverall, r.Overall)
		m.IntegrityFailures += r.IntegrityFailures
		for _, a := range uniq(r.Areas) {
			areas[a]++
		}
		if r.EndedAt == nil {
			continue
		}
		verdictMs += r.EndedAt.Sub(r.StartedAt).Milliseconds()
		verdicts++
		if r.CoverageDeltaPct != nil {
			y, w := r.EndedAt.In(from.Location()).ISOWeek()
			wk := fmt.Sprintf("%04d-W%02d", y, w)
			p := weeks[wk]
			if p == nil {
				p = &CoveragePoint{Week: wk}
				weeks[wk] = p
			}
			p.DeltaPct += *r.CoverageDeltaPct
			p.Runs++
		}
	}
	if m.Runs > 0 {
		m.KickedBackRate = round(float64(m.ByOverall.KickedBack)/float64(m.Runs), 4)
	}
	if verdicts > 0 {
		m.MeanTimeToVerdict = verdictMs / verdicts
	}

	m.Cost = costBreakdown(in.Ledger)
	m.TopFlaky = topFlaky(in.Flaky)
	m.CoverageTrend = coverageTrend(weeks)
	m.ManualQueue = queueStats(in.Queue, to)
	m.StrategyOutcomes = strategyOutcomes(in.Strategies)
	m.TopAreas = topAreas(areas)
	return m
}

func countOverall(c *OverallCounts, o common.Overall) {
	switch o {
	case common.OverallPass:
		c.Pass++
	case common.OverallFail:
		c.Fail++
	case common.OverallRisk:
		c.Risk++
	case common.OverallKickedBack:
		c.KickedBack++
	case common.OverallRunning:
		c.Running++
	}
}

func costBreakdown(rows []LedgerRow) CostBreakdown {
	var c CostBreakdown
	_, total := Aggregate(rows, GroupByStage)
	c.TotalUSDMicros, c.Total = total.CostUSDMicros, total.CostUSD
	c.TokensIn, c.TokensOut = total.TokensIn, total.TokensOut
	c.ByStage, _ = Aggregate(rows, GroupByStage)
	c.ByModel, _ = Aggregate(rows, GroupByModel)
	c.BySkill, _ = Aggregate(rows, GroupBySkill)
	return c
}

func topFlaky(in []FlakyTest) []FlakyTest {
	out := make([]FlakyTest, 0, len(in))
	for _, f := range in {
		if f.Score > 0 {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Path < out[j].Path
	})
	if len(out) > topN {
		out = out[:topN]
	}
	return out
}

func coverageTrend(weeks map[string]*CoveragePoint) []CoveragePoint {
	out := make([]CoveragePoint, 0, len(weeks))
	for _, p := range weeks {
		p.DeltaPct = round(p.DeltaPct, 2)
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Week < out[j].Week })
	return out
}

func queueStats(in []QueueRecord, monthEnd time.Time) QueueStats {
	s := QueueStats{Total: len(in)}
	var waitMs int64
	for _, q := range in {
		if q.DecidedAt != nil {
			s.Decided++
			waitMs += q.DecidedAt.Sub(q.CreatedAt).Milliseconds()
		} else {
			s.Open++
		}
		if q.SLADueAt == nil {
			continue
		}
		if (q.DecidedAt != nil && q.DecidedAt.After(*q.SLADueAt)) || (q.DecidedAt == nil && monthEnd.After(*q.SLADueAt)) {
			s.Breached++
		}
	}
	if s.Decided > 0 {
		s.MeanWaitMs = waitMs / int64(s.Decided)
	}
	return s
}

// NoStrategy is the key of selections no strategy matched.
const NoStrategy = "(no strategy)"

func strategyOutcomes(in []StrategyRecord) []StrategyOutcome {
	by := map[string]*StrategyOutcome{}
	for _, r := range in {
		k := r.Strategy
		if k == "" {
			k = NoStrategy
		}
		o := by[k]
		if o == nil {
			o = &StrategyOutcome{Strategy: k}
			by[k] = o
		}
		o.Selections++
		switch r.Overall {
		case common.OverallPass:
			o.Pass++
		case common.OverallFail:
			o.Fail++
		case common.OverallRisk:
			o.Risk++
		}
	}
	out := make([]StrategyOutcome, 0, len(by))
	for _, o := range by {
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Selections != out[j].Selections {
			return out[i].Selections > out[j].Selections
		}
		return out[i].Strategy < out[j].Strategy
	})
	return out
}

func topAreas(in map[string]int) []AreaCount {
	out := make([]AreaCount, 0, len(in))
	for a, n := range in {
		out = append(out, AreaCount{Area: a, Runs: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Runs != out[j].Runs {
			return out[i].Runs > out[j].Runs
		}
		return out[i].Area < out[j].Area
	})
	if len(out) > topN {
		out = out[:topN]
	}
	return out
}

func uniq(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := in[:0:0]
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func round(v float64, places int) float64 {
	p := math.Pow10(places)
	return math.Round(v*p) / p
}

func isNoAnchor(err error) bool { return errors.Is(err, ErrNoAnchor) }
