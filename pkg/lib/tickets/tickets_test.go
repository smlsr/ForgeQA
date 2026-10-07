package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const gateDir = "../../../fixtures/data/tickets/gate"

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustParse(t *testing.T, src common.TicketSource, raw []byte) common.Ticket {
	t.Helper()
	tk, _, err := Parse(src, raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return tk
}

func exampleTicket(t *testing.T, tempID string) (obj json.RawMessage, tk common.Ticket) {
	t.Helper()
	var file struct {
		Tickets []json.RawMessage `json:"tickets"`
	}
	if err := json.Unmarshal(readFile(t, "testdata/jira-tickets.example.json"), &file); err != nil {
		t.Fatal(err)
	}
	for _, raw := range file.Tickets {
		var probe struct {
			TempID string `json:"tempId"`
		}
		if err := json.Unmarshal(raw, &probe); err != nil {
			t.Fatal(err)
		}
		if probe.TempID == tempID {
			if err := json.Unmarshal(raw, &tk); err != nil {
				t.Fatal(err)
			}
			return raw, tk
		}
	}
	t.Fatalf("ticket %s not in the example file", tempID)
	return nil, tk
}

func TestTickets_AC1_PastedTicketParses(t *testing.T) {
	tk := mustParse(t, common.TicketSourcePasted, readFile(t, "testdata/pasted-ticket.md"))
	if tk.Summary != "Real-time ES↔EN translation must survive agent barge-in" {
		t.Errorf("summary = %q", tk.Summary)
	}
	if tk.Why == "" || tk.What == "" {
		t.Errorf("why %q / what %q must be populated", tk.Why, tk.What)
	}
	if len(tk.AcceptanceCriteria) != 3 {
		t.Fatalf("acceptance criteria = %d, want 3", len(tk.AcceptanceCriteria))
	}
	wantKinds := []common.AcKind{common.AcKindHappy, common.AcKindHappy, common.AcKindNegative}
	for i, ac := range tk.AcceptanceCriteria {
		if ac.Kind != wantKinds[i] {
			t.Errorf("%s kind = %s, want %s", ac.ID, ac.Kind, wantKinds[i])
		}
		if !strings.HasPrefix(ac.Text, "Given") {
			t.Errorf("%s text = %q", ac.ID, ac.Text)
		}
	}
	if len(tk.NFRs) != 1 || tk.NFRs[0].ID != "NFR-1" {
		t.Errorf("nfrs = %+v", tk.NFRs)
	}
	if tk.Environment == nil || tk.Environment.Name != "staging" || !strings.Contains(tk.Environment.TestData, "translation-refund-es-en") {
		t.Errorf("environment = %+v", tk.Environment)
	}
	if !reflect.DeepEqual(tk.OutOfScope, []string{"PT-BR routing."}) {
		t.Errorf("outOfScope = %v", tk.OutOfScope)
	}
	if tk.ForgeMode == nil || *tk.ForgeMode != "feature" || !reflect.DeepEqual(tk.AreasProposed, []string{"translation", "sip-media"}) {
		t.Errorf("forgeMode %v areas %v", tk.ForgeMode, tk.AreasProposed)
	}
	if tk.TechnicalDetails != nil || tk.FeatureFlag != nil || tk.ReleaseNotes != nil || tk.UserInterface != nil ||
		tk.Logging != nil || tk.Metrics != nil || tk.DependenciesRisks != nil || tk.AnalyticsEvents != nil {
		t.Errorf("sections the markdown does not have must be absent: %+v", tk)
	}
	if tk.Source != common.TicketSourcePasted {
		t.Errorf("source = %s", tk.Source)
	}
}

func TestTickets_AC1_ContextSectionBecomesWhyWithWarnings(t *testing.T) {
	_, warnings, err := Parse(common.TicketSourcePasted, readFile(t, "testdata/pasted-ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]bool{}
	for _, w := range warnings {
		codes[w.Code] = true
	}
	if !codes["why_from_context"] || !codes["what_from_summary"] {
		t.Errorf("warnings = %+v", warnings)
	}
}

func TestTickets_AC1_AcKindHints(t *testing.T) {
	md := "# T — hints\n\n## Why\nw\n\n## What\nw\n\n## Acceptance Criteria\n" +
		"- [ ] AC-1: Given a, when b, then c.\n" +
		"- AC-2 [negative]: Given a, when b, then c.\n" +
		"- [ ] AC-3 (edge): Given a, when b, then c.\n" +
		"- [ ] AC-4 (flag off): Given a, when b, then c.\n" +
		"- [ ] AC-5 (flag on, proposed): Given a, when b, then c.\n" +
		"AC-6 (nfr): p95 < 800 ms.\n"
	tk := mustParse(t, common.TicketSourcePasted, []byte(md))
	want := []common.AcKind{common.AcKindHappy, common.AcKindNegative, common.AcKindEdge, common.AcKindFlagOff, common.AcKindFlagOn, common.AcKindNfr}
	for i, ac := range tk.AcceptanceCriteria {
		if ac.Kind != want[i] {
			t.Errorf("%s kind = %s, want %s", ac.ID, ac.Kind, want[i])
		}
	}
	if got := tk.AcceptanceCriteria[4].Tags; !reflect.DeepEqual(got, []string{"proposed"}) {
		t.Errorf("AC-5 tags = %v, want [proposed]", got)
	}
}

func TestTickets_AC1_ParseRefusesEmptyAndAcLessInput(t *testing.T) {
	for name, raw := range map[string]string{
		"empty":     "  \n",
		"no title":  "## Why\nx\n## Acceptance Criteria\n- AC-1: Given a, when b, then c.\n",
		"no ACs":    "# T — x\n## Why\nwords\n## What\nwords\n",
		"bad json":  `{"summary": 3}`,
		"two items": `{"tickets":[{"summary":"a"},{"summary":"b"}]}`,
	} {
		if _, _, err := Parse(common.TicketSourceApi, []byte(raw)); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if _, _, err := Parse("nope", []byte("# x")); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown source: %v", err)
	}
}

func TestTickets_AC2_JSONExampleRoundTrips(t *testing.T) {
	raw, want := exampleTicket(t, "PRD-01")
	want.Source = common.TicketSourceApi
	want = Normalize(want)

	got := mustParse(t, common.TicketSourceApi, raw)
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.MarshalIndent(got, "", " ")
		wj, _ := json.MarshalIndent(want, "", " ")
		t.Fatalf("parsed JSON differs from the normalized JSON\ngot:  %s\nwant: %s", gj, wj)
	}

	md := Render(got)
	again := mustParse(t, common.TicketSourceApi, []byte(md))
	if !reflect.DeepEqual(again, got) {
		gj, _ := json.MarshalIndent(again, "", " ")
		wj, _ := json.MarshalIndent(got, "", " ")
		t.Fatalf("Render output does not re-parse to an equal payload\nmarkdown:\n%s\nre-parsed: %s\noriginal:  %s", md, gj, wj)
	}
}

func TestTickets_AC2_EveryExampleAndFixtureRoundTrips(t *testing.T) {
	for _, id := range []string{"PRD-01", "PRD-03"} {
		raw, _ := exampleTicket(t, id)
		tk := mustParse(t, common.TicketSourceApi, raw)
		if again := mustParse(t, common.TicketSourceApi, []byte(Render(tk))); !reflect.DeepEqual(again, tk) {
			t.Errorf("%s does not round trip", id)
		}
	}
	files, _ := filepath.Glob(filepath.Join(gateDir, "*.md"))
	files = append(files, "testdata/pasted-ticket.md")
	for _, f := range files {
		tk := mustParse(t, common.TicketSourcePasted, readFile(t, f))
		if again := mustParse(t, common.TicketSourcePasted, []byte(Render(tk))); !reflect.DeepEqual(again, tk) {
			t.Errorf("%s does not round trip", filepath.Base(f))
		}
	}
}

func TestTickets_AC2_RenderKeepsEveryOptionalSection(t *testing.T) {
	raw, _ := exampleTicket(t, "PRD-01")
	md := Render(mustParse(t, common.TicketSourceApi, raw))
	for _, heading := range []string{
		"## Why", "## What", "## Out of Scope", "## Acceptance Criteria", "## Non-Functional Requirements", "## Technical Details",
		"## Feature Flag & Rollout", "## Release Notes", "## Logging", "## Metrics, Monitoring & SLO", "## Environment & Test Data",
		"## Dependencies, Risks & Links",
	} {
		if !strings.Contains(md, heading+"\n") {
			t.Errorf("rendered markdown lacks %q", heading)
		}
	}
	if strings.Contains(md, "## User Interface") {
		t.Error("PRD-01 has no user interface; Render must not write an empty section")
	}
}

func TestTickets_AC4_DeclinedAndProposedAreKeptAndNumbersNotReused(t *testing.T) {
	md := "# T-1 — tagged\n\n## Why\nwhy\n\n## What\nwhat\n\n## Acceptance Criteria\n" +
		"- [ ] AC-1: Given a, when b, then c.\n" +
		"- [ ] AC-2 (negative): Given a, when b, then c.\n" +
		"- [ ] AC-3 (declined): Given a, when b, then c.\n" +
		"- [ ] AC-4: Given a, when b, then c.\n" +
		"- [ ] AC-5 (edge, proposed): Given a, when b, then c.\n"
	tk := mustParse(t, common.TicketSourcePasted, []byte(md))
	if len(tk.AcceptanceCriteria) != 5 {
		t.Fatalf("kept %d criteria, want 5", len(tk.AcceptanceCriteria))
	}
	if !tk.AcceptanceCriteria[2].HasTag("declined") || !tk.AcceptanceCriteria[4].HasTag("proposed") {
		t.Errorf("tags lost: %+v", tk.AcceptanceCriteria)
	}
	if tk.AcceptanceCriteria[4].Kind != common.AcKindEdge {
		t.Errorf("AC-5 kind = %s, want edge", tk.AcceptanceCriteria[4].Kind)
	}
	if n := len(GatingACs(tk, GateOptions{})); n != 3 {
		t.Errorf("gating criteria = %d, want 3 (AC-1, AC-2, AC-4)", n)
	}

	patch := map[string]json.RawMessage{"acceptanceCriteria": json.RawMessage(`[
		{"id":"AC-1","text":"Given a, when b, then changed."},
		{"id":"AC-2"},
		{"id":"AC-4"},
		{"text":"Given x, when y, then z.","kind":"edge"}]`)}
	got, err := Apply(tk, patch)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, ac := range got.AcceptanceCriteria {
		ids = append(ids, ac.ID)
	}
	if !reflect.DeepEqual(ids, []string{"AC-1", "AC-2", "AC-3", "AC-4", "AC-5", "AC-6"}) {
		t.Fatalf("ids = %v, want AC-1..AC-6 with the new one as AC-6", ids)
	}
	if got.AcceptanceCriteria[0].Text != "Given a, when b, then changed." {
		t.Errorf("AC-1 not updated: %q", got.AcceptanceCriteria[0].Text)
	}
	if got.AcceptanceCriteria[1].Kind != common.AcKindNegative {
		t.Errorf("AC-2 lost its kind: %s", got.AcceptanceCriteria[1].Kind)
	}
	if !got.AcceptanceCriteria[2].HasTag("declined") || !got.AcceptanceCriteria[4].HasTag("proposed") {
		t.Errorf("declined/proposed criteria not kept: %+v", got.AcceptanceCriteria)
	}
	if got.AcceptanceCriteria[5].Number != 6 || got.AcceptanceCriteria[5].Kind != common.AcKindEdge {
		t.Errorf("new AC = %+v", got.AcceptanceCriteria[5])
	}
}

func TestTickets_AC4_NumbersOfRemovedCriteriaAreNotReused(t *testing.T) {
	tk := mustParse(t, common.TicketSourcePasted, readFile(t, "testdata/pasted-ticket.md"))
	removed, err := Apply(tk, map[string]json.RawMessage{"acceptanceCriteria": json.RawMessage(`[{"id":"AC-1"},{"id":"AC-2"}]`)})
	if err != nil {
		t.Fatal(err)
	}
	if len(removed.AcceptanceCriteria) != 2 {
		t.Fatalf("AC-3 was not removed: %+v", removed.AcceptanceCriteria)
	}
	added, err := Apply(tk, map[string]json.RawMessage{"acceptanceCriteria": json.RawMessage(`[{"id":"AC-1"},{"id":"AC-2"},{"id":"AC-3"},{"text":"Given a, when b, then c."}]`)})
	if err != nil {
		t.Fatal(err)
	}
	if last := added.AcceptanceCriteria[len(added.AcceptanceCriteria)-1]; last.ID != "AC-4" {
		t.Errorf("new AC id = %s, want AC-4", last.ID)
	}
}

func TestTickets_AC4_ApplyRefusesBadPatches(t *testing.T) {
	tk := mustParse(t, common.TicketSourcePasted, readFile(t, "testdata/pasted-ticket.md"))
	for name, patch := range map[string]string{
		"immutable key":   `{"key":"X-1"}`,
		"unknown field":   `{"colour":"red"}`,
		"duplicate id":    `{"acceptanceCriteria":[{"id":"AC-1","text":"a"},{"id":"AC-1","text":"b"}]}`,
		"bad id":          `{"acceptanceCriteria":[{"id":"AC-x","text":"a"}]}`,
		"not a list":      `{"acceptanceCriteria":"AC-1"}`,
		"new without txt": `{"acceptanceCriteria":[{"kind":"edge"}]}`,
	} {
		var p map[string]json.RawMessage
		if err := json.Unmarshal([]byte(patch), &p); err != nil {
			t.Fatal(err)
		}
		if _, err := Apply(tk, p); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestTickets_AC4_ApplyNullRemovesAnOptionalSection(t *testing.T) {
	raw, _ := exampleTicket(t, "PRD-01")
	tk := mustParse(t, common.TicketSourceApi, raw)
	got, err := Apply(tk, map[string]json.RawMessage{"featureFlag": json.RawMessage(`null`), "why": json.RawMessage(`"short"`)})
	if err != nil {
		t.Fatal(err)
	}
	if got.FeatureFlag != nil || got.Why != "short" || got.ReleaseNotes == nil {
		t.Errorf("featureFlag %v why %q releaseNotes %v", got.FeatureFlag, got.Why, got.ReleaseNotes)
	}
}

func TestTickets_AC5_ADFAndMarkdownFixturePairParseAlike(t *testing.T) {
	opts := Options{CustomFields: map[string]string{"forgeMode": "customfield_10100", "forgeRepo": "customfield_10101"}}
	fromADF, _, err := ParseWith(opts, common.TicketSourceJira, readFile(t, "testdata/hos-42.adf.json"))
	if err != nil {
		t.Fatal(err)
	}
	fromMD := mustParse(t, common.TicketSourceJira, readFile(t, "testdata/hos-42.md"))

	if fromADF.Key != "HOS-42" {
		t.Errorf("key = %q", fromADF.Key)
	}
	fromMD.TempID, fromADF.Key = "", ""
	if !reflect.DeepEqual(fromADF, fromMD) {
		aj, _ := json.MarshalIndent(fromADF, "", " ")
		mj, _ := json.MarshalIndent(fromMD, "", " ")
		t.Fatalf("ADF and markdown differ\nadf: %s\nmd:  %s", aj, mj)
	}
	var headings []string
	for _, ac := range fromADF.AcceptanceCriteria {
		headings = append(headings, ac.ID)
	}
	if !reflect.DeepEqual(headings, []string{"AC-1", "AC-2", "AC-3"}) {
		t.Errorf("AC lines recovered = %v", headings)
	}
}

func TestTickets_AC5_ADFConversion(t *testing.T) {
	doc := `{"type":"doc","version":1,"content":[
	 {"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Acceptance Criteria"}]},
	 {"type":"orderedList","attrs":{"order":3},"content":[
	   {"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"AC-1: Given "},{"type":"text","text":"x","marks":[{"type":"code"}]}]},
	     {"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"nested"}]}]}]}]}]},
	 {"type":"taskList","content":[{"type":"taskItem","attrs":{"state":"DONE"},"content":[{"type":"text","text":"done"}]},{"type":"taskItem","attrs":{"state":"TODO"},"content":[{"type":"text","text":"todo"}]}]},
	 {"type":"codeBlock","attrs":{"language":"go"},"content":[{"type":"text","text":"x := 1"}]},
	 {"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"quoted"}]}]},
	 {"type":"rule"},
	 {"type":"table","content":[
	   {"type":"tableRow","content":[{"type":"tableHeader","content":[{"type":"paragraph","content":[{"type":"text","text":"a"}]}]},{"type":"tableHeader","content":[{"type":"paragraph","content":[{"type":"text","text":"b"}]}]}]},
	   {"type":"tableRow","content":[{"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"1"}]}]},{"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"2","marks":[{"type":"link","attrs":{"href":"http://e"}}]}]}]}]}]},
	 {"type":"paragraph","content":[{"type":"text","text":"a"},{"type":"hardBreak"},{"type":"mention","attrs":{"text":"@bo"}},{"type":"inlineCard","attrs":{"url":"http://c"}}]}
	]}`
	got := descriptionToMarkdown(doc)
	for _, want := range []string{
		"## Acceptance Criteria", "3. AC-1: Given `x`", "  - nested", "- [x] done", "- [ ] todo",
		"```go\nx := 1\n```", "> quoted", "---", "| a | b |", "| --- | --- |", "| 1 | [2](http://e) |", "a\n@bohttp://c",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown lacks %q:\n%s", want, got)
		}
	}
}

func TestTickets_AC5_WikiMarkupAndRawIssue(t *testing.T) {
	wiki := "h2. Why\nBecause {{reasons}} matter, see [docs|http://d].\n\nh2. What\nBuild it.\n\nh2. Acceptance Criteria\n* AC-1: Given a, when b, then c.\n* AC-2 (negative): Given a, when b, then c.\n"
	issue, _ := json.Marshal(map[string]any{"key": "WIK-1", "summary": "From wiki", "description": wiki, "labels": []string{"x"}})
	tk := mustParse(t, common.TicketSourceJira, issue)
	if tk.Key != "WIK-1" || tk.Summary != "From wiki" || !reflect.DeepEqual(tk.Labels, []string{"x"}) {
		t.Errorf("issue fields: %+v", tk)
	}
	if tk.Why != "Because `reasons` matter, see [docs](http://d)." || tk.What != "Build it." {
		t.Errorf("why %q what %q", tk.Why, tk.What)
	}
	if len(tk.AcceptanceCriteria) != 2 || tk.AcceptanceCriteria[1].Kind != common.AcKindNegative {
		t.Errorf("criteria %+v", tk.AcceptanceCriteria)
	}

	restIssue := `{"key":"REST-9","fields":{"summary":"Rest","issuetype":{"name":"Bug"},"priority":{"name":"High"},"labels":["a"],
		"description":"## Why\nw\n\n## What\nx\n\n## Acceptance Criteria\n- AC-1: Given a, when b, then c."}}`
	tk = mustParse(t, common.TicketSourceJira, []byte(restIssue))
	if tk.IssueType != common.IssueTypeBug || tk.Priority != common.PriorityHigh || tk.Key != "REST-9" {
		t.Errorf("rest issue: %+v", tk)
	}
}

func TestTickets_AC5_AdfDescriptionAsString(t *testing.T) {
	desc := `{"type":"doc","version":1,"content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Acceptance Criteria"}]},{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"AC-1: Given a, when b, then c."}]}]}]}]}`
	issue, _ := json.Marshal(map[string]any{"key": "S-1", "summary": "String ADF", "description": desc})
	tk := mustParse(t, common.TicketSourceJira, issue)
	if len(tk.AcceptanceCriteria) != 1 {
		t.Errorf("criteria %+v", tk.AcceptanceCriteria)
	}
}

func TestTickets_AC6_GateFixtures(t *testing.T) {
	wantFail := map[string]string{
		"fail-01-why-too-short.md":       "why",
		"fail-02-no-what.md":             "what",
		"fail-03-one-ac.md":              "acceptanceCriteria",
		"fail-04-ac-not-gwt.md":          "acceptanceCriteria",
		"fail-05-unknown-environment.md": "environment",
		"fail-06-placeholder-text.md":    "what",
	}
	files, err := filepath.Glob(filepath.Join(gateDir, "*.md"))
	if err != nil || len(files) != 12 {
		t.Fatalf("gate fixtures = %d (%v), want 12", len(files), err)
	}
	for _, f := range files {
		name := filepath.Base(f)
		tk, _, err := Parse(common.TicketSourcePasted, readFile(t, f))
		if err != nil {
			if _, isFail := wantFail[name]; isFail && name == "fail-02-no-what.md" {
				t.Fatalf("%s: %v", name, err)
			}
			t.Fatalf("%s: %v", name, err)
		}
		rep := Structural(tk, GateOptions{})
		if field, isFail := wantFail[name]; isFail {
			if rep.Passed || len(rep.Missing) != 1 || rep.Missing[0].Field != field {
				t.Errorf("%s: passed=%v missing=%+v, want exactly one finding on %s", name, rep.Passed, rep.Missing, field)
			}
			if rep.Missing[0].Fix == "" {
				t.Errorf("%s: finding has no paste-ready fix", name)
			}
			continue
		}
		if !rep.Passed || rep.Score != 1 {
			t.Errorf("%s: passed=%v score=%v missing=%+v", name, rep.Passed, rep.Score, rep.Missing)
		}
	}
}

func TestTickets_AC6_StructuralKinds(t *testing.T) {
	base := mustParse(t, common.TicketSourcePasted, readFile(t, filepath.Join(gateDir, "pass-01-retry-count-default-in-settings.md")))
	cases := map[string]struct {
		mutate func(*common.Ticket)
		field  string
		kind   string
	}{
		"short why":       {func(t *common.Ticket) { t.Why = "three short words" }, "why", "malformed"},
		"long why":        {func(t *common.Ticket) { t.Why = strings.Repeat("word ", 151) }, "why", "malformed"},
		"absent why":      {func(t *common.Ticket) { t.Why = "" }, "why", "absent"},
		"placeholder why": {func(t *common.Ticket) { t.Why = "TBD" }, "why", "placeholder"},
		"absent what":     {func(t *common.Ticket) { t.What = "" }, "what", "absent"},
		"no ACs":          {func(t *common.Ticket) { t.AcceptanceCriteria = nil }, "acceptanceCriteria", "absent"},
		"release notes": {func(t *common.Ticket) {
			t.ReleaseNotes = &common.ReleaseNotes{Description: strings.Repeat("x", 281), Impacts: []string{"a", "b", "c", "d"}}
		}, "releaseNotes.title", "absent"},
		"flag without name": {func(t *common.Ticket) { t.FeatureFlag = &common.FeatureFlag{Owner: "me"} }, "featureFlag.name", "absent"},
	}
	for name, c := range cases {
		tk := base
		tk.AcceptanceCriteria = append([]common.AcceptanceCriterion(nil), base.AcceptanceCriteria...)
		c.mutate(&tk)
		rep := Structural(tk, GateOptions{})
		found := false
		for _, m := range rep.Missing {
			if m.Field == c.field && m.Kind == c.kind {
				found = true
			}
		}
		if rep.Passed || !found {
			t.Errorf("%s: want a %s finding on %s, got %+v", name, c.kind, c.field, rep.Missing)
		}
	}
	tk := base
	tk.Environment = &common.TicketEnvironment{Name: "moonbase"}
	if !Structural(tk, GateOptions{Environments: []string{"moonbase"}}).Passed {
		t.Error("a project environment from the template config must pass")
	}
	if StatusOf(Structural(base, GateOptions{})) != GatePass || StatusOf(common.CompletenessReport{}) != GateFail {
		t.Error("StatusOf")
	}
}

func TestTickets_AC3_WhyReportsWordCount(t *testing.T) {
	tk := mustParse(t, common.TicketSourcePasted, readFile(t, filepath.Join(gateDir, "pass-01-retry-count-default-in-settings.md")))
	tk.Why = "only three words"
	rep := Structural(tk, GateOptions{})
	want := common.MissingField{Field: "why", Kind: "malformed", Expected: "40–150 words", Found: "3 words"}
	if len(rep.Missing) != 1 || rep.Missing[0].Field != want.Field || rep.Missing[0].Kind != want.Kind ||
		rep.Missing[0].Expected != want.Expected || rep.Missing[0].Found != want.Found {
		t.Errorf("missing = %+v, want %+v", rep.Missing, want)
	}
}

func TestTickets_AC6_OptionalSectionsParse(t *testing.T) {
	md := `# X-1 — all sections
Issue Type: Task
Priority: low
Layer: full stack
Systems: forge-qa/api, forge-qa/worker
Labels: a, b

## Why
why
## What
what
## Acceptance Criteria
- [ ] AC-1: Given a, when b, then c.
(AI-expanded — proposed additional ACs, author to accept or decline; sources: x)
- [ ] AC-2 (edge, proposed): Given a, when b, then c.
## Technical Details
- Services / modules: pkg/a, pkg/b
- API contract: <METHOD /path · additive | breaking>
- Data / schema / migration: none
- Config keys / secrets (names only): KEY_A, KEY_B · Vendors / integrations: Redis
- Specific instructions for implementers or QA: do it · honestly
(AI-expanded — sources: code)
## Feature Flag & Rollout
- Flag name: F_X · Owner: team
- Default per environment: local-compose=on · preview=on · staging=off · prod=off
- Cleanup ticket: none
## Release Notes
- Title: T
- Description: D
- Impact 1: one
- Impact 2: two
- Audience: both · Visibility: silent
## User Interface
- Screens / routes: run-detail, /runs/:id
- Design link: https://d
- States to cover: empty, error
## Logging
- Events (name · level · when · fields):
  - ev.one · info · after save · a, b
- Required fields on every line: req_id, tenant_id
- Never log: tokens · Retention / destination: 30d
## Metrics, Monitoring & SLO
- Metrics (name · type · labels):
  - m_total · counter · a, b
- Dashboard / panel: dash · Alerts (name → condition → severity):
  - alert one
## Analytics / Statistics Events
- ev_a · when it fires · x, y · product
## Environment & Test Data
- Environment: preview
- Test data: synthetic
## Dependencies, Risks & Links
- Depends on: P-001, P-002
- Risks / rollback: risky
- Links: [Spec](docs/a.md), https://x/y
## Notes
free text
`
	tk := mustParse(t, common.TicketSourcePasted, []byte(md))
	if tk.IssueType != common.IssueTypeTask || tk.Priority != common.PriorityLow || tk.Layer != common.LayerFullStack {
		t.Errorf("header: %+v", tk)
	}
	if td := tk.TechnicalDetails; td == nil || !reflect.DeepEqual(td.Services, []string{"pkg/a", "pkg/b"}) || td.APIContract != "" ||
		td.DataMigration != "none" || !reflect.DeepEqual(td.ConfigKeys, []string{"KEY_A", "KEY_B"}) || !reflect.DeepEqual(td.Vendors, []string{"Redis"}) ||
		td.ImplementerNotes != "do it · honestly" {
		t.Errorf("technical: %+v", td)
	}
	if ff := tk.FeatureFlag; ff == nil || ff.Name != "F_X" || ff.Owner != "team" || ff.Defaults == nil || ff.Defaults.Prod != "off" || ff.Defaults.LocalCompose != "on" || ff.CleanupTicketTempID != nil {
		t.Errorf("flag: %+v", ff)
	}
	if rn := tk.ReleaseNotes; rn == nil || rn.Title != "T" || !reflect.DeepEqual(rn.Impacts, []string{"one", "two"}) || rn.Audience != common.ReleaseAudienceBoth || rn.Visibility != common.ReleaseVisibilitySilent {
		t.Errorf("release: %+v", rn)
	}
	if ui := tk.UserInterface; ui == nil || !reflect.DeepEqual(ui.Screens, []string{"run-detail"}) || !reflect.DeepEqual(ui.Routes, []string{"/runs/:id"}) || ui.DesignLink == nil {
		t.Errorf("ui: %+v", ui)
	}
	if lg := tk.Logging; lg == nil || len(lg.Events) != 1 || lg.Events[0].Name != "ev.one" || !reflect.DeepEqual(lg.Events[0].Fields, []string{"a", "b"}) ||
		!reflect.DeepEqual(lg.NeverLog, []string{"tokens"}) || lg.Retention != "30d" {
		t.Errorf("logging: %+v", lg)
	}
	if m := tk.Metrics; m == nil || len(m.Metrics) != 1 || m.Metrics[0].Type != "counter" || m.Dashboard != "dash" || !reflect.DeepEqual(m.Alerts, []string{"alert one"}) {
		t.Errorf("metrics: %+v", m)
	}
	if len(tk.AnalyticsEvents) != 1 || tk.AnalyticsEvents[0].Consumer != "product" {
		t.Errorf("analytics: %+v", tk.AnalyticsEvents)
	}
	if tk.Environment == nil || tk.Environment.Name != "preview" {
		t.Errorf("environment: %+v", tk.Environment)
	}
	if d := tk.DependenciesRisks; d == nil || !reflect.DeepEqual(d.DependsOn, []string{"P-001", "P-002"}) || d.Risks != "risky" {
		t.Errorf("deps: %+v", d)
	}
	if len(tk.Links) != 2 || tk.Links[0].URL != "docs/a.md" || tk.Links[1].URL != "https://x/y" {
		t.Errorf("links: %+v", tk.Links)
	}
	if tk.Notes != "free text" || len(tk.Systems) != 2 {
		t.Errorf("notes %q systems %+v", tk.Notes, tk.Systems)
	}
	if len(tk.AcceptanceCriteria) != 2 || !tk.AcceptanceCriteria[1].HasTag("proposed") {
		t.Errorf("criteria %+v", tk.AcceptanceCriteria)
	}
}

func TestTickets_AC6_ExpandedFieldsTableAndNotApplicable(t *testing.T) {
	md := `| Field | Value |
|---|---|
| Summary | Table ticket |
| Issue type | Bug |
| Forge Mode | bug *(AI-expanded — inferred from issue type)* |
| Components | api, worker |

## Why
why
## What
what
## Acceptance Criteria
- [ ] AC-1: Given a, when b, then c.
## User Interface
(AI-expanded — sources: no UI) Not applicable — backend only.
`
	tk := mustParse(t, common.TicketSourcePasted, []byte(md))
	if tk.Summary != "Table ticket" || tk.IssueType != common.IssueTypeBug || tk.ForgeMode == nil || *tk.ForgeMode != "bug" || len(tk.AreasProposed) != 2 {
		t.Errorf("table header: %+v", tk)
	}
	if tk.UserInterface != nil {
		t.Errorf("a not-applicable section must stay absent: %+v", tk.UserInterface)
	}
}

func TestTickets_AC6_ParseSourcesAndFencedHeadings(t *testing.T) {
	md := "# F-1 — fenced\n\n## Why\n```\n## What\nnot a heading\n```\n\n## What\nreal\n\n## Acceptance Criteria\n- AC-1: Given a, when b, then c.\n"
	tk := mustParse(t, common.TicketSourceFile, []byte(md))
	if !strings.Contains(tk.Why, "not a heading") || tk.What != "real" || tk.Source != common.TicketSourceFile {
		t.Errorf("why %q what %q source %s", tk.Why, tk.What, tk.Source)
	}
	wrapped := `{"tickets":[{"summary":"w","why":"a","what":"b","acceptanceCriteria":[{"id":"AC-2","kind":"edge","text":"Given a, when b, then c."}]}]}`
	tk = mustParse(t, common.TicketSourceFile, []byte(wrapped))
	if tk.Summary != "w" || tk.AcceptanceCriteria[0].Number != 2 || tk.IssueType != common.IssueTypeStory {
		t.Errorf("wrapped json: %+v", tk)
	}
}

func TestTickets_AC6_StoreMemory(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	tk := mustParse(t, common.TicketSourcePasted, readFile(t, "testdata/pasted-ticket.md"))
	a, err := s.Create(ctx, "p1", Record{Source: common.TicketSourcePasted, Payload: tk, GateStatus: GateFail})
	if err != nil || a.Ref != "LOCAL-1" {
		t.Fatalf("create: %+v %v", a, err)
	}
	b, _ := s.Create(ctx, "p1", Record{Source: common.TicketSourcePasted, Payload: tk})
	other, _ := s.Create(ctx, "p2", Record{Source: common.TicketSourceApi, Payload: tk})
	if b.Ref != "LOCAL-2" || other.Ref != "LOCAL-1" {
		t.Errorf("refs per project: %s %s %s", a.Ref, b.Ref, other.Ref)
	}
	if _, err := s.Create(ctx, "p1", Record{JiraKey: "FQA-1", Payload: tk}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, "p1", Record{JiraKey: "FQA-1", Payload: tk}); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("duplicate key: %v", err)
	}
	if _, err := s.Get(ctx, "p1", "NOPE-1"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("get unknown: %v", err)
	}
	if _, err := s.Get(ctx, "p2", "LOCAL-2"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("projects must not see each other: %v", err)
	}

	stale := a.UpdatedAt.Add(-1)
	if _, err := s.Update(ctx, "p1", "LOCAL-1", &stale, func(r *Record) error { return nil }); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("stale if-match: %v", err)
	}
	up, err := s.Update(ctx, "p1", "LOCAL-1", &a.UpdatedAt, func(r *Record) error { r.GateStatus = GatePass; return nil })
	if err != nil || up.GateStatus != GatePass || !up.UpdatedAt.After(a.UpdatedAt) {
		t.Errorf("update: %+v %v", up, err)
	}
	if ts, ok := ParseETag(up.ETag()); !ok || !ts.Equal(up.UpdatedAt) {
		t.Errorf("etag round trip: %v %v", ts, ok)
	}
	if _, err := s.Update(ctx, "p1", "LOCAL-2", nil, func(r *Record) error { r.JiraKey = "FQA-1"; return nil }); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("linking to a key in use: %v", err)
	}
	linked, err := s.Update(ctx, "p1", "LOCAL-2", nil, func(r *Record) error { r.JiraKey = "FQA-9"; return nil })
	if err != nil || linked.Ref != "LOCAL-2" {
		t.Fatal(err)
	}
	if got, err := s.Get(ctx, "p1", "FQA-9"); err != nil || got.Ref != "LOCAL-2" {
		t.Errorf("a linked ticket is found by its key: %+v %v", got, err)
	}

	page, next, _ := s.List(ctx, "p1", ListFilter{Limit: 2})
	if len(page) != 2 || next == "" {
		t.Fatalf("page 1: %d next=%q", len(page), next)
	}
	page2, next2, _ := s.List(ctx, "p1", ListFilter{Limit: 2, Cursor: next})
	if len(page2) != 1 || next2 != "" {
		t.Errorf("page 2: %d next=%q", len(page2), next2)
	}
	if fails, _, _ := s.List(ctx, "p1", ListFilter{GateStatus: GateFail}); len(fails) != 0 {
		t.Errorf("gate filter: %d", len(fails))
	}
	if apis, _, _ := s.List(ctx, "p2", ListFilter{Source: common.TicketSourceApi}); len(apis) != 1 {
		t.Errorf("source filter: %d", len(apis))
	}

	s.SeedRun("p1", "LOCAL-2", RunInfo{ID: "r1"})
	s.SeedStage("p1", "FQA-9", StageOutput{RunID: "r1", Stage: common.StageS01, Output: json.RawMessage(`{}`)})
	s.SeedSteps("p1", "LOCAL-2", StepsInfo{ID: "s1", Revision: 1})
	s.SeedSteps("p1", "FQA-9", StepsInfo{ID: "s2", Revision: 2})
	if runs, _ := s.Runs(ctx, "p1", linked); len(runs) != 1 {
		t.Errorf("runs: %v", runs)
	}
	if st, _ := s.LatestStage(ctx, "p1", linked, common.StageS01); st == nil || st.RunID != "r1" {
		t.Errorf("stage: %+v", st)
	}
	if st, _ := s.LatestStage(ctx, "p1", linked, common.StageS02); st != nil {
		t.Errorf("S02 has no output: %+v", st)
	}
	if st, _ := s.LatestSteps(ctx, "p1", linked); st == nil || st.Revision != 2 {
		t.Errorf("steps: %+v", st)
	}
}
