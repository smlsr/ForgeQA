package gitlab

import "regexp"

// keyPattern is a tracker issue key: an upper-case project key of two or more
// characters, a dash and a number, not glued to other letters or digits.
var keyPattern = regexp.MustCompile(`(?:^|[^A-Za-z0-9])([A-Z][A-Z0-9_]+-[0-9]+)(?:[^A-Za-z0-9]|$)`)

// ExtractTicketKey returns the first issue key found in texts, trying them in
// order. Callers pass the branch name first, then the title, then the
// description, so the branch wins. It returns "" when none carries a key.
func ExtractTicketKey(texts ...string) string {
	for _, t := range texts {
		if m := keyPattern.FindStringSubmatch(t); m != nil {
			return m[1]
		}
	}
	return ""
}
