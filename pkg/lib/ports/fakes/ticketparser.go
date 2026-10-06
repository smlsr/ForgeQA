package fakes

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TicketParser parses and renders the markdown form this fake defines:
//
//	# <summary>
//	Key: <key>
//	## Why / ## What
//	## Acceptance Criteria
//	- AC-<n> [<kind>]: <text>
type TicketParser struct {
	base
	scripted map[string]common.Ticket
}

var _ ports.TicketParser = (*TicketParser)(nil)

// NewTicketParser returns a parser with no scripted tickets.
func NewTicketParser() *TicketParser { return &TicketParser{scripted: map[string]common.Ticket{}} }

// OnParse scripts the ticket Parse returns for exactly this raw input.
func (f *TicketParser) OnParse(raw string, t common.Ticket) *TicketParser {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scripted[raw] = t
	return f
}

// Parse implements ports.TicketParser.
func (f *TicketParser) Parse(_ context.Context, source common.TicketSource, raw []byte) (common.Ticket, error) {
	unlock, err := f.begin("Parse", string(source), strconv.Itoa(len(raw)))
	if err != nil {
		return common.Ticket{}, err
	}
	defer unlock()
	if strings.TrimSpace(string(raw)) == "" {
		return common.Ticket{}, fmt.Errorf("%w: empty ticket input", ports.ErrInvalid)
	}
	if t, ok := f.scripted[string(raw)]; ok {
		t.Source = source
		return t, nil
	}
	t := common.Ticket{Source: source}
	var section string
	var body []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(body, "\n"))
		switch section {
		case "why":
			t.Why = text
		case "what":
			t.What = text
		}
		body = nil
	}
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			flush()
			section = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "## ")))
			if section == "acceptance criteria" {
				section = "acs"
			}
		case strings.HasPrefix(line, "# "):
			t.Summary = strings.TrimSpace(strings.TrimPrefix(line, "# "))
		case section == "" && strings.HasPrefix(line, "Key: "):
			t.Key = strings.TrimSpace(strings.TrimPrefix(line, "Key: "))
		case section == "acs":
			if ac, ok := parseAC(line); ok {
				t.AcceptanceCriteria = append(t.AcceptanceCriteria, ac)
			}
		default:
			body = append(body, line)
		}
	}
	flush()
	return t, nil
}

func parseAC(line string) (common.AcceptanceCriterion, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
	if !ok {
		return common.AcceptanceCriterion{}, false
	}
	head, text, ok := strings.Cut(rest, ": ")
	if !ok {
		return common.AcceptanceCriterion{}, false
	}
	id, kind, _ := strings.Cut(head, " [")
	kind = strings.TrimSuffix(kind, "]")
	n, _ := strconv.Atoi(strings.TrimPrefix(id, "AC-"))
	k := common.AcKind(kind)
	if kind == "" {
		k = common.AcKindHappy
	}
	return common.AcceptanceCriterion{ID: id, Number: n, Kind: k, Text: text}, true
}

// Render implements ports.TicketParser.
func (f *TicketParser) Render(_ context.Context, t common.Ticket) (string, error) {
	unlock, err := f.begin("Render", t.Key)
	if err != nil {
		return "", err
	}
	defer unlock()
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s\n", t.Summary)
	if t.Key != "" {
		fmt.Fprintf(&sb, "Key: %s\n", t.Key)
	}
	fmt.Fprintf(&sb, "\n## Why\n%s\n\n## What\n%s\n\n## Acceptance Criteria\n", t.Why, t.What)
	for _, ac := range t.AcceptanceCriteria {
		fmt.Fprintf(&sb, "- %s [%s]: %s\n", ac.ID, ac.Kind, ac.Text)
	}
	return sb.String(), nil
}
