package reports_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
)

// Week 2026-W39 runs Monday 2026-09-21 to Sunday 2026-09-27.
func w39(day, hour int) time.Time { return time.Date(2026, 9, day, hour, 0, 0, 0, time.UTC) }

func note(title string, aud common.ReleaseAudience, vis common.ReleaseVisibility, impacts ...string) *common.ReleaseNotes {
	return &common.ReleaseNotes{Title: title, Description: title + " description.", Impacts: impacts, Audience: aud, Visibility: vis}
}

func weekTickets() []reports.MergedTicket {
	return []reports.MergedTicket{
		{TicketRef: "T-1", Key: "FQA-1", Area: "billing", MergedAt: w39(22, 10), Passed: true,
			Notes: note("Refunds in one click", common.ReleaseAudienceCustomer, common.ReleaseVisibilityAnnounce, "Refund button on the order page", "Refund email", "Audit entry", "Fourth impact is dropped")},
		{TicketRef: "T-2", Key: "FQA-2", Area: "auth", MergedAt: w39(23, 9), Passed: true,
			Notes: note("Passkey sign-in", common.ReleaseAudienceBoth, common.ReleaseVisibilityAnnounce, "Sign in without a password")},
		{TicketRef: "T-3", Key: "FQA-3", Area: "auth", MergedAt: w39(24, 9), Passed: true,
			Notes: note("Internal rename", common.ReleaseAudienceCustomer, common.ReleaseVisibilitySilent, "none")},
	}
}

func TestReports_AC2_ChangelogForCustomersDropsTheSilentTicket(t *testing.T) {
	store := newMemStore()
	src := &fakeSource{merged: weekTickets()}
	e := newEngine(t, src, store, nil, nil)

	res, err := e.Changelog(context.Background(), proj, "2026-W39", common.ReleaseAudienceCustomer)
	if err != nil {
		t.Fatalf("Changelog: %v", err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("entries = %d, want 2 (the silent ticket is excluded): %+v", len(res.Entries), res.Entries)
	}
	saved := store.saved[proj+"/2026-W39"]
	if len(saved) != 2 || saved[0].TicketRef != "T-2" || saved[1].TicketRef != "T-1" {
		t.Errorf("saved to qa_changelog_entries = %+v, want T-2 (auth) and T-1 (billing)", saved)
	}
	if !src.gotFrom.Equal(time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)) || !src.gotTo.Equal(time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("week window = %v to %v, want Monday 21 Sep to Monday 28 Sep", src.gotFrom, src.gotTo)
	}

	want := `# Changelog 2026-W39

## auth

### Passkey sign-in (FQA-2)

Passkey sign-in description.

- Sign in without a password

## billing

### Refunds in one click (FQA-1)

Refunds in one click description.

- Refund button on the order page
- Refund email
- Audit entry
`
	if res.Markdown != want {
		t.Errorf("markdown:\n%s\nwant:\n%s", res.Markdown, want)
	}
	if strings.Contains(res.Markdown, "Internal rename") || strings.Contains(res.Markdown, "Fourth impact") {
		t.Errorf("markdown lists the silent ticket or a fourth impact")
	}
	if len(res.Areas) != 2 || res.Areas[0].Area != "auth" || res.Areas[1].Area != "billing" {
		t.Errorf("areas = %+v", res.Areas)
	}
	for _, want := range []string{"<h2>auth</h2>", "<h2>billing</h2>", "Passkey sign-in", "Refund email"} {
		if !strings.Contains(res.HTML, want) {
			t.Errorf("html lacks %q", want)
		}
	}
	if strings.Contains(res.HTML, "Internal rename") || strings.Contains(res.HTML, "Missing release notes") {
		t.Errorf("html lists the silent ticket or a missing-notes block")
	}
}

