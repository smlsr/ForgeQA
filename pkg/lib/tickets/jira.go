package tickets

import (
	"encoding/json"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// parseJiraIssue reads a Jira issue as the REST API returns it
// ({"key", "fields": {...}}) or as the tracker port returns it (common.RawIssue:
// key, summary, description, labels at the top level). The description, in ADF
// or wiki markup, becomes markdown and goes through the same markdown parser as
// a pasted ticket; the issue fields (summary, type, priority, labels,
// components and the project's custom fields) then take precedence.
func (p *parser) parseJiraIssue(obj map[string]json.RawMessage) (common.Ticket, error) {
	top := map[string]any{}
	for k, v := range obj {
		var x any
		if err := json.Unmarshal(v, &x); err != nil {
			return common.Ticket{}, fmt.Errorf("%w: issue field %s: %v", ErrInvalid, k, err)
		}
		top[k] = x
	}
	fields, ok := top["fields"].(map[string]any)
	if !ok {
		fields = top
	}

	var t common.Ticket
	switch d := fields["description"].(type) {
	case map[string]any:
		md := adfToMarkdown(d)
		var err error
		if t, err = p.parseMarkdown(md); err != nil {
			return t, err
		}
	case string:
		var err error
		if t, err = p.parseMarkdown(descriptionToMarkdown(d)); err != nil {
			return t, err
		}
	}

	if k, _ := top["key"].(string); k != "" {
		t.Key = k
	}
	if s, _ := fields["summary"].(string); strings.TrimSpace(s) != "" {
		t.Summary = s
	}
	meta := map[string]string{
		"issuetype": nameOf(fields["issuetype"]),
		"priority":  nameOf(fields["priority"]),
	}
	p.applyMeta(&t, meta)
	if labels := stringList(fields["labels"]); len(labels) > 0 {
		t.Labels = labels
	}
	if comps, _ := fields["components"].([]any); len(comps) > 0 {
		t.AreasProposed = nil
		for _, c := range comps {
			if n := nameOf(c); n != "" {
				t.AreasProposed = append(t.AreasProposed, n)
			}
		}
	}
	custom := func(logical string) string {
		id := p.opts.CustomFields[logical]
		if id == "" {
			return ""
		}
		return customText(fields[id])
	}
	if v := custom("forgeMode"); v != "" {
		t.ForgeMode = ptr(strings.ToLower(v))
	}
	if v := custom("forgeRepo"); v != "" {
		t.ForgeRepo = ptr(v)
	}
	if v := custom("layer"); v != "" {
		p.applyMeta(&t, map[string]string{"layer": v})
	}
	if v := custom("environment"); v != "" && (t.Environment == nil || t.Environment.Name == "") {
		if t.Environment == nil {
			t.Environment = &common.TicketEnvironment{}
		}
		t.Environment.Name = v
	}
	return t, nil
}

func nameOf(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		if n, _ := x["name"].(string); n != "" {
			return strings.TrimSpace(n)
		}
		if n, _ := x["value"].(string); n != "" {
			return strings.TrimSpace(n)
		}
	}
	return ""
}

func stringList(v any) []string {
	raw, _ := v.([]any)
	var out []string
	for _, x := range raw {
		if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// customText reads a custom field value that is a string, an option
// ({"value"}), or an ADF document.
func customText(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		if x["type"] == "doc" {
			return strings.TrimSpace(adfToMarkdown(x))
		}
		return nameOf(x)
	}
	return ""
}
