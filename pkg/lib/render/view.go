package render

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// MarkerFor is the marker of the living Jira comment of a ticket.
func MarkerFor(ticketRef string) string { return "<!-- forge:qa:" + ticketRef + " -->" }

// PRMarkerFor is the marker of the pull request comment of a ticket.
func PRMarkerFor(ticketRef string) string { return "<!-- forge:qa:" + ticketRef + ":pr -->" }

type acRow struct {
	ID, Status, StepsRev, Skills, Evidence string
}

type gateRow struct {
	Name, Value, Threshold string
	Passed                 bool
}

type scoreRow struct{ Name, Value string }

type historyRow struct {
	Pass             int
	Overall, Passing string
	Cost             string
	Current          bool
}

type question struct {
	N    int
	Text string
}

// view is the data of every template.
type view struct {
	Marker, PRMarker, Ticket, Overall, OverallUpper, Label string
	Pass                                                   int
	Header, StepsRev, LedgerLine, Cost                     string
	WouldWrite                                             bool
	ACs                                                    []acRow
	Gates                                                  []gateRow
	Scores                                                 []scoreRow
	Classification                                         string
	Deltas, AcceptedRisks, IntegrityFailures               []string
	History                                                []historyRow
	Clarifications                                         []question
	ReplayURL, RunURL                                      string
	ACTotal, ACPassing, ACFailing, ACRisk                  int
}

func newView(in Input) (view, error) {
	b := in.Bundle
	v := b.Verdict
	if v == nil {
		return view{}, fmt.Errorf("%w: bundle has no verdict", ports.ErrInvalid)
	}
	label, err := LabelFor(v.Overall)
	if err != nil {
		return view{}, err
	}
	ticket := v.TicketRef
	if ticket == "" {
		ticket = b.Index.TicketRef
	}
	pass := v.Pass
	if pass == 0 {
		pass = b.Index.Pass
	}
	out := view{
		Marker: MarkerFor(ticket), PRMarker: PRMarkerFor(ticket), Ticket: ticket, Pass: pass,
		Overall: string(v.Overall), OverallUpper: strings.ToUpper(strings.ReplaceAll(string(v.Overall), "_", " ")),
		Label: label, WouldWrite: in.WouldWrite, Cost: usd(v.CostUsdMicros),
	}
	if in.BaseURL != "" {
		out.RunURL = strings.TrimRight(in.BaseURL, "/") + "/runs/" + url.PathEscape(v.RunID)
		if v.Reports["voice"] != "" {
			out.ReplayURL = out.RunURL + "/replay"
		}
	}

	plan, hasPlan := decodePlan(b.Stages)
	stepsRev := 0
	if hasPlan {
		stepsRev = plan.Steps.Revision
	}
	out.StepsRev = "n/a"
	if stepsRev > 0 {
		out.StepsRev = fmt.Sprint(stepsRev)
	}
	out.ACs = acRows(in, *v, stepsRev)
	for _, r := range v.PerAC {
		out.ACTotal++
		switch r.Status {
		case common.AcStatusPass:
			out.ACPassing++
		case common.AcStatusFail:
			out.ACFailing++
		case common.AcStatusRisk:
			out.ACRisk++
		}
	}
	for _, g := range v.Gates {
		out.Gates = append(out.Gates, gateRow{Name: cell(g.Name), Value: num(g.Value), Threshold: num(g.Threshold), Passed: g.Passed})
	}
	out.Scores = scoreRows(b.Stages)
	out.Classification = classification(v.Classification)
	out.Deltas = deltas(v.Deltas)
	for _, r := range v.AcceptedRisks {
		out.AcceptedRisks = append(out.AcceptedRisks, fmt.Sprintf("%s by %s: %s", cell(r.ACID), cell(r.Actor), cell(r.Reason)))
	}
	for _, c := range v.Integrity {
		if !c.Passed {
			out.IntegrityFailures = append(out.IntegrityFailures, strings.TrimSpace(cell(c.Check)+" "+cell(c.Details)))
		}
	}
	out.History = history(in.Previous, *v, pass)
	if hasPlan && plan.Clarification != nil && plan.Clarification.Status == string(common.ClarificationStatusOpen) {
		for _, q := range plan.Clarification.Questions {
			out.Clarifications = append(out.Clarifications, question{N: q.N, Text: cell(q.Text)})
		}
	}
	out.Header = header(in, *v, pass, out.Cost)
	out.LedgerLine = fmt.Sprintf("%s total spend, run %s", out.Cost, cell(v.RunID))
	return out, nil
}