func TestReports_AC2_AudienceFilter(t *testing.T) {
	tickets := []reports.MergedTicket{
		{TicketRef: "C", Key: "C", MergedAt: w39(22, 10), Passed: true, Notes: note("customer", common.ReleaseAudienceCustomer, common.ReleaseVisibilityAnnounce)},
		{TicketRef: "I", Key: "I", MergedAt: w39(22, 11), Passed: true, Notes: note("internal", common.ReleaseAudienceInternal, common.ReleaseVisibilityAnnounce)},
		{TicketRef: "B", Key: "B", MergedAt: w39(22, 12), Passed: true, Notes: note("both", common.ReleaseAudienceBoth, common.ReleaseVisibilityAnnounce)},
	}
	for audience, want := range map[common.ReleaseAudience]string{
		common.ReleaseAudienceCustomer: "C B",
		common.ReleaseAudienceInternal: "I B",
		common.ReleaseAudienceBoth:     "C I B",
	} {
		e := newEngine(t, &fakeSource{merged: tickets}, newMemStore(), nil, nil)
		res, err := e.Changelog(context.Background(), proj, "2026-W39", audience)
		if err != nil {
			t.Fatalf("Changelog(%s): %v", audience, err)
		}
		var got []string
		for _, en := range res.Entries {
			got = append(got, en.TicketRef)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("audience %s keeps %v, want %s", audience, got, want)
		}
	}
}

func TestReports_AC2_OnlyPassedAndMergedInTheWeekCount(t *testing.T) {
	tickets := []reports.MergedTicket{
		{TicketRef: "in", Key: "in", MergedAt: w39(21, 0), Passed: true, Notes: note("in at monday midnight", common.ReleaseAudienceBoth, common.ReleaseVisibilityAnnounce)},
		{TicketRef: "end", Key: "end", MergedAt: w39(27, 23), Passed: true, Notes: note("in at sunday night", common.ReleaseAudienceBoth, common.ReleaseVisibilityAnnounce)},
		{TicketRef: "next", Key: "next", MergedAt: w39(28, 0), Passed: true, Notes: note("next week", common.ReleaseAudienceBoth, common.ReleaseVisibilityAnnounce)},
		{TicketRef: "before", Key: "before", MergedAt: w39(20, 23), Passed: true, Notes: note("last week", common.ReleaseAudienceBoth, common.ReleaseVisibilityAnnounce)},
		{TicketRef: "failed", Key: "failed", MergedAt: w39(22, 0), Passed: false, Notes: note("not passed", common.ReleaseAudienceBoth, common.ReleaseVisibilityAnnounce)},
	}
	e := newEngine(t, &fakeSource{merged: tickets}, newMemStore(), nil, nil)
	res, err := e.Changelog(context.Background(), proj, "2026-W39", common.ReleaseAudienceBoth)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 || res.Entries[0].TicketRef != "in" || res.Entries[1].TicketRef != "end" {
		t.Errorf("entries = %+v, want in and end", res.Entries)
	}
	if len(res.Missing) != 0 {
		t.Errorf("missing = %+v, a ticket that did not pass is not a missing note", res.Missing)
	}
}

func TestReports_AC2_DescriptionAndImpactLimits(t *testing.T) {
	long := strings.Repeat("é", 400)
	e := newEngine(t, &fakeSource{merged: []reports.MergedTicket{
		{TicketRef: "T", Key: "T", MergedAt: w39(22, 0), Passed: true, Notes: &common.ReleaseNotes{
			Title: "t", Description: long, Impacts: []string{"a", "b", "c", "d", "e"},
			Audience: common.ReleaseAudienceBoth, Visibility: common.ReleaseVisibilityAnnounce}},
	}}, newMemStore(), nil, nil)
	res, err := e.Changelog(context.Background(), proj, "2026-W39", common.ReleaseAudienceBoth)
	if err != nil {
		t.Fatal(err)
	}
	en := res.Entries[0]
	if n := len([]rune(en.Description)); n != reports.MaxDescription || !strings.HasSuffix(en.Description, "…") {
		t.Errorf("description has %d runes, want %d ending in an ellipsis", n, reports.MaxDescription)
	}
	if len(en.Impacts) != reports.MaxImpacts {
		t.Errorf("impacts = %v, want %d", en.Impacts, reports.MaxImpacts)
	}
}

