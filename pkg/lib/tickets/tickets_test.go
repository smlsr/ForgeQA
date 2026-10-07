package tickets_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

func TestTickets_AC1_pastedExampleIsParsed(t *testing.T) {
	tk, warns := mustParse(t, common.TicketSourcePasted, readFile(t, "examples", "pasted-ticket.md"))
	if tk.TempID != "HOS-42" || tk.Source != common.TicketSourcePasted {
		t.Errorf("tempId %q source %q", tk.TempID, tk.Source)
	}
	if !strings.HasPrefix(tk.Summary, "Real-time ES↔EN translation") {
		t.Errorf("summary %q", tk.Summary)
	}
	if tk.Why == "" || tk.What == "" {
		t.Errorf("why %q what %q must both be populated", tk.Why, tk.What)
	}
	if !hasWarning(warns, "what_from_summary") {
		t.Errorf("a ticket with no What section must warn what_from_summary: %v", warns)
	}
	var kinds []common.AcKind
	for _, ac := range tk.AcceptanceCriteria {
		kinds = append(kinds, ac.Kind)
	}
	want := []common.AcKind{common.AcKindHappy, common.AcKindHappy, common.AcKindNegative}
	if len(kinds) != 3 || kinds[0] != want[0] || kinds[1] != want[1] || kinds[2] != want[2] {
		t.Errorf("AC kinds %v, want %v", kinds, want)
	}
	if tk.AcceptanceCriteria[2].HasTag("negative") {
		t.Errorf("a kind hint must not stay in Tags: %v", tk.AcceptanceCriteria[2].Tags)
	}
	if len(tk.NFRs) != 1 || tk.NFRs[0].ID != "NFR-1" {
		t.Errorf("nfrs %+v", tk.NFRs)
	}
	if tk.Environment == nil || tk.Environment.Name != "staging" || !strings.Contains(tk.Environment.TestData, "translation-refund-es-en") {
		t.Errorf("environment %+v", tk.Environment)
	}
	if len(tk.OutOfScope) != 1 || tk.OutOfScope[0] != "PT-BR routing." {
		t.Errorf("out of scope %v", tk.OutOfScope)
	}
	if tk.ForgeMode == nil || *tk.ForgeMode != "feature" || tk.ForgeRepo == nil {
		t.Errorf("forge mode/repo %v %v", tk.ForgeMode, tk.ForgeRepo)
	}
	if len(tk.AreasProposed) != 2 {
		t.Errorf("components %v", tk.AreasProposed)
	}
	if tk.TechnicalDetails != nil || tk.FeatureFlag != nil || tk.ReleaseNotes != nil || tk.UserInterface != nil ||
		tk.Logging != nil || tk.Metrics != nil || tk.DependenciesRisks != nil || len(tk.AnalyticsEvents) != 0 {
		t.Errorf("optional sections the markdown does not have must be nil: %+v", tk)
	}
	assertSchemaValid(t, tk)
}

func hasWarning(ws []tickets.Warning, code string) bool {
	for _, w := range ws {
		if w.Code == code {
			return true
		}
	}
	return false
}

func assertSchemaValid(t *testing.T, tk common.Ticket) {
	t.Helper()
	b, err := json.Marshal(tk)
	if err != nil {
		t.Fatal(err)
	}
	if err := jsonschema.Validate("ticket", b); err != nil {
		t.Errorf("payload does not satisfy schemas/ticket.json: %v", err)
	}
}

func TestTickets_AC2_jsonExampleRoundTrip(t *testing.T) {
	items := exampleTickets(t)
	if len(items) < 2 {
		t.Fatalf("example has %d tickets", len(items))
	}
	for _, raw := range items {
		var id struct {
			TempID string `json:"tempId"`
		}
		_ = json.Unmarshal(raw, &id)
		t.Run(id.TempID, func(t *testing.T) {
			tk, warns := mustParse(t, common.TicketSourceApi, raw)
			if len(warns) != 0 {
				t.Errorf("warnings %v", warns)
			}
			assertSchemaValid(t, tk)
			assertJSONSubset(t, raw, tk)

			md := tickets.Render(tk)
			again, _ := mustParse(t, common.TicketSourcePasted, []byte(md))
			if got, want := canon(t, again), canon(t, tk); got != want {
				t.Errorf("render round trip differs\n got: %s\nwant: %s\nmarkdown:\n%s", got, want, md)
			}
			if again2 := tickets.Render(again); again2 != md {
				t.Errorf("Render is not stable:\n%s\n---\n%s", md, again2)
			}
		})
	}
}

