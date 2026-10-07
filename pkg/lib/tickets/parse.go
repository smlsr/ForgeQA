package tickets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Parse normalizes raw, which came from source, into a ticket. Markdown is
// read as template v3; JSON is either the expanded ticket object of the Jira
// batch schema or, when it has a "fields" object, a Jira issue whose
// description (ADF, wiki or markdown) is converted to markdown first. The
// source argument is stamped on the result. Empty or unparseable input returns
// an error wrapping ErrInvalid.
func Parse(source common.TicketSource, raw []byte) (common.Ticket, []Warning, error) {
	return ParseWith(Options{}, source, raw)
}

// ParseWith is Parse with a project's template rules and Jira custom fields.
func ParseWith(opt Options, source common.TicketSource, raw []byte) (common.Ticket, []Warning, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return common.Ticket{}, nil, invalidf("empty ticket input")
	}
	if !source.Valid() {
		return common.Ticket{}, nil, invalidf("unknown ticket source %q", string(source))
	}
	var t common.Ticket
	var warns []Warning
	var err error
	if trimmed[0] == '{' {
		t, warns, err = parseJSONObject(opt, source, trimmed)
	} else {
		t, warns, err = parseMarkdown(string(trimmed), source, opt)
	}
	if err != nil {
		return common.Ticket{}, warns, err
	}
	t.Source = source
	if err := Normalize(&t); err != nil {
		return common.Ticket{}, warns, err
	}
	return t, warns, nil
}

func parseJSONObject(opt Options, source common.TicketSource, raw []byte) (common.Ticket, []Warning, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return common.Ticket{}, nil, invalidf("input is not valid JSON")
	}
	if _, isIssue := probe["fields"]; isIssue {
		return parseJiraIssue(opt, raw)
	}
	if list, ok := probe["tickets"]; ok {
		var items []json.RawMessage
		if err := json.Unmarshal(list, &items); err != nil || len(items) != 1 {
			return common.Ticket{}, nil, invalidf("a tickets batch must hold exactly one ticket")
		}
		return parseTicketJSON(items[0])
	}
	return parseTicketJSON(raw)
}

// parseTicketJSON reads the expanded ticket object. Unknown top-level keys are
// reported as warnings and dropped.
func parseTicketJSON(raw []byte) (common.Ticket, []Warning, error) {
	var t common.Ticket
	if err := json.Unmarshal(raw, &t); err != nil {
		return common.Ticket{}, nil, invalidf("ticket JSON does not match the ticket shape: %v", err)
	}
	var obj map[string]json.RawMessage
	_ = json.Unmarshal(raw, &obj)
	known := jsonKeys(reflect.TypeOf(t))
	var warns []Warning
	for k := range obj {
		if !known[k] {
			warns = append(warns, Warning{Code: "unknown_field", Message: fmt.Sprintf("field %q is not part of the ticket and was dropped", k)})
		}
	}
	sortWarnings(warns)
	return t, warns, nil
}

func jsonKeys(rt reflect.Type) map[string]bool {
	keys := map[string]bool{"$schema": true}
	for i := 0; i < rt.NumField(); i++ {
		name, _, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			keys[name] = true
		}
	}
	return keys
}

func sortWarnings(w []Warning) {
	for i := 1; i < len(w); i++ {
		for j := i; j > 0 && w[j].Message < w[j-1].Message; j-- {
			w[j], w[j-1] = w[j-1], w[j]
		}
	}
}

// Normalize makes a ticket canonical: strings trimmed, IssueType defaulted,
// every AC given a consistent id, number and kind, and duplicate AC ids
// rejected. Parse calls it on every result; call it after editing a ticket.
func Normalize(t *common.Ticket) error {
	t.Summary = strings.TrimSpace(t.Summary)
	t.Why = strings.TrimSpace(t.Why)
	t.What = strings.TrimSpace(t.What)
	t.Notes = strings.TrimSpace(t.Notes)
	if t.IssueType == "" {
		t.IssueType = common.IssueTypeStory
	}
	seen := map[int]bool{}
	for i := range t.AcceptanceCriteria {
		ac := &t.AcceptanceCriteria[i]
		if ac.Number == 0 {
			n, ok := acNumber(ac.ID)
			if !ok {
				return invalidf("acceptance criterion %d has no valid id", i+1)
			}
			ac.Number = n
		}
		ac.ID = fmt.Sprintf("AC-%d", ac.Number)
		if ac.Kind == "" {
			ac.Kind = common.AcKindHappy
		}
		ac.Text = strings.TrimSpace(ac.Text)
		for j, tag := range ac.Tags {
			ac.Tags[j] = strings.ToLower(strings.TrimSpace(tag))
		}
		if seen[ac.Number] {
			return invalidf("%s appears twice", ac.ID)
		}
		seen[ac.Number] = true
	}
	return nil
}

func acNumber(id string) (int, bool) {
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(id), "AC-%d", &n); err != nil || n < 1 {
		return 0, false
	}
	return n, true
}
