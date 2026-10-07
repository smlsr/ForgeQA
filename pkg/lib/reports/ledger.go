package reports

import (
	"context"
	"fmt"
	"sort"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// GroupBy names the dimension a ledger report sums over.
type GroupBy string

// Declared GroupBy values.
const (
	GroupByPR     GroupBy = "pr"
	GroupByTicket GroupBy = "ticket"
	GroupByRun    GroupBy = "run"
	GroupByStage  GroupBy = "stage"
	GroupByModel  GroupBy = "model"
	GroupBySkill  GroupBy = "skill"
	GroupByDay    GroupBy = "day"
)

var groupBys = []GroupBy{GroupByPR, GroupByTicket, GroupByRun, GroupByStage, GroupByModel, GroupBySkill, GroupByDay}

// NoGroup is the key of rows that carry no value for the grouping dimension.
const NoGroup = "(none)"

// ParseGroupBy converts s to a GroupBy or returns ports.ErrInvalid listing the allowed values.
func ParseGroupBy(s string) (GroupBy, error) {
	for _, g := range groupBys {
		if string(g) == s {
			return g, nil
		}
	}
	return "", fmt.Errorf("%w: groupBy %q, want one of %v", ports.ErrInvalid, s, groupBys)
}

// LedgerRow is one qa_work_ledger row.
type LedgerRow struct {
	RunID         string
	Kind          string
	Stage         string
	Model         string
	SkillKey      string
	TicketRef     string
	PRRef         string
	TokensIn      int64
	TokensOut     int64
	CostUSDMicros int64
	WallMs        int64
	CreatedAt     time.Time
}

// LedgerGroup is the sum of the rows that share one key.
type LedgerGroup struct {
	Key           string `json:"key"`
	Entries       int    `json:"entries"`
	TokensIn      int64  `json:"tokensIn"`
	TokensOut     int64  `json:"tokensOut"`
	CostUSDMicros int64  `json:"costUsdMicros"`
	CostUSD       string `json:"costUsd"`
	WallMs        int64  `json:"wallMs"`
}

// LedgerReport is the result of Ledger.
type LedgerReport struct {
	ProjectID string        `json:"projectId"`
	From      time.Time     `json:"from"`
	To        time.Time     `json:"to"`
	GroupBy   GroupBy       `json:"groupBy"`
	Groups    []LedgerGroup `json:"groups"`
	Totals    LedgerGroup   `json:"totals"`
}

// Ledger sums the project's work ledger rows created in [from, to) by groupBy.
// Groups are ordered by spend, highest first, then by key. The totals are the sum
// of every row, so they equal the sum of the groups to the micro.
func (e *Engine) Ledger(ctx context.Context, projectID string, from, to time.Time, groupBy GroupBy) (LedgerReport, error) {
	if projectID == "" || !to.After(from) {
		return LedgerReport{}, fmt.Errorf("%w: ledger needs a project and from before to", ports.ErrInvalid)
	}
	if _, err := ParseGroupBy(string(groupBy)); err != nil {
		return LedgerReport{}, err
	}
	rows, err := e.src.LedgerRows(ctx, projectID, from, to)
	if err != nil {
		return LedgerReport{}, fmt.Errorf("reports: ledger rows: %w", err)
	}
	groups, totals := Aggregate(rows, groupBy)
	return LedgerReport{ProjectID: projectID, From: from, To: to, GroupBy: groupBy, Groups: groups, Totals: totals}, nil
}

// Aggregate sums rows by groupBy and returns the groups and the grand total.
func Aggregate(rows []LedgerRow, groupBy GroupBy) ([]LedgerGroup, LedgerGroup) {
	byKey := map[string]*LedgerGroup{}
	var total LedgerGroup
	total.Key = "total"
	for _, r := range rows {
		key := groupKey(r, groupBy)
		g := byKey[key]
		if g == nil {
			g = &LedgerGroup{Key: key}
			byKey[key] = g
		}
		add(g, r)
		add(&total, r)
	}
	groups := make([]LedgerGroup, 0, len(byKey))
	for _, g := range byKey {
		g.CostUSD = FormatUSD(g.CostUSDMicros)
		groups = append(groups, *g)
	}
	total.CostUSD = FormatUSD(total.CostUSDMicros)
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].CostUSDMicros != groups[j].CostUSDMicros {
			return groups[i].CostUSDMicros > groups[j].CostUSDMicros
		}
		return groups[i].Key < groups[j].Key
	})
	return groups, total
}

func add(g *LedgerGroup, r LedgerRow) {
	g.Entries++
	g.TokensIn += r.TokensIn
	g.TokensOut += r.TokensOut
	g.CostUSDMicros += r.CostUSDMicros
	g.WallMs += r.WallMs
}

func groupKey(r LedgerRow, by GroupBy) string {
	var k string
	switch by {
	case GroupByPR:
		k = r.PRRef
	case GroupByTicket:
		k = r.TicketRef
	case GroupByRun:
		k = r.RunID
	case GroupByStage:
		k = r.Stage
	case GroupByModel:
		k = r.Model
	case GroupBySkill:
		k = r.SkillKey
	case GroupByDay:
		k = r.CreatedAt.UTC().Format("2006-01-02")
	}
	if k == "" {
		return NoGroup
	}
	return k
}
