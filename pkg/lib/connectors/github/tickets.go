package github

import (
	"context"
	"regexp"
)

var anyKey = regexp.MustCompile(`[A-Z][A-Z0-9]+-[0-9]+`)

// ExtractTicketKeys returns the tracker issue keys (FQA-12) found in texts, in
// order of first appearance and without duplicates. A key must stand alone: a
// letter or digit on either side disqualifies the match, so "xFQA-1" and "FQA-12a"
// are not keys, while "feature/FQA-12-fix" and "FQA-12_retry" are. With a
// non-empty project only keys of that project are returned.
func ExtractTicketKeys(project string, texts ...string) []string {
	re := anyKey
	if project != "" {
		re = regexp.MustCompile(regexp.QuoteMeta(project) + `-[0-9]+`)
	}
	seen := map[string]bool{}
	var keys []string
	for _, t := range texts {
		for _, loc := range re.FindAllStringIndex(t, -1) {
			if (loc[0] > 0 && isAlnum(t[loc[0]-1])) || (loc[1] < len(t) && isAlnum(t[loc[1]])) {
				continue
			}
			k := t[loc[0]:loc[1]]
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	return keys
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// TicketKeys reads pull request prID and returns the issue keys in its head
// branch, title and description, in that order of precedence. The configured
// ticketKeyProject restricts the match.
func (a *Adapter) TicketKeys(ctx context.Context, prID string) ([]string, error) {
	p, err := a.getPR(ctx, prID)
	if err != nil {
		return nil, err
	}
	return ExtractTicketKeys(a.cfg.TicketKeyProject, p.Head.Ref, p.Title, p.Body), nil
}
