package s02judge

import (
	"bytes"
	"fmt"
	"strings"
)

// setIssueText is the sentence the comment shows for a set-level issue code.
var setIssueText = map[string]string{
	IssueMissingNegative:       "The criteria only describe the happy path. Add a negative criterion: what happens with invalid, missing or forbidden input.",
	IssueMissingEdge:           "No criterion covers an edge: an empty, minimum, maximum or duplicate input.",
	IssueNFRNotMeasurable:      "A non-functional requirement has no number with a unit (and a percentile for a duration), so it cannot be measured.",
	IssueVaguePhrase:           "A criterion says \"works correctly\" or similar. Say what can be observed.",
	IssueMeanBelowMark:         "Every criterion passes on its own but the mean score of the set is below the pass mark.",
	IssueNoCountableACs:        "The ticket has no acceptance criteria to score. Proposed and declined criteria do not count.",
	"coverage_below_threshold": "The set scored below the minimum for negative and edge coverage.",
}

type commentRow struct{ ID, Problem, Rewrite string }

type commentIssue struct{ Code, Text string }

type commentData struct {
	Min, MeanMin float64
	Mean         string
	Rows         []commentRow
	SetIssues    []commentIssue
	Proposed     []string
}

// renderComment fills templates/comments/ac-rewrites.md.
func (s *Stage) renderComment(out Output, th Thresholds) (string, error) {
	d := commentData{Min: th.Min, MeanMin: th.Mean, Mean: fmt.Sprintf("%.2f", out.Mean)}
	for _, it := range failingItems(out.PerAC) {
		problem := strings.Join(it.Reasons, "; ")
		if problem == "" {
			problem = "scored below " + fmt.Sprint(th.Min) + " on " + strings.Join(itemFailing(it.Scores, th.Min), ", ")
		}
		rewrite := it.Rewrite
		if rewrite == "" {
			rewrite = "(no valid proposal, rewrite by hand)"
		}
		d.Rows = append(d.Rows, commentRow{ID: it.ACID, Problem: cell(problem), Rewrite: cell(rewrite)})
	}
	if len(d.Rows) == 0 {
		d.Rows = append(d.Rows, commentRow{ID: "(all)", Problem: "No single criterion fails; the problem is the set as a whole", Rewrite: "see below"})
	}
	for _, code := range out.SetIssues {
		text := setIssueText[code]
		if text == "" {
			text = code
		}
		d.SetIssues = append(d.SetIssues, commentIssue{Code: code, Text: text})
	}
	for _, p := range out.ProposedNewACs {
		d.Proposed = append(d.Proposed, p.Text)
	}
	var buf bytes.Buffer
	if err := s.tmpl.Execute(&buf, d); err != nil {
		return "", fmt.Errorf("s02judge: render comment: %w", err)
	}
	return buf.String(), nil
}

// cell makes text safe inside a Markdown table cell.
func cell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.Join(strings.Fields(s), " ")
}