// assertJSONSubset checks that every non-empty value of the source JSON is in
// the normalized ticket unchanged.
func assertJSONSubset(t *testing.T, raw []byte, tk common.Ticket) {
	t.Helper()
	var src, got map[string]any
	if err := json.Unmarshal(raw, &src); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(tk)
	_ = json.Unmarshal(b, &got)
	for k, v := range src {
		v = pruneEmpty(v)
		if isEmptyJSON(v) {
			continue
		}
		if k == "acceptanceCriteria" {
			continue
		}
		wantB, _ := json.Marshal(v)
		gotB, _ := json.Marshal(pruneEmpty(got[k]))
		if string(wantB) != string(gotB) {
			t.Errorf("field %s: stored %s, source %s", k, gotB, wantB)
		}
	}
	srcACs, _ := src["acceptanceCriteria"].([]any)
	gotACs, _ := got["acceptanceCriteria"].([]any)
	if len(srcACs) != len(gotACs) {
		t.Fatalf("acceptanceCriteria: %d stored, %d in source", len(gotACs), len(srcACs))
	}
	for i := range srcACs {
		s, g := srcACs[i].(map[string]any), gotACs[i].(map[string]any)
		for _, f := range []string{"id", "kind", "text"} {
			if s[f] != g[f] {
				t.Errorf("AC %d %s: stored %v, source %v", i+1, f, g[f], s[f])
			}
		}
	}
}

func isEmptyJSON(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// pruneEmpty drops null, empty string, empty list and empty object values
// from a decoded JSON value, because the ticket omits them on purpose.
func pruneEmpty(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if e = pruneEmpty(e); !isEmptyJSON(e) {
				out[k] = e
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(x))
		for _, e := range x {
			out = append(out, pruneEmpty(e))
		}
		return out
	}
	return v
}

func TestTickets_AC3_structuralGateFlagsAShortWhy(t *testing.T) {
	tk := validPass(t)
	if rep := tickets.Structural(tk, tickets.Template{}); !rep.Passed || len(rep.Missing) != 0 {
		t.Fatalf("the passing fixture must pass: %+v", rep)
	}
	tk.Why = "Agents want retry."
	rep := tickets.Structural(tk, tickets.Template{})
	if rep.Passed || len(rep.Missing) != 1 {
		t.Fatalf("report %+v", rep)
	}
	got := rep.Missing[0]
	if got.Field != "why" || got.Kind != "malformed" || got.Expected != "40–150 words" || got.Found != "3 words" {
		t.Errorf("missing %+v", got)
	}
}

func TestTickets_AC3_gateFixtures(t *testing.T) {
	dir := repoPath(t, "fixtures", "data", "tickets", "gate")
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil || len(files) != 12 {
		t.Fatalf("want 12 gate fixtures, got %d (%v)", len(files), err)
	}
	failField := map[string][2]string{
		"fail-01": {"why", "malformed"},
		"fail-02": {"what", "absent"},
		"fail-03": {"acceptanceCriteria", "malformed"},
		"fail-04": {"acceptanceCriteria", "malformed"},
		"fail-05": {"environment", "malformed"},
		"fail-06": {"what", "placeholder"},
	}
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			tk, _ := mustParse(t, common.TicketSourceFile, raw)
			assertSchemaValid(t, tk)
			rep := tickets.Structural(tk, tickets.Template{})
			if strings.HasPrefix(name, "pass-") {
				if !rep.Passed {
					t.Errorf("must pass the structural gate: %+v", rep.Missing)
				}
				return
			}
			want := failField[name[:7]]
			if rep.Passed || len(rep.Missing) == 0 {
				t.Fatalf("must fail the structural gate")
			}
			if rep.Missing[0].Field != want[0] || rep.Missing[0].Kind != want[1] {
				t.Errorf("first missing %+v, want %v", rep.Missing[0], want)
			}
		})
	}
}

