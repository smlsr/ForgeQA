package s02judge_test

import (
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s02judge"
)

var zeroTime time.Time

func item(u, o, b, c, m int) common.AcAssessmentItem {
	return common.AcAssessmentItem{Scores: common.AcScores{Unambiguous: u, Observable: o, Bounded: b, Coverage: c, Measurable: m}}
}

func TestS02Judge_AC5_scoringRule(t *testing.T) {
	th := s02judge.Thresholds{Min: 3, Mean: 3.8}
	cases := []struct {
		name  string
		items []common.AcAssessmentItem
		want  bool
	}{
		{"all fours", []common.AcAssessmentItem{item(4, 4, 4, 4, 4)}, true},
		{"exactly the marks", []common.AcAssessmentItem{item(3, 4, 4, 4, 4), item(4, 4, 4, 4, 4)}, true},
		{"one dimension under min", []common.AcAssessmentItem{item(5, 5, 5, 5, 2), item(5, 5, 5, 5, 5)}, false},
		{"mean under the mark", []common.AcAssessmentItem{item(3, 3, 3, 3, 3), item(4, 4, 3, 3, 3)}, false},
		{"mean exactly 3.8", []common.AcAssessmentItem{item(3, 3, 4, 4, 5)}, true},
		{"empty set", nil, false},
	}
	for _, c := range cases {
		if got := s02judge.Passes(c.items, th); got != c.want {
			t.Errorf("%s: Passes = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestS02Judge_AC5_thresholdsDefaultWhenUnset(t *testing.T) {
	if s02judge.DefaultMin != 3 || s02judge.DefaultMean != 3.8 {
		t.Errorf("defaults = %v %v, want 3 and 3.8", s02judge.DefaultMin, s02judge.DefaultMean)
	}
}

func TestS02Judge_AC5_acRegexAcceptsTheWrittenShapesOnly(t *testing.T) {
	ok := []string{
		"AC-1: Given a, when b, then c.",
		"AC-12 (proposed): Given a, when b, then c",
		"ac-3. given a, when b, then c",
		"AC-4 Given a, when b, then c",
	}
	bad := []string{"Given a, when b, then c", "AC-1: It works", "AC-2: Given a, then c", "AC-x: Given a, when b, then c"}
	for _, s := range ok {
		if !s02judge.DefaultACRegex.MatchString(s) {
			t.Errorf("%q should match", s)
		}
	}
	for _, s := range bad {
		if s02judge.DefaultACRegex.MatchString(s) {
			t.Errorf("%q should not match", s)
		}
	}
}
