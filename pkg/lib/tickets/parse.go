package tickets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ErrInvalid is returned by Parse for input that is empty or has no ticket in
// it. It wraps ports.ErrInvalid.
var ErrInvalid = ports.ErrInvalid

// Warning is a finding that does not stop Parse: a fallback was used, a value
// was dropped or an enum value was unknown.
type Warning struct {
	// Code is a stable id such as why_from_context.
	Code string `json:"code"`
	// Field is the ticket field the warning is about, when there is one.
	Field string `json:"field,omitempty"`
	// Message is for people.
	Message string `json:"message"`
}

// Options tunes Parse. The zero value is the template v3 default.
type Options struct {
	// CustomFields maps a logical field to the id of the Jira custom field that
	// holds it: forgeMode, forgeRepo, layer, environment. It comes from the
	// project config.
	CustomFields map[string]string
}

type parser struct {
	opts     Options
	warnings []Warning
	// whatFromTitle is set when the markdown had a Context but no What: the
	// ticket title stands in for What once the summary is known.
	whatFromTitle bool
}

func (p *parser) warn(code, field, msg string) {
	p.warnings = append(p.warnings, Warning{Code: code, Field: field, Message: msg})
}

// Parse normalizes raw, which came from source, into a ticket.
//
// jira reads a Jira issue (the REST JSON, or a bare description), pasted and
// file read template v3 markdown, api reads an expanded JSON ticket, and any
// source accepts the other shapes when the bytes say so: a JSON object is a
// JSON ticket or a Jira issue, anything else is markdown. Empty input, input
// without a title or without an acceptance criterion returns ErrInvalid.
func Parse(source common.TicketSource, raw []byte) (common.Ticket, []Warning, error) {
	return ParseWith(Options{}, source, raw)
}

// ParseWith is Parse with project options.
func ParseWith(opts Options, source common.TicketSource, raw []byte) (common.Ticket, []Warning, error) {
	p := &parser{opts: opts}
	t, err := p.parse(source, raw)
	if err != nil {
		return common.Ticket{}, p.warnings, err
	}
	if p.whatFromTitle && t.What == "" {
		t.What = t.Summary
		p.warn("what_from_summary", "what", "no What section; the title was used")
	}
	t.Source = source
	t = Normalize(t)
	if t.Summary == "" {
		return common.Ticket{}, p.warnings, fmt.Errorf("%w: the ticket has no title", ErrInvalid)
	}
	if len(t.AcceptanceCriteria) == 0 {
		return common.Ticket{}, p.warnings, fmt.Errorf("%w: the ticket has no acceptance criteria (AC-n lines)", ErrInvalid)
	}
	return t, p.warnings, nil
}

