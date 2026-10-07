package approvals

import (
	"bytes"
	"embed"
	"encoding/json"
	"net/url"
	"strings"
	"text/template"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

//go:embed templates/*.md
var templateFS embed.FS

var summaryTemplates = template.Must(template.New("approvals").Option("missingkey=zero").ParseFS(templateFS, "templates/*.md"))

// Summary is what the inbox shows for an approval: one human sentence and the
// console page where the subject is reviewed.
type Summary struct {
	Text string `json:"summary"`
	Link string `json:"link"`
}

type summaryData struct {
	Kind        common.ApprovalKind
	Subject     string
	RunID       string
	RequestedBy string
	Payload     map[string]any
}

// Summarize renders the summary of rec from templates/<kind>.md and builds its
// deep link. A payload that is not a JSON object renders as empty.
func Summarize(rec Record) Summary {
	data := summaryData{Kind: rec.Kind, Subject: rec.Subject, RunID: rec.RunID, RequestedBy: rec.RequestedBy, Payload: map[string]any{}}
	if len(rec.Payload) > 0 {
		var obj map[string]any
		if json.Unmarshal(rec.Payload, &obj) == nil && obj != nil {
			data.Payload = obj
		}
	}
	text := string(rec.Kind) + " " + rec.Subject
	var buf bytes.Buffer
	if t := summaryTemplates.Lookup(string(rec.Kind) + ".md"); t != nil && t.Execute(&buf, data) == nil {
		text = strings.TrimSpace(buf.String())
	}
	return Summary{Text: text, Link: linkOf(rec)}
}

// linkOf is the console path of the subject: the plan page of the run, the
// strategy proposal, and so on.
func linkOf(rec Record) string {
	run := url.PathEscape(rec.RunID)
	subject := url.PathEscape(rec.Subject)
	switch rec.Kind {
	case common.ApprovalKindPlan, common.ApprovalKindCostlySkill:
		if rec.RunID != "" {
			return "/qa/runs/" + run + "/plan"
		}
	case common.ApprovalKindRisk:
		if rec.RunID != "" {
			return "/qa/runs/" + run
		}
	case common.ApprovalKindSteps:
		return "/qa/steps?stepSet=" + url.QueryEscape(rec.Subject)
	case common.ApprovalKindStrategyProposal:
		return "/qa/strategies/proposals/" + subject
	case common.ApprovalKindMemory:
		return "/qa/memory?entry=" + url.QueryEscape(rec.Subject)
	case common.ApprovalKindRouteRequest:
		return "/qa/voice?routeRequest=" + url.QueryEscape(rec.Subject)
	}
	return "/qa/approvals"
}