func header(in Input, v common.Verdict, pass int, cost string) string {
	parts := []string{fmt.Sprintf("pass %d", pass)}
	if in.Run != nil && in.Run.Ref != nil && in.Run.Ref.Commit != "" {
		parts = append(parts, "commit `"+short(in.Run.Ref.Commit)+"`")
	}
	parts = append(parts, strings.ToUpper(strings.ReplaceAll(string(v.Overall), "_", " ")))
	if d, ok := duration(in.Bundle.Stages); ok {
		parts = append(parts, d)
	}
	parts = append(parts, cost)
	return strings.Join(parts, " · ")
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// planDoc is the part of the S06 output a rendering reads. It is decoded
// loosely so that a field the renderer does not show can never block a report.
type planDoc struct {
	Steps         struct{ Revision int }
	Clarification *struct {
		Status    string
		Questions []common.ClarificationQuestion
	}
}

func decodePlan(stages []common.StageResult) (planDoc, bool) {
	var out planDoc
	raw, ok := stageOutput(stages, common.StageS06)
	if !ok || json.Unmarshal(raw, &out) != nil {
		return planDoc{}, false
	}
	return out, true
}

func stageOutput(stages []common.StageResult, id common.StageID) (json.RawMessage, bool) {
	for _, s := range stages {
		if s.Stage == id && s.Status == common.StageStatusOk && len(s.Output) > 0 {
			return s.Output, true
		}
	}
	return nil, false
}

func acRows(in Input, v common.Verdict, stepsRev int) []acRow {
	skills := map[string][]string{}
	for _, c := range v.Cases {
		if c.ACID != "" && c.SkillKey != "" && !slices.Contains(skills[c.ACID], c.SkillKey) {
			skills[c.ACID] = append(skills[c.ACID], c.SkillKey)
		}
	}
	var rows []acRow
	for _, r := range v.PerAC {
		sk := append([]string(nil), skills[r.ACID]...)
		sort.Strings(sk)
		rev := "n/a"
		if stepsRev > 0 {
			rev = fmt.Sprint(stepsRev)
		}
		rows = append(rows, acRow{
			ID: cell(r.ACID), Status: string(r.Status), StepsRev: rev,
			Skills: orDash(cell(strings.Join(sk, ", "))), Evidence: evidenceLinks(in, v.RunID, r.EvidenceKeys),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool { return acOrder(rows[i].ID) < acOrder(rows[j].ID) })
	return rows
}

// acOrder sorts AC-2 before AC-10.
func acOrder(id string) string {
	n := strings.TrimPrefix(id, "AC-")
	return fmt.Sprintf("%08s", n) + id
}

func evidenceLinks(in Input, runID string, keys []string) string {
	if len(keys) == 0 {
		return "–"
	}
	sorted := append([]string(nil), keys...)
	sort.Strings(sorted)
	links := make([]string, 0, len(sorted))
	for _, k := range sorted {
		label := cell(k[strings.LastIndex(k, "/")+1:])
		switch {
		case in.EvidenceURLs[k] != "":
			links = append(links, "["+label+"]("+in.EvidenceURLs[k]+")")
		case in.BaseURL != "":
			links = append(links, "["+label+"]("+strings.TrimRight(in.BaseURL, "/")+"/runs/"+url.PathEscape(runID)+"?evidence="+url.QueryEscape(k)+")")
		default:
			links = append(links, label)
		}
	}
	return strings.Join(links, ", ")
}

func scoreRows(stages []common.StageResult) []scoreRow {
	raw, ok := stageOutput(stages, common.StageS04)
	if !ok {
		return nil
	}
	var s common.ScoresOutput
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	return []scoreRow{
		{"Task complexity", fmt.Sprint(s.Task.Score)},
		{"Testing complexity", fmt.Sprint(s.Testing.Score)},
		{"Blast radius", fmt.Sprint(s.BlastRadius.Score)},
	}
}

func classification(m map[string]int) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", cell(k), m[k]))
	}
	return strings.Join(parts, " · ")
}

func deltas(d *common.VerdictDeltas) []string {
	if d == nil {
		return nil
	}
	var out []string
	if len(d.NewlyFailing) > 0 {
		out = append(out, "Newly failing: "+cell(strings.Join(d.NewlyFailing, ", ")))
	}
	if len(d.NewlyPassing) > 0 {
		out = append(out, "Newly passing: "+cell(strings.Join(d.NewlyPassing, ", ")))
	}
	if len(d.Flakes) > 0 {
		out = append(out, "Flaky: "+cell(strings.Join(d.Flakes, ", ")))
	}
	if d.CoverageDeltaPct != 0 {
		out = append(out, fmt.Sprintf("Changed-line coverage %+.1f points", d.CoverageDeltaPct))
	}
	return out
}

func history(previous []common.Verdict, current common.Verdict, pass int) []historyRow {
	var rows []historyRow
	for _, p := range previous {
		if p.Pass >= pass || p.Pass == 0 {
			continue
		}
		rows = append(rows, historyRow{Pass: p.Pass, Overall: string(p.Overall), Passing: passing(p), Cost: usd(p.CostUsdMicros)})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Pass < rows[j].Pass })
	return append(rows, historyRow{Pass: pass, Overall: string(current.Overall), Passing: passing(current), Cost: usd(current.CostUsdMicros), Current: true})
}

func passing(v common.Verdict) string {
	n := 0
	for _, r := range v.PerAC {
		if r.Status == common.AcStatusPass {
			n++
		}
	}
	return fmt.Sprintf("%d/%d", n, len(v.PerAC))
}

func duration(stages []common.StageResult) (string, bool) {
	var first, last time.Time
	for _, s := range stages {
		if s.StartedAt != nil && (first.IsZero() || s.StartedAt.Before(first)) {
			first = s.StartedAt.Time
		}
		if s.EndedAt != nil && s.EndedAt.After(last) {
			last = s.EndedAt.Time
		}
	}
	if first.IsZero() || last.IsZero() || last.Before(first) {
		return "", false
	}
	d := last.Sub(first).Round(time.Second)
	return d.String(), true
}

// cell makes s safe inside a markdown table cell or a list item: no pipes, no
// line breaks.
func cell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.ReplaceAll(s, "\n", " ")
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func usd(micros int64) string { return fmt.Sprintf("$%.2f", float64(micros)/1e6) }

func num(f float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", f), "0"), ".")
}
