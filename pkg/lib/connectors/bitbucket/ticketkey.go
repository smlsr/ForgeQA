package bitbucket

import (
	"regexp"
	"strings"
)

var jiraKeyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,9}$`)

// ExtractTicketKey returns the first Jira key of project jiraKey found in texts
// (branch, title, description, in that order), upper-cased, or "". The key must
// start at a word edge and be followed by a dash and digits, so "XHOS-7" and
// "HOS-" give nothing. Keys of other projects are ignored; an empty or invalid
// jiraKey disables extraction.
func ExtractTicketKey(jiraKey string, texts ...string) string {
	if !jiraKeyRe.MatchString(jiraKey) {
		return ""
	}
	re := regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])(` + regexp.QuoteMeta(jiraKey) + `-[0-9]+)`)
	for _, t := range texts {
		if m := re.FindStringSubmatch(t); m != nil {
			return strings.ToUpper(m[1])
		}
	}
	return ""
}
