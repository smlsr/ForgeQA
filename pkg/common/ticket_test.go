package common

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestAcceptanceCriterion_AC4_declinedTag(t *testing.T) {
	line := "AC-7 (declined): Given x, when y, then z"
	ac, err := ParseAcceptanceCriterion(line)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ac.Tags, []string{"declined"}) || !ac.HasTag("declined") || !ac.HasTag("DECLINED") {
		t.Fatalf("Tags = %v, want [declined]", ac.Tags)
	}
	if ac.Number != 7 || ac.ID != "AC-7" {
		t.Fatalf("Number/ID = %d/%s, want 7/AC-7", ac.Number, ac.ID)
	}
	if ac.Text != "Given x, when y, then z" {
		t.Fatalf("Text = %q, want the Given/When/Then body verbatim", ac.Text)
	}
	if ac.Raw != line {
		t.Fatalf("Raw = %q, want the source line verbatim", ac.Raw)
	}
	if ac.Kind != AcKindHappy {
		t.Fatalf("Kind = %q, want the happy default", ac.Kind)
	}
}

func TestAcceptanceCriterion_AC4_variants(t *testing.T) {
	cases := []struct {
		name, line string
		number     int
		kind       AcKind
		tags       []string
		text       string
	}{
		{"plain colon", "AC-1: Given a, when b, then c", 1, AcKindHappy, nil, "Given a, when b, then c"},
		{"dot separator", "AC-12. Given a, when b, then c", 12, AcKindHappy, nil, "Given a, when b, then c"},
		{"no separator", "AC-3 Given a, when b, then c", 3, AcKindHappy, nil, "Given a, when b, then c"},
		{"proposed", "AC-9 (proposed): Given a, when b, then c", 9, AcKindHappy, []string{"proposed"}, "Given a, when b, then c"},
		{"two tag groups", "AC-4 (proposed) (declined): Given a, when b, then c", 4, AcKindHappy, []string{"proposed", "declined"}, "Given a, when b, then c"},
		{"comma tags and case", "AC-5 (Proposed, DECLINED): Given a, when b, then c", 5, AcKindHappy, []string{"proposed", "declined"}, "Given a, when b, then c"},
		{"kind annotation", "AC-2 [negative]: Given a, when b, then c", 2, AcKindNegative, nil, "Given a, when b, then c"},
		{"tag then kind", "AC-6 (proposed) [nfr]: Given a, when b, then c", 6, AcKindNfr, []string{"proposed"}, "Given a, when b, then c"},
		{"lower case prefix", "ac-8: Given a, when b, then c", 8, AcKindHappy, nil, "Given a, when b, then c"},
		{"text keeps inner colon and parens", "AC-10: Given (a: b), when c, then d (e)", 10, AcKindHappy, nil, "Given (a: b), when c, then d (e)"},
		{"leading space and CR", "  AC-11: Given a, when b, then c\r", 11, AcKindHappy, nil, "Given a, when b, then c"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ac, err := ParseAcceptanceCriterion(c.line)
			if err != nil {
				t.Fatal(err)
			}
			if ac.Number != c.number || ac.Kind != c.kind || ac.Text != c.text || !reflect.DeepEqual(ac.Tags, c.tags) {
				t.Fatalf("got %+v", ac)
			}
		})
	}
}

func TestAcceptanceCriterion_AC4_rejectsNonCriteria(t *testing.T) {
	for _, line := range []string{"", "Given x, when y, then z", "AC-: Given", "AC-x: Given", "AC-1x: Given a", "NFR-1: p95 < 300 ms", "AC-1:", "AC-0: Given a, when b, then c"} {
		if ac, err := ParseAcceptanceCriterion(line); err == nil {
			t.Errorf("ParseAcceptanceCriterion(%q) = %+v, want an error", line, ac)
		}
	}
}

func TestAcceptanceCriterion_AC4_parseManyKeepsOrderAndSkipsProse(t *testing.T) {
	text := "Acceptance criteria\r\nAC-1: Given a, when b, then c\r\n\r\nsome prose\r\nAC-3 (declined): Given d, when e, then f\r\nAC-2 (proposed): Given g, when h, then i\r\n"
	got := ParseAcceptanceCriteria(text)
	ids := make([]string, len(got))
	for i, ac := range got {
		ids[i] = ac.ID
	}
	if !reflect.DeepEqual(ids, []string{"AC-1", "AC-3", "AC-2"}) {
		t.Fatalf("ids = %v; order must be preserved and numbers never renumbered", ids)
	}
}

func TestAcceptanceCriterion_AC4_jsonFillsNumberFromID(t *testing.T) {
	var ac AcceptanceCriterion
	if err := json.Unmarshal([]byte(`{"id":"AC-14","kind":"edge","text":"Given a, when b, then c"}`), &ac); err != nil {
		t.Fatal(err)
	}
	if ac.Number != 14 || ac.Kind != AcKindEdge {
		t.Fatalf("got %+v", ac)
	}
	if err := json.Unmarshal([]byte(`{"id":"AC-1","kind":"sometimes","text":"t"}`), &ac); err == nil {
		t.Fatal("an undeclared kind must fail to decode")
	}
}

func TestTicket_roundTripKeepsOptionalSectionsAbsent(t *testing.T) {
	in := `{"summary":"s","issueType":"Story","why":"w","what":"x","acceptanceCriteria":[{"id":"AC-1","number":1,"kind":"happy","text":"t"}]}`
	var tk Ticket
	if err := json.Unmarshal([]byte(in), &tk); err != nil {
		t.Fatal(err)
	}
	if tk.TechnicalDetails != nil || tk.ReleaseNotes != nil || tk.Environment != nil {
		t.Fatalf("optional blocks should stay nil: %+v", tk)
	}
	out, err := json.Marshal(tk)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := canonical(t, out), canonical(t, []byte(in)); string(got) != string(want) {
		t.Fatalf("round trip differs\n got: %s\nwant: %s", got, want)
	}
}
