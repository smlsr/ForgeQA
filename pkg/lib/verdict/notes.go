package verdict

import (
	"fmt"
	"strings"
)

// WordCount counts the whitespace-separated words of s.
func WordCount(s string) int { return len(strings.Fields(s)) }

// ValidateNote checks an analyst note: not empty, at most 60 words, and it
// names at least one of the artifacts in labels (a base name or a full key).
func ValidateNote(note string, labels []string) error {
	n := strings.TrimSpace(note)
	if n == "" {
		return fmt.Errorf("verdict: note is empty")
	}
	if w := WordCount(n); w > maxNoteWords {
		return fmt.Errorf("verdict: note has %d words, the limit is %d", w, maxNoteWords)
	}
	for _, l := range labels {
		if l != "" && strings.Contains(n, l) {
			return nil
		}
	}
	return fmt.Errorf("verdict: note cites no artifact of %d known", len(labels))
}

// clip shortens s to at most n words.
func clip(s string, n int) string {
	w := strings.Fields(s)
	if len(w) <= n {
		return strings.Join(w, " ")
	}
	return strings.Join(w[:n], " ")
}

// labelsOf returns the base names of keys, in order, without repeats.
func labelsOf(keys ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, ks := range keys {
		for _, k := range ks {
			l := label(k)
			if l != "" && l != "." && !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
		}
	}
	return out
}

// fallbackNote writes the deterministic note of a criterion. It returns ""
// when there is no artifact to cite.
func fallbackNote(acID, status string, reasons []string, labels []string) string {
	if len(labels) == 0 {
		return ""
	}
	body := status
	if len(reasons) > 0 {
		body = status + ": " + reasons[0]
	}
	return clip(fmt.Sprintf("%s %s. See %s.", acID, clip(body, 40), labels[0]), maxNoteWords)
}

// noteFor picks the note of a criterion: the first analyst note of a failing
// test that passes ValidateNote, else the deterministic one. Rejected analyst
// notes are returned in issues.
func noteFor(ev acEval, run []string) (note string, issues []string) {
	labels := labelsOf(ev.result.EvidenceKeys, run)
	for _, t := range ev.failing {
		if t.Note == "" {
			continue
		}
		if err := ValidateNote(t.Note, labels); err != nil {
			issues = append(issues, fmt.Sprintf("%s %s: %v", ev.result.ACID, t.ID, err))
			continue
		}
		return strings.TrimSpace(t.Note), issues
	}
	return fallbackNote(ev.result.ACID, string(ev.result.Status), ev.result.Reasons, labels), issues
}