func TestTickets_AC4_declinedAndProposedAreKept(t *testing.T) {
	md := `# T-1 — Numbering
Issue Type: Story

## Why
` + words(45) + `

## What
Change a thing.

## Acceptance Criteria
- [ ] AC-1: Given a, when b, then c.
- [ ] AC-2 (negative): Given a, when b, then c fails.
- [ ] AC-3 (declined): Given declined, when b, then c.
- [ ] AC-4 (edge): Given e, when b, then c.
- [ ] AC-5 (edge, proposed): Given proposed, when b, then c.
`
	tk, _ := mustParse(t, common.TicketSourcePasted, []byte(md))
	if len(tk.AcceptanceCriteria) != 5 {
		t.Fatalf("all five ACs are kept: %+v", tk.AcceptanceCriteria)
	}
	ac3, ac5 := tk.AcceptanceCriteria[2], tk.AcceptanceCriteria[4]
	if !ac3.HasTag("declined") || ac5.HasTag("proposed") == false || ac5.Kind != common.AcKindEdge {
		t.Errorf("tags not kept: %+v %+v", ac3, ac5)
	}
	gating := tickets.GatingACs(tk, tickets.DefaultTemplate())
	if len(gating) != 3 {
		t.Errorf("gating counts only untagged ACs, got %d", len(gating))
	}
	rep := tickets.Structural(tk, tickets.Template{})
	if !rep.Passed {
		t.Errorf("three gating ACs pass: %+v", rep.Missing)
	}

	patch := `{"acceptanceCriteria":[{"id":"AC-1"},{"id":"AC-2"},{"id":"AC-4"},{"kind":"edge","text":"Given n, when b, then c."}]}`
	next, err := tickets.Apply(tk, []byte(patch))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, ac := range next.AcceptanceCriteria {
		ids = append(ids, ac.ID)
	}
	if got := strings.Join(ids, ","); got != "AC-1,AC-2,AC-3,AC-4,AC-5,AC-6" {
		t.Errorf("ids %s: declined and proposed stay, the new one is AC-6", got)
	}
	if n := tickets.NextACNumber(next); n != 7 {
		t.Errorf("next number %d", n)
	}

	removed, err := tickets.Apply(next, []byte(`{"acceptanceCriteria":[{"id":"AC-1"},{"text":"Given x, when y, then z."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	last := removed.AcceptanceCriteria[len(removed.AcceptanceCriteria)-1]
	if last.ID != "AC-7" {
		t.Errorf("a number is never reused after AC-2, AC-4 and AC-6 were removed: got %s", last.ID)
	}
}

func words(n int) string {
	return strings.TrimSpace(strings.Repeat("word ", n))
}

func TestTickets_AC5_adfMatchesMarkdownFixture(t *testing.T) {
	adf, _ := mustParse(t, common.TicketSourceJira, readFile(t, "fixtures", "data", "tickets", "hos-42.adf.json"))
	md, _ := mustParse(t, common.TicketSourcePasted, readFile(t, "fixtures", "data", "tickets", "hos-42.md"))

	if adf.Key != "HOS-42" || adf.Summary == "" || adf.Source != common.TicketSourceJira {
		t.Errorf("issue fields: key %q summary %q source %q", adf.Key, adf.Summary, adf.Source)
	}
	if len(adf.AcceptanceCriteria) != 6 {
		t.Fatalf("ADF ACs: %d", len(adf.AcceptanceCriteria))
	}
	for i := range md.AcceptanceCriteria {
		if adf.AcceptanceCriteria[i].Raw != md.AcceptanceCriteria[i].Raw {
			t.Errorf("AC line %d\nadf: %q\n md: %q", i+1, adf.AcceptanceCriteria[i].Raw, md.AcceptanceCriteria[i].Raw)
		}
	}
	// the issue fields add summary, key, type, priority, labels and components;
	// everything the description carries must be identical.
	adf.Key, adf.Summary, adf.Priority, adf.Labels, adf.AreasProposed, adf.Source = "", "", "", nil, nil, ""
	md.Summary, md.Source = "", ""
	if got, want := canon(t, adf), canon(t, md); got != want {
		t.Errorf("ADF and markdown differ\nadf: %s\n md: %s", got, want)
	}
}

func TestTickets_AC5_adfMarkdownHasTheFixtureHeadings(t *testing.T) {
	var issue struct {
		Fields struct {
			Description any `json:"description"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(readFile(t, "fixtures", "data", "tickets", "hos-42.adf.json"), &issue); err != nil {
		t.Fatal(err)
	}
	got := tickets.ADFToMarkdown(issue.Fields.Description)
	want := string(readFile(t, "fixtures", "data", "tickets", "hos-42.md"))
	if nonBlank(got) != nonBlank(want) {
		t.Errorf("ADF conversion differs from the markdown fixture\n got:\n%s\nwant:\n%s", got, want)
	}
}

func nonBlank(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, strings.TrimRight(l, " "))
		}
	}
	return strings.Join(out, "\n")
}

