package render

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	maxEvidenceLinks = 3
	maxNoteRunes     = 600
	none             = "—"
)

// view is what the templates read. Every string is already redacted and
// escaped for a markdown table cell, so the templates only lay it out.
type view struct {
	TicketRef, Marker, PRMarker string
	Pass                        int
	Overall, OverallText        string
	Label                       string
	Commit, Duration, Cost      string
	WouldWrite                  bool
	ACs                         []acRow
	ACsPassed, ACsTotal         int
	Gates                       []gateRow
	GatesFailed                 int
	Scores                      []scoreRow
	Classification              []countRow
	IntegrityFailures           []string
	AcceptedRisks               []string
	History                     []historyRow
	Clarifications              []string
	Notes                       string
	PRLink, ConsoleLink         string
	BundleLink                  string
	CheckName, CheckState       string
	StepsRevision               string
}

type acRow struct{ ID, Status, StepsRev, Skills, Evidence string }
type gateRow struct{ Name, Value, Threshold, Result string }
type scoreRow struct{ Name, Value string }
type countRow struct {
	Name  string
	Count int
}
type historyRow struct {
	Pass                      int
	Result, Commit, ACs, Cost string
}

// OverallText is how an outcome reads in a title.
func OverallText(o common.Overall) string {
	return strings.ToUpper(strings.ReplaceAll(string(o), "_", " "))
}

// CheckState is the state of the forge-qa pull request check for an outcome:
// success, failure, or neutral for an outcome that is neither.
func CheckState(o common.Overall) string {
	switch o {
	case common.OverallPass:
		return "success"
	case common.OverallFail:
		return "failure"
	default:
		return "neutral"
	}
}

func (e *Engine) buildView(ctx context.Context, in Input) (view, error) {
	v := in.Bundle.Verdict
	if v == nil {
		return view{}, fmt.Errorf("%w: bundle has no verdict", ports.ErrInvalid)
	}
	label, err := LabelFor(v.Overall)
	if err != nil {
		return view{}, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
	}
	ref := cleanRef(v.TicketRef)
	out := view{
		TicketRef: ref, Marker: "forge:qa:" + ref, PRMarker: "forge:qa:" + ref + ":pr", Pass: v.Pass,
		Overall: string(v.Overall), OverallText: OverallText(v.Overall), Label: label,
		Commit: none, Duration: duration(in.Bundle.Stages, in.Elapsed), Cost: usd(v.CostUsdMicros),
		WouldWrite: in.Ticketless, CheckName: CheckName, CheckState: CheckState(v.Overall),
		ConsoleLink: e.consolePath(v.RunID, ""), StepsRevision: none,
	}
	out.BundleLink = e.consolePath(v.RunID, "/outputs/bundle")
	out.Notes = cleanNote(v.Notes)
	steps := stepsOf(in.Bundle.Stages)
	if steps.Revision > 0 {
		out.StepsRevision = fmt.Sprintf("rev %d (%s)", steps.Revision, cell(steps.Status))
	}
	commit := none
	if in.Run != nil && in.Run.Ref != nil {
		if c := in.Run.Ref.Commit; c != "" {
			commit = shortCommit(c)
			out.Commit = commit
		}
		out.PRLink = prLink(in.Run.Ref.PRURL)
	}
	skills := skillsByAC(v.Cases)
	stepsRev := none
	if steps.Revision > 0 {
		stepsRev = "rev " + strconv.Itoa(steps.Revision)
	}
	for _, ac := range v.PerAC {
		out.ACs = append(out.ACs, acRow{
			ID: cell(ac.ACID), Status: statusText(ac.Status), StepsRev: stepsRev,
			Skills: joinOr(skills[ac.ACID], ", "), Evidence: e.evidence(ctx, v.RunID, ac.EvidenceKeys),
		})
		out.ACsTotal++
		if ac.Status == common.AcStatusPass {
			out.ACsPassed++
		}
	}
	for _, g := range v.Gates {
		row := gateRow{Name: cell(g.Name), Value: num(g.Value), Threshold: num(g.Threshold), Result: "pass"}
		if !g.Passed {
			out.GatesFailed++
			row.Result = "fail"
			if g.Severity == common.GateSeverityRisk {
				row.Result = "risk"
			}
		}
		out.Gates = append(out.Gates, row)
	}
	out.Scores = scoresOf(in.Bundle.Stages)
	out.Classification = classOf(v.Classification)
	for _, c := range v.Integrity {
		if !c.Passed {
			out.IntegrityFailures = append(out.IntegrityFailures, joinDetail(cell(c.Check), c.Details))
		}
	}
	for _, r := range v.AcceptedRisks {
		out.AcceptedRisks = append(out.AcceptedRisks, fmt.Sprintf("%s: %s (accepted by %s)", cell(r.ACID), cell(r.Reason), cell(r.Actor)))
	}
	for _, q := range in.Clarifications {
		out.Clarifications = append(out.Clarifications, cell(q))
	}
	history := append(slices.Clone(in.History), PassFromVerdict(*v, commit))
	history = dedupePass(history)
	for _, h := range history {
		c := h.Commit
		if c == "" {
			c = none
		}
		out.History = append(out.History, historyRow{
			Pass: h.Pass, Result: OverallText(h.Overall), Commit: c,
			ACs: fmt.Sprintf("%d of %d", h.ACsPassed, h.ACsTotal), Cost: usd(h.CostUsdMicros),
		})
	}
	return out, nil
}

