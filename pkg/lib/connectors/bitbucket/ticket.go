package bitbucket

import (
	"regexp"
	"strings"
)

// ExtractTicketKey returns the first Jira key of project jiraKey found in the
// branch, the title or the description, in that order, upper-cased. A key sits
// between non-alphanumeric characters, so "XHOS-7" and "HOS-7a" do not count and
// "HOS-70" is HOS-70. An empty jiraKey disables extraction.
func ExtractTicketKey(jiraKey string, texts ...string) string {
	jiraKey = strings.TrimSpace(jiraKey)
	if jiraKey == "" {
		return ""
	}
	re, err := regexp.Compile(`(?i)(?:^|[^A-Za-z0-9])(` + regexp.QuoteMeta(jiraKey) + `-[0-9]+)(?:$|[^A-Za-z0-9])`)
	if err != nil {
		return ""
	}
	for _, t := range texts {
		if m := re.FindStringSubmatch(t); m != nil {
			return strings.ToUpper(m[1])
		}
	}
	return ""
}