func TestTickets_parseJiraWikiAndCustomFields(t *testing.T) {
	desc := "h2. Why\n" + words(45) + "\n\nh2. What\nDo it.\n\nh2. Acceptance Criteria\n* AC-1: Given a, when b, then c.\n* AC-2 (negative): Given a, when b, then d.\n"
	issue, _ := json.Marshal(map[string]any{
		"key": "HOS-7",
		"fields": map[string]any{
			"summary": "Wiki ticket", "issuetype": map[string]string{"name": "Bug"}, "priority": map[string]string{"name": "Low"},
			"labels": []string{"temp:X-1", "keep"}, "description": desc,
			"customfield_1": map[string]string{"value": "bug"}, "customfield_2": "https://example.com/r", "customfield_3": "preview",
		},
	})
	tk, _, err := tickets.ParseWith(tickets.Options{Jira: tickets.JiraFields{ForgeMode: "customfield_1", ForgeRepo: "customfield_2", Environment: "customfield_3"}}, common.TicketSourceJira, issue)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Key != "HOS-7" || tk.TempID != "X-1" || tk.IssueType != common.IssueTypeBug || tk.Priority != common.PriorityLow {
		t.Errorf("fields: %+v", tk)
	}
	if len(tk.Labels) != 1 || tk.Labels[0] != "keep" || len(tk.AcceptanceCriteria) != 2 || tk.AcceptanceCriteria[1].Kind != common.AcKindNegative {
		t.Errorf("labels %v acs %+v", tk.Labels, tk.AcceptanceCriteria)
	}
	if tk.ForgeMode == nil || *tk.ForgeMode != "bug" || tk.ForgeRepo == nil || tk.Environment == nil || tk.Environment.Name != "preview" {
		t.Errorf("custom fields not mapped: %+v", tk)
	}
}

