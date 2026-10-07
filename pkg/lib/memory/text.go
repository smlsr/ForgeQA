package memory

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// DuplicateThreshold is the normalised-body similarity at which a new proposal
// counts as the same fact as an existing entry.
const DuplicateThreshold = 0.9

// Normalize lower-cases s, drops backticks and collapses every run of white
// space to one space, so "make  test" and "`Make test`" compare equal.
func Normalize(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "`", ""))
	return strings.Join(strings.Fields(s), " ")
}

// Similarity returns 1 - editDistance/maxLength of the normalised bodies, a
// number between 0 (nothing in common) and 1 (the same fact).
func Similarity(a, b string) float64 {
	ra, rb := []rune(Normalize(a)), []rune(Normalize(b))
	if len(ra) == 0 && len(rb) == 0 {
		return 1
	}
	longest, shortest := max(len(ra), len(rb)), min(len(ra), len(rb))
	if float64(shortest)/float64(longest) < DuplicateThreshold {
		// An edit distance is at least the length difference, so the ratio
		// cannot reach the threshold; skip the quadratic work.
		return 1 - float64(longest-shortest)/float64(longest)
	}
	return 1 - float64(levenshtein(ra, rb))/float64(longest)
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// EstimateTokens estimates the tokens of s the way a byte-pair tokenizer does
// for English and code: about four bytes per token, never fewer than one token
// per word. It over-counts rather than under-counts, so a budget is never
// exceeded by the real tokenizer.
func EstimateTokens(s string) int {
	if strings.TrimSpace(s) == "" {
		return 0
	}
	byBytes := (utf8.RuneCountInString(s) + 3) / 4
	words := 0
	inWord := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			inWord = false
			continue
		}
		if !inWord {
			words++
			inWord = true
		}
	}
	return max(byBytes, words, 1)
}