// dedupePass keeps one row per pass number, the last one given, ordered by pass.
func dedupePass(rows []PassRecord) []PassRecord {
	last := map[int]PassRecord{}
	for _, r := range rows {
		last[r.Pass] = r
	}
	out := make([]PassRecord, 0, len(last))
	for _, r := range last {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pass < out[j].Pass })
	return out
}

func (e *Engine) consolePath(runID, suffix string) string {
	return ConsoleRunURL(e.opts.ConsoleURL, runID) + suffix
}

func (e *Engine) evidence(ctx context.Context, runID string, keys []string) string {
	if len(keys) == 0 {
		return none
	}
	var links []string
	for i, key := range keys {
		if i == maxEvidenceLinks {
			links = append(links, fmt.Sprintf("+%d more", len(keys)-maxEvidenceLinks))
			break
		}
		href := ""
		if e.opts.Links != nil {
			if u, err := e.opts.Links.EvidenceURL(ctx, key); err == nil && u != "" {
				href = u
			}
		}
		if href == "" {
			href = e.consolePath(runID, "/outputs/bundle") + "?file=" + url.QueryEscape(key)
		}
		links = append(links, "["+linkText(path.Base(key))+"]("+href+")")
	}
	return strings.Join(links, " · ")
}

type stepsDoc struct {
	Revision int
	Status   string
}

func stepsOf(stages []common.StageResult) stepsDoc {
	var doc struct {
		Steps struct {
			Revision int    `json:"revision"`
			Status   string `json:"status"`
		} `json:"steps"`
	}
	if raw, ok := stageOutput(stages, common.StageS06); ok && json.Unmarshal(raw, &doc) == nil {
		return stepsDoc{Revision: doc.Steps.Revision, Status: doc.Steps.Status}
	}
	return stepsDoc{}
}

func scoresOf(stages []common.StageResult) []scoreRow {
	raw, ok := stageOutput(stages, common.StageS04)
	if !ok {
		return nil
	}
	var doc common.ScoresOutput
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	if doc.Task.Kind == "" && doc.Testing.Kind == "" && doc.BlastRadius.Kind == "" {
		return nil
	}
	return []scoreRow{
		{"Task complexity", strconv.Itoa(doc.Task.Score)},
		{"Testing complexity", strconv.Itoa(doc.Testing.Score)},
		{"Blast radius", strconv.Itoa(doc.BlastRadius.Score)},
	}
}