func (p *parser) parse(source common.TicketSource, raw []byte) (common.Ticket, error) {
	if !source.Valid() {
		return common.Ticket{}, fmt.Errorf("%w: unknown ticket source %q", ErrInvalid, source)
	}
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\ufeff")))
	if len(raw) == 0 {
		return common.Ticket{}, fmt.Errorf("%w: the ticket is empty", ErrInvalid)
	}
	if raw[0] == '{' && json.Valid(raw) {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return common.Ticket{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if _, ok := obj["fields"]; ok || source == common.TicketSourceJira {
			return p.parseJiraIssue(obj)
		}
		return p.parseJSON(obj)
	}
	if source == common.TicketSourceJira {
		return p.parseMarkdown(descriptionToMarkdown(string(raw)))
	}
	return p.parseMarkdown(string(raw))
}

func (p *parser) parseJSON(obj map[string]json.RawMessage) (common.Ticket, error) {
	if inner, ok := obj["tickets"]; ok {
		var list []json.RawMessage
		if err := json.Unmarshal(inner, &list); err != nil || len(list) != 1 {
			return common.Ticket{}, fmt.Errorf("%w: a request carries exactly one ticket", ErrInvalid)
		}
		var one map[string]json.RawMessage
		if err := json.Unmarshal(list[0], &one); err != nil {
			return common.Ticket{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		obj = one
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return common.Ticket{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	var t common.Ticket
	if err := json.Unmarshal(b, &t); err != nil {
		return common.Ticket{}, fmt.Errorf("%w: ticket JSON: %v", ErrInvalid, err)
	}
	return t, nil
}

// parseMarkdown reads a ticket from template v3 markdown.
func (p *parser) parseMarkdown(md string) (common.Ticket, error) {
	doc := splitDocument(md)
	var t common.Ticket
	titleID := ""
	if doc.title != "" {
		titleID, t.Summary = splitTitle(doc.title)
	}
	meta := parseMeta(doc.preamble)
	p.applyMeta(&t, meta)
	if v := meta["environment"]; v != "" {
		t.Environment = &common.TicketEnvironment{Name: v}
	}
	if titleID != "" && t.Key == "" && t.TempID == "" {
		t.TempID = titleID
	}

	var why, context, what string
	var haveWhat bool
	for _, s := range doc.sections {
		key := sectionKey(s.name)
		if s.na {
			continue
		}
		body := s.text()
		switch key {
		case "why":
			why = body
		case "context":
			context = body
		case "what":
			what, haveWhat = body, true
		case "ac":
			p.applyAcceptance(&t, s.body)
		case "nfr":
			p.applyNFR(&t, body)
		case "outofscope":
			t.OutOfScope = listItems(body)
		case "technical":
			p.applyTechnical(&t, body)
		case "flag":
			p.applyFlag(&t, body)
		case "release":
			p.applyRelease(&t, body)
		case "ui":
			p.applyUI(&t, body)
		case "logging":
			p.applyLogging(&t, body)
		case "metrics":
			p.applyMetrics(&t, body)
		case "analytics":
			p.applyAnalytics(&t, body)
		case "environment":
			p.applyEnvironment(&t, body)
		case "testdata":
			p.applyTestData(&t, body)
		case "deps":
			p.applyDeps(&t, body)
		case "links":
			p.applyLinks(&t, body)
		case "notes":
			t.Notes = body
		case "ignore":
		default:
			p.warn("section_ignored", s.name, "section "+fmt.Sprintf("%q", s.name)+" is not part of template v3 and was ignored")
		}
	}
	t.Why, t.What = why, what
	if why == "" && context != "" {
		t.Why = context
		p.warn("why_from_context", "why", "no Why section; the Context section was used")
		p.whatFromTitle = !haveWhat
	}
	return t, nil
}

func splitTitle(title string) (id, summary string) {
	title = strings.TrimSpace(title)
	if m := titleIDRe.FindStringSubmatch(title); m != nil {
		return m[1], strings.TrimSpace(m[2])
	}
	if m := titleColonRe.FindStringSubmatch(title); m != nil {
		return m[1], strings.TrimSpace(m[2])
	}
	return "", title
}

// Normalize returns t in its stored form: strings trimmed, empty lists and
// empty optional sections absent, the issue type defaulted, criterion numbers
// taken from their ids and the source line of a criterion dropped. Two
// tickets that say the same thing normalize to equal values.
func Normalize(t common.Ticket) common.Ticket {
	v := reflect.ValueOf(&t).Elem()
	normalizeValue(v)
	if t.IssueType == "" {
		t.IssueType = common.IssueTypeStory
	}
	for i := range t.AcceptanceCriteria {
		ac := &t.AcceptanceCriteria[i]
		ac.Raw = ""
		if ac.Number == 0 {
			ac.Number = acNumber(ac.ID)
		}
		if ac.ID == "" && ac.Number > 0 {
			ac.ID = fmt.Sprintf("AC-%d", ac.Number)
		}
		if ac.Kind == "" {
			ac.Kind = common.AcKindHappy
		}
		for j, tag := range ac.Tags {
			ac.Tags[j] = strings.ToLower(tag)
		}
	}
	return t
}

func acNumber(id string) int {
	var n int
	if _, err := fmt.Sscanf(strings.TrimPrefix(id, "AC-"), "%d", &n); err != nil {
		return 0
	}
	return n
}

func normalizeValue(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		v.SetString(strings.TrimSpace(v.String()))
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				normalizeValue(v.Field(i))
			}
		}
	case reflect.Ptr:
		if v.IsNil() {
			return
		}
		normalizeValue(v.Elem())
		if v.Elem().IsZero() {
			v.Set(reflect.Zero(v.Type()))
		}
	case reflect.Slice:
		if v.IsNil() {
			return
		}
		if v.Type().Elem().Kind() == reflect.String {
			out := reflect.MakeSlice(v.Type(), 0, v.Len())
			for i := 0; i < v.Len(); i++ {
				if s := strings.TrimSpace(v.Index(i).String()); s != "" {
					out = reflect.Append(out, reflect.ValueOf(s).Convert(v.Type().Elem()))
				}
			}
			if out.Len() == 0 {
				v.Set(reflect.Zero(v.Type()))
				return
			}
			v.Set(out)
			return
		}
		if v.Len() == 0 {
			v.Set(reflect.Zero(v.Type()))
			return
		}
		for i := 0; i < v.Len(); i++ {
			normalizeValue(v.Index(i))
		}
	}
}