func TestTickets_parseExpandedTemplateSections(t *testing.T) {
	md := `# E-1 — Expanded
Issue Type: Story

## Why
` + words(45) + `

## What
Thing.

## Acceptance Criteria
- [ ] AC-1: Given a, when b, then c.
- [ ] AC-2: Given a, when b, then d.
(AI-expanded — proposed additional ACs, author to accept or decline; sources: x.go)
- [ ] AC-3 (flag off, proposed): Given off, when b, then nothing.

## Feature Flag & Rollout
(AI-expanded — sources: flags.yaml)
- Flag name: LOGGER_X · Owner: platform
- Default per environment: local-compose=on · preview=on · staging=on (dry-run) · prod=off
- Rollout plan: staging first · Kill switch: LOGGER_X=false
- Behavior when OFF: no trim
- Cleanup ticket: proposed FQA-99 "remove flag"

## Release Notes
- Title: Retention
- Description: Old logs go away.
- Impact 1: a · Impact 2: b
- Audience: customer | internal | both · Visibility: announce | silent

## User Interface
(AI-expanded — sources: none) Not applicable — backend only.

## Logging
- Events: logs.trimmed · info · after trim · tenant_id, removed
- Never log: tokens · Retention / destination: 30d

## Environment & Test Data
- Environment: staging (flags on)
- Test data: synthetic

## Dependencies, Risks & Links
- Depends on: P-1, P-2 · Vendors / routes / secrets in test: Redis
- Risks / rollback: none
- Links: https://example.com/a · [Spec](https://example.com/b)
`
	tk, warns := mustParse(t, common.TicketSourceFile, []byte(md))
	if !hasWarning(warns, "ai_expanded") {
		t.Errorf("AI-expanded markers must be reported: %v", warns)
	}
	if len(tk.AcceptanceCriteria) != 3 || tk.AcceptanceCriteria[2].Kind != common.AcKindFlagOff || !tk.AcceptanceCriteria[2].HasTag("proposed") {
		t.Errorf("acs %+v", tk.AcceptanceCriteria)
	}
	ff := tk.FeatureFlag
	if ff == nil || ff.Name != "LOGGER_X" || ff.Owner != "platform" || ff.Defaults == nil || ff.Defaults.Staging != "on (dry-run)" ||
		ff.Defaults.Prod != "off" || ff.KillSwitch != "LOGGER_X=false" || ff.CleanupTicketTempID != nil {
		t.Errorf("flag %+v", ff)
	}
	rn := tk.ReleaseNotes
	if rn == nil || rn.Title != "Retention" || len(rn.Impacts) != 2 || rn.Audience != "" || rn.Visibility != "" {
		t.Errorf("release notes %+v", rn)
	}
	if tk.UserInterface != nil {
		t.Errorf("not applicable section must be nil: %+v", tk.UserInterface)
	}
	if tk.Logging == nil || len(tk.Logging.Events) != 1 || tk.Logging.Events[0].Level != "info" || len(tk.Logging.Events[0].Fields) != 2 || tk.Logging.Retention != "30d" {
		t.Errorf("logging %+v", tk.Logging)
	}
	if tk.Environment == nil || tk.Environment.Name != "staging (flags on)" {
		t.Errorf("env %+v", tk.Environment)
	}
	if rep := tickets.Structural(tk, tickets.Template{}); !rep.Passed {
		t.Errorf("staging with quirks is a known environment: %+v", rep.Missing)
	}
	dr := tk.DependenciesRisks
	if dr == nil || len(dr.DependsOn) != 2 || len(dr.VendorsInTest) != 1 || len(tk.Links) != 2 {
		t.Errorf("deps %+v links %+v", dr, tk.Links)
	}
}

func TestTickets_parseRejectsBadInput(t *testing.T) {
	for name, raw := range map[string]string{"empty": "  \n", "bad enum": `{"summary":"x","issueType":"Epic","acceptanceCriteria":[]}`, "bad json": `{"summary":`, "dup ac": `{"summary":"x","why":"","what":"","acceptanceCriteria":[{"id":"AC-1","kind":"happy","text":"a"},{"id":"AC-1","kind":"happy","text":"b"}]}`} {
		if _, _, err := tickets.Parse(common.TicketSourceApi, []byte(raw)); !errors.Is(err, tickets.ErrInvalid) {
			t.Errorf("%s: err %v, want ErrInvalid", name, err)
		}
	}
}

func TestTickets_portAdapters(t *testing.T) {
	ctx := context.Background()
	p := tickets.Parser{}
	tk, err := p.Parse(ctx, common.TicketSourcePasted, readFile(t, "examples", "pasted-ticket.md"))
	if err != nil || tk.TempID != "HOS-42" {
		t.Fatalf("parse: %v %+v", err, tk)
	}
	if _, err := p.Parse(ctx, common.TicketSourcePasted, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty input err %v", err)
	}
	md, _ := p.Render(ctx, tk)
	if !strings.Contains(md, "AC-1") {
		t.Errorf("render %q", md)
	}
	rep, err := tickets.StructuralGate{}.Structural(ctx, tk, "")
	if err != nil || rep.Passed {
		t.Errorf("the pasted example has a short why: %+v %v", rep, err)
	}
	if _, err := (tickets.StructuralGate{}).Structural(ctx, tk, "v9"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown template err %v", err)
	}
}
