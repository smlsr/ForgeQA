package reports

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Limits of a release note (common.ReleaseNotes).
const (
	MaxDescription = 280
	MaxImpacts     = 3
)

// DefaultArea is the heading of tickets that name no area.
const DefaultArea = "general"

var weekRE = regexp.MustCompile(`^(\d{4})-W(0[1-9]|[1-4]\d|5[0-3])$`)

// MergedTicket is a ticket with a merged pull request, as the changelog sees it.
type MergedTicket struct {
	// TicketRef is the ticket reference of the runs; Key is the tracker key shown to readers.
	TicketRef string
	Key       string
	// Area is the ticket's main area slug; empty means DefaultArea.
	Area     string
	PRRef    string
	MergedAt time.Time
	// Passed is true when the ticket reached qa:pass or a manual reviewer accepted it.
	Passed bool
	// Notes is the ticket's release-notes block; nil when it has none.
	Notes *common.ReleaseNotes
}

// ChangelogEntry is one line of the changelog and one qa_changelog_entries row.
type ChangelogEntry struct {
	TicketRef   string                   `json:"ticketRef"`
	Key         string                   `json:"key"`
	Area        string                   `json:"area"`
	Title       string                   `json:"title"`
	Description string                   `json:"description"`
	Impacts     []string                 `json:"impacts"`
	Audience    common.ReleaseAudience   `json:"audience"`
	Visibility  common.ReleaseVisibility `json:"visibility"`
	MergedAt    time.Time                `json:"mergedAt"`
}

// ChangelogArea groups entries under one area heading.
type ChangelogArea struct {
	Area    string           `json:"area"`
	Entries []ChangelogEntry `json:"entries"`
}

// MissingNote names a passed and merged ticket that has no release-notes block.
type MissingNote struct {
	TicketRef string `json:"ticketRef"`
	Key       string `json:"key"`
}

// ChangelogResult is the result of Changelog.
type ChangelogResult struct {
	ProjectID string                 `json:"projectId"`
	Week      string                 `json:"week"`
	Audience  common.ReleaseAudience `json:"audience"`
	From      time.Time              `json:"from"`
	To        time.Time              `json:"to"`
	Areas     []ChangelogArea        `json:"areas"`
	Entries   []ChangelogEntry       `json:"entries"`
	Missing   []MissingNote          `json:"missing"`
	Markdown  string                 `json:"markdown"`
	HTML      string                 `json:"html"`
}

// Changelog collects the tickets that passed QA and merged in the ISO week
// ("2026-W39"), keeps those whose release notes are announced and addressed to
// audience, saves them to qa_changelog_entries and renders them grouped by area.
// A passed and merged ticket without release notes is listed under "Missing
// release notes" instead of being dropped. Audience customer keeps notes for
// customers and for both; internal keeps notes for internal readers and for both;
// both keeps every announced note.
func (e *Engine) Changelog(ctx context.Context, projectID, week string, audience common.ReleaseAudience) (ChangelogResult, error) {
	if projectID == "" {
		return ChangelogResult{}, fmt.Errorf("%w: changelog needs a project", ports.ErrInvalid)
	}
	if !audience.Valid() {
		return ChangelogResult{}, fmt.Errorf("%w: audience %q", ports.ErrInvalid, audience)
	}
	from, to, err := e.weekWindow(week)
	if err != nil {
		return ChangelogResult{}, err
	}
	tickets, err := e.src.MergedTickets(ctx, projectID, from, to)
	if err != nil {
		return ChangelogResult{}, fmt.Errorf("reports: merged tickets: %w", err)
	}
	res := ChangelogResult{ProjectID: projectID, Week: week, Audience: audience, From: from, To: to}
	res.Entries, res.Missing = selectEntries(tickets, from, to, audience)
	res.Areas = groupByArea(res.Entries)

	if err := e.store.SaveChangelog(ctx, projectID, week, res.Entries); err != nil {
		return ChangelogResult{}, fmt.Errorf("reports: save changelog: %w", err)
	}
	var md, html bytes.Buffer
	if err := e.tpl.changelogMD.Execute(&md, res); err != nil {
		return ChangelogResult{}, fmt.Errorf("reports: render changelog markdown: %w", err)
	}
	if err := e.tpl.changelogHTML.Execute(&html, res); err != nil {
		return ChangelogResult{}, fmt.Errorf("reports: render changelog html: %w", err)
	}
	res.Markdown, res.HTML = strings.TrimRight(md.String(), "\n")+"\n", html.String()
	return res, nil
}

func (e *Engine) weekWindow(week string) (time.Time, time.Time, error) {
	m := weekRE.FindStringSubmatch(week)
	if m == nil {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: week %q, want YYYY-Www", ports.ErrInvalid, week)
	}
	year, _ := strconv.Atoi(m[1])
	n, _ := strconv.Atoi(m[2])
	// January 4th is always in ISO week 1; step back to that week's Monday.
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, e.loc)
	monday := jan4.AddDate(0, 0, -((int(jan4.Weekday())+6)%7)+7*(n-1))
	if y, w := monday.ISOWeek(); y != year || w != n {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: year %d has no ISO week %d", ports.ErrInvalid, year, n)
	}
	return monday, monday.AddDate(0, 0, 7), nil
}

func selectEntries(tickets []MergedTicket, from, to time.Time, audience common.ReleaseAudience) ([]ChangelogEntry, []MissingNote) {
	var entries []ChangelogEntry
	var missing []MissingNote
	for _, t := range tickets {
		if !t.Passed || t.MergedAt.Before(from) || !t.MergedAt.Before(to) {
			continue
		}
		key := t.Key
		if key == "" {
			key = t.TicketRef
		}
		if t.Notes == nil {
			missing = append(missing, MissingNote{TicketRef: t.TicketRef, Key: key})
			continue
		}
		if t.Notes.Visibility == common.ReleaseVisibilitySilent || !addressedTo(t.Notes.Audience, audience) {
			continue
		}
		area := t.Area
		if area == "" {
			area = DefaultArea
		}
		impacts := t.Notes.Impacts
		if len(impacts) > MaxImpacts {
			impacts = impacts[:MaxImpacts]
		}
		entries = append(entries, ChangelogEntry{
			TicketRef: t.TicketRef, Key: key, Area: area,
			Title: t.Notes.Title, Description: clip(t.Notes.Description, MaxDescription),
			Impacts:  append([]string{}, impacts...),
			Audience: t.Notes.Audience, Visibility: t.Notes.Visibility, MergedAt: t.MergedAt,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Area != entries[j].Area {
			return entries[i].Area < entries[j].Area
		}
		if !entries[i].MergedAt.Equal(entries[j].MergedAt) {
			return entries[i].MergedAt.Before(entries[j].MergedAt)
		}
		return entries[i].Key < entries[j].Key
	})
	sort.Slice(missing, func(i, j int) bool { return missing[i].Key < missing[j].Key })
	return entries, missing
}

func addressedTo(note, want common.ReleaseAudience) bool {
	return want == common.ReleaseAudienceBoth || note == common.ReleaseAudienceBoth || note == want
}

func groupByArea(entries []ChangelogEntry) []ChangelogArea {
	var out []ChangelogArea
	for _, en := range entries {
		if n := len(out); n == 0 || out[n-1].Area != en.Area {
			out = append(out, ChangelogArea{Area: en.Area})
		}
		out[len(out)-1].Entries = append(out[len(out)-1].Entries, en)
	}
	return out
}

// clip cuts s to at most max runes, ending with an ellipsis when it cut.
func clip(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}
