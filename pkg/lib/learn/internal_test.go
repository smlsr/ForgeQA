package learn

import (
	"context"
	"strings"
	"testing"
)

func TestLearn_AC5_failureSignatureKeepsHostsAndDropsNoise(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Connection refused 127.0.0.1:6379", "connection refused 127.0.0.1:6379"},
		{"\n  dial tcp 10.0.0.5:5432: i/o timeout after 30s\nstack", "dial tcp 10.0.0.5:5432: i/o timeout after <duration>"},
		{"request 3f2504e0-4f89-11d3-9a0c-0305e82c3301 failed", "request <id> failed"},
		{"at 2026-10-07T10:00:00Z pid 1234567 died", "at <time> pid <n> died"},
		{"read 0xdeadbeef failed in 12ms", "read <hex> failed in <duration>"},
		{"   ", ""},
	} {
		if got := failureSignature(tc.in); got != tc.want {
			t.Errorf("failureSignature(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := failureSignature(strings.Repeat("z", 500)); len(got) != 160 {
		t.Errorf("long signature has %d bytes, want 160", len(got))
	}
}

func TestLearn_AC5_clustersChainAboveTheThresholdOnly(t *testing.T) {
	sim := [][]float64{
		{1, 0.9, 0.1, 0.1},
		{0.9, 1, 0.9, 0.1},
		{0.1, 0.9, 1, 0.1},
		{0.1, 0.1, 0.1, 1},
	}
	got := clusters(sim, 0.85)
	if len(got) != 2 || len(got[0]) != 3 || got[0][0] != 0 || got[0][2] != 2 || len(got[1]) != 1 || got[1][0] != 3 {
		t.Fatalf("clusters = %v, want [[0 1 2] [3]]", got)
	}
	if m := medoid(sim, got[0]); m != 1 {
		t.Errorf("medoid = %d, want the middle member 1", m)
	}
}

func TestLearn_AC5_mergeEvidenceAdoptsRunIDsAndSkipsDuplicates(t *testing.T) {
	have := []Evidence{{CaseID: "c1", Excerpt: "a"}, {RunID: "r1", CaseID: "c2", Excerpt: "b"}}
	got, changed := mergeEvidence(have, []Evidence{{RunID: "r9", CaseID: "c1", Excerpt: "a"}, {RunID: "r1", CaseID: "c2", Excerpt: "b"}})
	if !changed || len(got) != 2 || got[0].RunID != "r1" && got[1].RunID != "r9" {
		t.Fatalf("merge = %+v changed=%v", got, changed)
	}
	if _, changed := mergeEvidence(got, []Evidence{{RunID: "r9", CaseID: "c1"}}); changed {
		t.Errorf("merging a known entry reported a change")
	}
	if got, changed := mergeEvidence(nil, []Evidence{{RunID: "r3", CaseID: "c3", Excerpt: "x"}}); !changed || len(got) != 1 {
		t.Errorf("merge into empty = %+v %v", got, changed)
	}
}

func TestLearn_AC5_rowConversionKeepsEveryField(t *testing.T) {
	p := Proposal{ID: "id", ProjectID: "p", Kind: KindPattern, Status: StatusChangesRequested, Reviewer: "m", ReviewComment: "c",
		Evidence: nil, Draft: Draft{Signature: "s", TemplatePatch: &TemplatePatch{SkillKey: "k", Path: "p", Content: "x"}}}
	row, err := toRow(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(row.Evidence) != "[]" || row.Reviewer == nil || *row.Reviewer != "m" || row.ReviewComment == nil {
		t.Fatalf("row = %+v", row)
	}
	back, err := fromRow(row)
	if err != nil || back.Draft.TemplatePatch == nil || back.Draft.TemplatePatch.Content != "x" || back.Kind != KindPattern || back.Reviewer != "m" {
		t.Fatalf("back = %+v, %v", back, err)
	}
	bare, _ := toRow(Proposal{ID: "i", ProjectID: "p", Kind: KindGap, Status: StatusProposed})
	if bare.Reviewer != nil || bare.ReviewComment != nil {
		t.Errorf("empty reviewer must stay NULL: %+v", bare)
	}
}

func TestLearn_AC5_familyKeyIgnoresVersionTokens(t *testing.T) {
	e := &Engine{deps: Deps{Source: catalogOf("custom-verifier")}}
	for _, tc := range []struct {
		names []string
		want  string
	}{
		{[]string{"sip-header-diff", "sip-header-diff-v2", "sip-header-diff-3"}, "sip-header-diff"},
		{[]string{"sip-header-diff-v2", "sip-header-diff-v3"}, "sip-header-diff"},
		{[]string{"queue-count", "stream-replay"}, "queue-count"},
		{[]string{"custom-verifier-a", "custom-verifier-b"}, "custom-verifier-learned"},
	} {
		got, err := e.familyKey(context.Background(), tc.names)
		if err != nil || got != tc.want {
			t.Errorf("familyKey(%v) = %q, %v; want %q", tc.names, got, err, tc.want)
		}
	}
}
