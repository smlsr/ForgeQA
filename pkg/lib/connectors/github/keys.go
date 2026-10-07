package github

import (
	"regexp"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

var ticketKey = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-[0-9]{1,7}\b`)

// ExtractTicketKeys returns the distinct tracker keys (FQA-123) found in texts,
// in order of first appearance. Pass the branch name, the pull request title and
// its description.
func ExtractTicketKeys(texts ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range texts {
		for _, k := range ticketKey.FindAllString(t, -1) {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

// PRTicketKeys extracts the keys from the head branch and the title of pr.
func PRTicketKeys(pr common.PullRequest) []string { return ExtractTicketKeys(pr.Head, pr.Title) }
