package applicability

import (
	"fmt"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// snippet is one piece of ticket text with the label a reason cites it by.
type snippet struct {
	label string
	text  string
}

var (
	perfWord     = regexp.MustCompile(`(?i)\b(load|latency|throughput)\b`)
	perfQuantity = regexp.MustCompile(`(?i)\b\d+(?:[.,]\d+)?\s*(?:ms|milliseconds?|s|secs?|seconds?|rps|qps|tps|req(?:uest)?s?/s(?:ec)?|requests? per second|ops/s|events?/s|msgs?/s|[km]b/s)\b`)

	securityWord        = regexp.MustCompile(`(?i)\b(security|secure|vulnerabilit\w*|injection|xss|csrf|authenticat\w*|authoriz\w*|authoris\w*|encrypt\w*)\b`)
	securityIntegration = regexp.MustCompile(`(?i)\b(auth\w*|oauth\w*|sso|saml|oidc|payments?|stripe|billing|pci)\b`)

	aiWord       = regexp.MustCompile(`(?i)\b(models?|prompts?)\b`)
	notAIModel   = regexp.MustCompile(`(?i)\b(?:data|domain|object|view|schema|state)\s+models?\b`)
	observeWord  = regexp.MustCompile(`(?i)\b(logs?|logging|loggers?|metrics?|alerts?|alerting|dashboards?)\b`)
	notALogEvent = regexp.MustCompile(`(?i)\blog\s+(?:in|into|out)\b`)

	voiceRequest = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(?:real|live|actual|phone|voice|sip|telephony)\s+calls?\b`),
		regexp.MustCompile(`(?i)\bvoice\s+(?:e2e|end-to-end|validation|testing|tests?)\b`),
		regexp.MustCompile(`(?i)\b(?:e2e|end-to-end)\s+(?:call|voice)`),
		regexp.MustCompile(`(?i)\btwo-?way\s+(?:voice|call|audio)\b`),
	}
	negation    = regexp.MustCompile(`(?i)\b(?:no|not|without|never|neither|nor|don't|doesn't|dont|doesnt)\b`)
	clauseBreak = regexp.MustCompile(`[.;\n]`)
	spaces      = regexp.MustCompile(`\s+`)
)

// ticketACs returns the acceptance criteria as labelled text. Proposed
// and declined criteria do not count, as at the S01 gate.
func ticketACs(t common.Ticket) []snippet {
	var out []snippet
	for _, ac := range t.AcceptanceCriteria {
		if hasTag(ac.Tags, "proposed") || hasTag(ac.Tags, "declined") {
			continue
		}
		out = append(out, snippet{label: ac.ID, text: ac.Text})
	}
	return out
}

// ticketText returns every field a person could use to ask for a test kind.
func ticketText(t common.Ticket) []snippet {
	out := []snippet{{"summary", t.Summary}, {"why", t.Why}, {"what", t.What}, {"notes", t.Notes}}
	out = append(out, ticketACs(t)...)
	for _, n := range t.NFRs {
		out = append(out, snippet{label: n.ID, text: n.Text})
	}
	return out
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if strings.EqualFold(strings.TrimSpace(t), want) {
			return true
		}
	}
	return false
}

// firstWord returns the snippet label and matched word of the first snippet
// the pattern matches after drop has been removed from it.
func firstWord(snips []snippet, re, drop *regexp.Regexp) (label, word string, ok bool) {
	for _, s := range snips {
		text := s.text
		if drop != nil {
			text = drop.ReplaceAllString(text, " ")
		}
		if m := re.FindString(text); m != "" {
			return s.label, m, true
		}
	}
	return "", "", false
}

// voiceAsk finds an explicit request for voice or end-to-end call validation
// and returns the clause that holds it. A clause that negates the request
// ("no real call needed") does not count.
func voiceAsk(snips []snippet) (quote string, ok bool) {
	for _, s := range snips {
		for _, clause := range clauseBreak.Split(s.text, -1) {
			for _, re := range voiceRequest {
				loc := re.FindStringIndex(clause)
				if loc == nil {
					continue
				}
				before := clause[:loc[0]]
				if len(before) > 30 {
					before = before[len(before)-30:]
				}
				if negation.MatchString(before) {
					continue
				}
				return clip(spaces.ReplaceAllString(strings.TrimSpace(clause), " "), 160), true
			}
		}
	}
	return "", false
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

// plural picks the noun form for a count.
func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
