package tickets

import (
	"encoding/json"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// jiraIssue is the part of a Jira REST issue the parser reads.
type jiraIssue struct {
	Key    string                     `json:"key"`
	Fields map[string]json.RawMessage `json:"fields"`
}

func (j jiraIssue) field(name string) json.RawMessage { return j.Fields[name] }

func (j jiraIssue) stringField(name string) string {
	raw := j.field(name)
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var named struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if json.Unmarshal(raw, &named) == nil {
		return strings.TrimSpace(firstNonEmpty(named.Value, named.Name))
	}
	return ""
}

// parseJiraIssue reads a Jira issue JSON: the description is converted from ADF
// or wiki markup to markdown and parsed like pasted markdown; the issue fields
// (summary, type, priority, labels, components, mapped custom fields) win over
// what the description says.
func parseJiraIssue(opt Options, raw []byte) (common.Ticket, []Warning, error) {
	var issue jiraIssue
	if err := json.Unmarshal(raw, &issue); err != nil {
		return common.Ticket{}, nil, invalidf("input is not a Jira issue: %v", err)
	}
	md := jiraDescription(issue.field("description"))
	t, warns, err := parseMarkdown(md, common.TicketSourceJira, opt)
	if err != nil {
		return t, warns, err
	}
	p := &parser{opt: opt, tpl: opt.template(), warnings: warns}
	t.Key = issue.Key
	if s := issue.stringField("summary"); s != "" {
		t.Summary = s
	}
	if v, ok := matchEnum(issue.stringField("issuetype"), common.IssueType("").Values()); ok {
		t.IssueType = v
	}
	if v, ok := matchEnum(issue.stringField("priority"), common.Priority("").Values()); ok {
		t.Priority = v
	}
	var labels []string
	if json.Unmarshal(issue.field("labels"), &labels) == nil && len(labels) > 0 {
		t.Labels = nil
		for _, l := range labels {
			if tid, ok := strings.CutPrefix(l, "temp:"); ok {
				t.TempID = tid
				continue
			}
			t.Labels = append(t.Labels, l)
		}
	}
	var comps []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(issue.field("components"), &comps) == nil && len(t.AreasProposed) == 0 {
		for _, c := range comps {
			t.AreasProposed = append(t.AreasProposed, c.Name)
		}
	}
	if f := opt.Jira.ForgeMode; f != "" {
		if v := issue.stringField(f); v != "" {
			t.ForgeMode = &v
		}
	}
	if f := opt.Jira.ForgeRepo; f != "" {
		if v := issue.stringField(f); v != "" {
			t.ForgeRepo = &v
		}
	}
	if f := opt.Jira.Environment; f != "" {
		if v := issue.stringField(f); v != "" && t.Environment == nil {
			t.Environment = &common.TicketEnvironment{Name: v}
		}
	}
	if t.Summary == "" {
		p.warn("summary_missing", "", "the Jira issue has no summary")
	}
	return t, p.warnings, nil
}

// jiraDescription turns a description field (ADF object, wiki or markdown
// string) into markdown.
func jiraDescription(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if looksLikeWiki(s) {
			return wikiToMarkdown(s)
		}
		return s
	}
	var doc any
	if json.Unmarshal(raw, &doc) == nil {
		return adfToMarkdown(doc)
	}
	return ""
}
