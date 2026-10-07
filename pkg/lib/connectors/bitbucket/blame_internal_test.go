package bitbucket

import (
	"reflect"
	"testing"
)

func TestBitbucket_AC5_BlameOwnersFollowLinesThroughHistory(t *testing.T) {
	cases := []struct {
		name string
		revs [][]string
		want []int
	}{
		{"one revision owns everything", [][]string{{"a", "b"}}, []int{0, 0}},
		{"added line belongs to the newer revision", [][]string{{"a", "b", "c"}, {"a", "c"}}, []int{1, 0, 1}},
		{"lines before the first revision belong to the oldest", [][]string{{"a", "b"}, {"a", "b"}, {"a"}}, []int{2, 1}},
		{"a changed line is owned by the revision that changed it", [][]string{{"a", "X", "c"}, {"a", "b", "c"}}, []int{1, 0, 1}},
		{"a line deleted and re-added", [][]string{{"a", "b"}, {"a"}, {"a", "b"}}, []int{2, 0}},
		{"empty newest file", [][]string{{}, {"a"}}, []int{}},
		{"no revisions", nil, nil},
	}
	for _, c := range cases {
		got := blameOwners(c.revs)
		if len(got) == 0 && len(c.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: blameOwners = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestBitbucket_AC5_MatchLinesPairsTheCommonSubsequence(t *testing.T) {
	got := matchLines([]string{"a", "x", "b", "c"}, []string{"a", "b", "y", "c"})
	if want := []int{0, -1, 1, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("matchLines = %v, want %v", got, want)
	}
}

func TestBitbucket_AC5_SplitLines(t *testing.T) {
	for in, want := range map[string]int{"": 0, "a": 1, "a\n": 1, "a\nb": 2, "a\n\n": 2} {
		if got := len(splitLines(in)); got != want {
			t.Errorf("splitLines(%q) has %d lines, want %d", in, got, want)
		}
	}
}
