package bitbucket

import (
	"reflect"
	"strings"
	"testing"
)

func lines(s string) []string { return splitLines(s) }

func TestBitbucket_AC5_MatchLinesFollowsTheLongestCommonSubsequence(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want []int
	}{
		{"identical", "x\ny\nz\n", "x\ny\nz\n", []int{0, 1, 2}},
		{"inserted in the middle of a", "x\nNEW\ny\n", "x\ny\n", []int{0, -1, 1}},
		{"removed in b", "x\ny\n", "x\nOLD\ny\n", []int{0, 2}},
		{"moved block counts as new", "a\nb\nc\n", "c\na\nb\n", []int{1, 2, -1}},
		{"repeated lines keep order", "a\na\nb\n", "a\nb\na\n", []int{0, -1, 1}},
		{"nothing in common", "p\nq\n", "r\ns\n", []int{-1, -1}},
		{"empty a", "", "r\n", nil},
		{"empty b", "p\n", "", []int{-1}},
	}
	for _, c := range cases {
		got := matchLines(lines(c.a), lines(c.b))
		if len(got) == 0 && len(c.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: matchLines = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestBitbucket_AC5_MatchLinesGivesUpOnHugeDiffsInsteadOfBlowingUp(t *testing.T) {
	a := make([]string, 5000)
	b := make([]string, 5000)
	for i := range a {
		a[i] = "a" + strings.Repeat("x", i%7) + string(rune('A'+i%26)) + string(rune('a'+i/26%26))
		b[i] = "b" + a[i]
	}
	a[0], b[0] = "head", "head"
	a[len(a)-1], b[len(b)-1] = "tail", "tail"
	got := matchLines(a, b)
	if got[0] != 0 || got[len(a)-1] != len(b)-1 {
		t.Errorf("the common head and tail must still match: %d %d", got[0], got[len(a)-1])
	}
	for i := 1; i < len(a)-1; i++ {
		if got[i] != -1 {
			t.Fatalf("line %d matched past the cell limit", i)
		}
	}
}

func TestBitbucket_AC5_BlameLinesEdgeCases(t *testing.T) {
	if got := blameLines(nil); got != nil {
		t.Errorf("no versions = %v", got)
	}
	empty := blameLines([]fileVersion{{commit: "c1", author: "A"}})
	if len(empty) != 0 {
		t.Errorf("an empty file has no blame lines, got %v", empty)
	}
	newest := fileVersion{commit: "c2", author: "B", lines: lines("keep\nadded\n")}
	oldest := fileVersion{commit: "c1", author: "A", lines: lines("keep\n")}
	got := blameLines([]fileVersion{newest, oldest})
	if got[0].Commit != "c1" || got[1].Commit != "c2" || got[1].Line != 2 {
		t.Errorf("blame = %+v", got)
	}
}

func TestBitbucket_AC5_MarkerRoundTrip(t *testing.T) {
	text := "body\n\n" + markerTag("qa:verdict")
	if got := markerOf(text); got != "qa:verdict" {
		t.Errorf("markerOf = %q", got)
	}
	for _, none := range []string{"", "plain", "<!-- forge-qa-marker: broken", "<!-- other: x -->"} {
		if got := markerOf(none); got != "" {
			t.Errorf("markerOf(%q) = %q, want none", none, got)
		}
	}
}

func TestBitbucket_AC5_CommandsNeedTheWholePrefixWord(t *testing.T) {
	for in, want := range map[string]string{"/forge-qa": "", "/forge-qa rerun": "rerun", "\n/forge-qa  a b ": "a b", "/forge-qa\nrerun": "rerun"} {
		if got, ok := commandOf(in); !ok || got != want {
			t.Errorf("commandOf(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "forge-qa", "/forge-qax", "please /forge-qa"} {
		if _, ok := commandOf(in); ok {
			t.Errorf("commandOf(%q) accepted", in)
		}
	}
}

func TestBitbucket_AC5_NameOnlyDropsTheEmail(t *testing.T) {
	for in, want := range map[string]string{"Ann Author <ann>": "Ann Author", "Plain Name": "Plain Name", "": ""} {
		if got := nameOnly(in); got != want {
			t.Errorf("nameOnly(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBitbucket_AC5_TruncateKeepsRunesWhole(t *testing.T) {
	if got := truncate(strings.Repeat("é", 200), 255); len(got) > 255 || strings.ContainsRune(got, '\uFFFD') {
		t.Errorf("truncate = %d bytes %q", len(got), got)
	}
	if got := truncate("short", 255); got != "short" {
		t.Errorf("truncate(short) = %q", got)
	}
}