func stageOutput(stages []common.StageResult, id common.StageID) (json.RawMessage, bool) {
	for _, s := range stages {
		if s.Stage == id && s.Status == common.StageStatusOk {
			return s.Output, true
		}
	}
	return nil, false
}

// duration is the time the stages of the bundle took: the sum of the stages
// that recorded a start and an end. Time spent waiting for a person is not in it.
func duration(stages []common.StageResult, elapsed time.Duration) string {
	var total time.Duration
	for _, s := range stages {
		if s.StartedAt != nil && s.EndedAt != nil && s.EndedAt.After(s.StartedAt.Time) {
			total += s.EndedAt.Sub(s.StartedAt.Time)
		}
	}
	if total == 0 {
		total = elapsed
	}
	if total <= 0 {
		return none
	}
	return total.Round(time.Second).String()
}

func skillsByAC(cases []common.CaseResult) map[string][]string {
	set := map[string]map[string]bool{}
	for _, c := range cases {
		if c.ACID == "" || c.SkillKey == "" {
			continue
		}
		if set[c.ACID] == nil {
			set[c.ACID] = map[string]bool{}
		}
		set[c.ACID][c.SkillKey] = true
	}
	out := map[string][]string{}
	for ac, keys := range set {
		for k := range keys {
			out[ac] = append(out[ac], cell(k))
		}
		sort.Strings(out[ac])
	}
	return out
}

func classOf(m map[string]int) []countRow {
	var out []countRow
	for k, n := range m {
		out = append(out, countRow{Name: cell(k), Count: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func statusText(s common.AcStatus) string { return strings.ToUpper(string(s)) }

func joinOr(list []string, sep string) string {
	if len(list) == 0 {
		return none
	}
	return strings.Join(list, sep)
}

func joinDetail(name, detail string) string {
	if detail == "" {
		return name
	}
	return name + ": " + cell(detail)
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// usd writes micros of a US dollar with at least two and at most six decimals.
func usd(micros int64) string {
	neg := micros < 0
	if neg {
		micros = -micros
	}
	frac := fmt.Sprintf("%06d", micros%1_000_000)
	frac = strings.TrimRight(frac, "0")
	for len(frac) < 2 {
		frac += "0"
	}
	s := fmt.Sprintf("$%d.%s", micros/1_000_000, frac)
	if neg {
		return "-" + s
	}
	return s
}

func shortCommit(c string) string {
	if len(c) > 7 {
		c = c[:7]
	}
	return "`" + strings.Map(func(r rune) rune {
		if r <= ' ' || r == '`' || r == '|' {
			return -1
		}
		return r
	}, c) + "`"
}

func prLink(u string) string {
	if u == "" {
		return ""
	}
	parsed, err := url.Parse(u)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return ""
	}
	return parsed.String()
}

// cleanRef keeps a ticket reference usable inside a marker and a heading.
func cleanRef(ref string) string {
	return strings.Map(func(r rune) rune {
		if r <= ' ' || r == '|' || r == '<' || r == '>' || r == '`' {
			return -1
		}
		return r
	}, ref)
}

// cell redacts s and makes it safe inside a markdown table cell and an HTML comment.
func cell(s string) string {
	s = redact.String(s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.NewReplacer("|", "\\|", "-->", "-- >", "<", "&lt;", ">", "&gt;").Replace(s)
	return s
}

// linkText is a file name shown as link text. It is not redacted: a long
// number in a name is not a card number, and the key never holds a secret.
func linkText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer("[", "(", "]", ")", "|", "\\|", "<", "&lt;", ">", "&gt;").Replace(s)
}

// cleanNote redacts a free-text note and cuts it to a readable length.
func cleanNote(s string) string {
	s = strings.TrimSpace(redact.String(s))
	s = strings.NewReplacer("-->", "-- >", "<", "&lt;", ">", "&gt;").Replace(s)
	if r := []rune(s); len(r) > maxNoteRunes {
		s = string(r[:maxNoteRunes]) + "…"
	}
	return s
}

// slackEscape escapes the three characters Slack treats as markup.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(redact.String(s))
}