func TestReports_AC2_AnEmptyWeekSaysSo(t *testing.T) {
	store := newMemStore()
	e := newEngine(t, &fakeSource{}, store, nil, nil)
	res, err := e.Changelog(context.Background(), proj, "2026-W39", common.ReleaseAudienceCustomer)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Markdown, "No announced changes this week.") || !strings.Contains(res.HTML, "No announced changes this week.") {
		t.Errorf("markdown %q html %q", res.Markdown, res.HTML)
	}
	if _, ok := store.saved[proj+"/2026-W39"]; !ok {
		t.Errorf("an empty week was not saved")
	}
}

func TestReports_AC3_MissingReleaseNotesAreListedNotDropped(t *testing.T) {
	tickets := append(weekTickets(), reports.MergedTicket{TicketRef: "T-9", Key: "FQA-9", Area: "billing", MergedAt: w39(25, 8), Passed: true})
	store := newMemStore()
	e := newEngine(t, &fakeSource{merged: tickets}, store, nil, nil)

	res, err := e.Changelog(context.Background(), proj, "2026-W39", common.ReleaseAudienceCustomer)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 1 || res.Missing[0].Key != "FQA-9" || res.Missing[0].TicketRef != "T-9" {
		t.Fatalf("missing = %+v, want FQA-9", res.Missing)
	}
	if !strings.Contains(res.Markdown, "## Missing release notes\n\n- FQA-9\n") {
		t.Errorf("markdown lacks the Missing release notes block:\n%s", res.Markdown)
	}
	if !strings.Contains(res.HTML, "Missing release notes") || !strings.Contains(res.HTML, "<li>FQA-9</li>") {
		t.Errorf("html lacks the Missing release notes block")
	}
	for _, en := range store.saved[proj+"/2026-W39"] {
		if en.TicketRef == "T-9" {
			t.Errorf("a ticket without notes was saved as a changelog entry")
		}
	}
}

func TestReports_AC3_MissingNotesFallBackToTheTicketRef(t *testing.T) {
	e := newEngine(t, &fakeSource{merged: []reports.MergedTicket{{TicketRef: "T-77", MergedAt: w39(22, 0), Passed: true}}}, newMemStore(), nil, nil)
	res, err := e.Changelog(context.Background(), proj, "2026-W39", common.ReleaseAudienceBoth)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 1 || res.Missing[0].Key != "T-77" {
		t.Errorf("missing = %+v, want the ticket ref as key", res.Missing)
	}
}

func TestReports_AC5_ISOWeekWindows(t *testing.T) {
	for week, from := range map[string]string{
		"2026-W01": "2025-12-29",
		"2026-W39": "2026-09-21",
		"2026-W53": "2026-12-28",
		"2027-W01": "2027-01-04",
		"2024-W10": "2024-03-04",
	} {
		src := &fakeSource{}
		e := newEngine(t, src, newMemStore(), nil, nil)
		if _, err := e.Changelog(context.Background(), proj, week, common.ReleaseAudienceBoth); err != nil {
			t.Errorf("Changelog(%s): %v", week, err)
			continue
		}
		if got := src.gotFrom.Format("2006-01-02"); got != from {
			t.Errorf("%s starts %s, want %s", week, got, from)
		}
		if src.gotTo.Sub(src.gotFrom) != 7*24*time.Hour {
			t.Errorf("%s is not seven days long", week)
		}
	}
}

func TestReports_AC5_ChangelogErrors(t *testing.T) {
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, nil)
	for _, week := range []string{"", "2026-39", "2026-W00", "2026-W54", "2027-W53", "2026W39"} {
		if _, err := e.Changelog(context.Background(), proj, week, common.ReleaseAudienceBoth); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Changelog(%q) = %v, want ErrInvalid", week, err)
		}
	}
	if _, err := e.Changelog(context.Background(), proj, "2026-W39", "everyone"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("bad audience = %v, want ErrInvalid", err)
	}
	if _, err := e.Changelog(context.Background(), "", "2026-W39", common.ReleaseAudienceBoth); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no project = %v, want ErrInvalid", err)
	}
	if _, err := newEngine(t, &fakeSource{err: errBoom}, newMemStore(), nil, nil).Changelog(context.Background(), proj, "2026-W39", common.ReleaseAudienceBoth); !errors.Is(err, errBoom) {
		t.Errorf("source error = %v", err)
	}
}
