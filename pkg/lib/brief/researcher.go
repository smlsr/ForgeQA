package brief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ModelLogical is the logical model of the researcher.
const ModelLogical = "qa-researcher"

// ErrBadAction means the researcher answered with something that is neither a
// tool call nor a final brief. The worker feeds the error back and goes on.
var ErrBadAction = errors.New("brief: researcher answer is not a valid action")

// ToolCall is one tool the researcher wants run.
type ToolCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

// Observation is what a tool call returned, or why it failed.
type Observation struct {
	Call   ToolCall `json:"call"`
	Output string   `json:"output,omitempty"`
	Error  string   `json:"error,omitempty"`
}

// Step is one researcher turn: a tool call, or the final brief.
type Step struct {
	Call  *ToolCall
	Final *Brief
}

// Usage is what one researcher call spent.
type Usage struct {
	TokensIn      int
	TokensOut     int
	CostUSDMicros int64
}

// Total is the tokens of the call.
func (u Usage) Total() int { return u.TokensIn + u.TokensOut }

// Task is what the researcher is asked.
type Task struct {
	RunID     string
	ProjectID string
	Ticket    common.Ticket
	// Memory is the MEMORY view injected into the task.
	Memory []common.MemoryEntry
	Tools  []ToolSpec
	Limits Limits
}

// Turn is the state handed to the researcher on every call.
type Turn struct {
	Task    Task
	History []Observation
	// TokensLeft and ToolCallsLeft say what the budget still allows.
	TokensLeft    int
	ToolCallsLeft int
}

// Researcher decides the next step of the loop. Implementations: ModelResearcher
// over ports.Models, and scripted ones in tests.
type Researcher interface {
	// Next returns a tool call or the final brief.
	Next(ctx context.Context, t Turn) (Step, Usage, error)
	// Finalize is the one extra call after a budget stopped the loop: it returns
	// the best brief the history supports.
	Finalize(ctx context.Context, t Turn) (Brief, Usage, error)
}

// ModelResearcher drives qa-researcher through ports.Models. The router has no
// tool-call fields, so the model answers with one JSON action per turn.
type ModelResearcher struct {
	Models ports.Models
	// Logical overrides ModelLogical.
	Logical string
	// Prompt is the system prompt; the tool list is appended to it.
	Prompt string
	// MaxTokens is the completion limit of one call; 0 means 4096.
	MaxTokens int
}

var _ Researcher = ModelResearcher{}

const actionSchema = `{"type":"object","required":["action"],"additionalProperties":false,` +
	`"properties":{"action":{"type":"string","enum":["tool","final"]},` +
	`"tool":{"type":"string"},"args":{"type":"object"},"brief":{"type":"object"}}}`

type action struct {
	Action string          `json:"action"`
	Tool   string          `json:"tool,omitempty"`
	Args   json.RawMessage `json:"args,omitempty"`
	Brief  *Brief          `json:"brief,omitempty"`
}

type taskMessage struct {
	Ticket struct {
		Key                string                `json:"key,omitempty"`
		Summary            string                `json:"summary"`
		AcceptanceCriteria []acText              `json:"acceptanceCriteria"`
		Layer              common.Layer          `json:"layer,omitempty"`
		Systems            []common.TicketSystem `json:"systems,omitempty"`
	} `json:"ticket"`
	Memory []memoryText `json:"memory,omitempty"`
}

type acText struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type memoryText struct {
	Section common.MemorySection `json:"section"`
	Body    string               `json:"body"`
}

type observationMessage struct {
	Observation   Observation `json:"observation"`
	TokensLeft    int         `json:"tokensLeft"`
	ToolCallsLeft int         `json:"toolCallsLeft"`
}

func (m ModelResearcher) system(t Task) string {
	var b strings.Builder
	b.WriteString(m.Prompt)
	b.WriteString("\n\n## Tools\n\n")
	for _, s := range t.Tools {
		fmt.Fprintf(&b, "- `%s` %s Arguments: %s\n", s.Name, s.Description, s.Args)
	}
	return b.String()
}

func (m ModelResearcher) messages(t Turn, closing string) ([]common.ModelMessage, error) {
	var tm taskMessage
	tm.Ticket.Key, tm.Ticket.Summary = t.Task.Ticket.Key, t.Task.Ticket.Summary
	tm.Ticket.Layer, tm.Ticket.Systems = t.Task.Ticket.Layer, t.Task.Ticket.Systems
	for _, ac := range t.Task.Ticket.AcceptanceCriteria {
		tm.Ticket.AcceptanceCriteria = append(tm.Ticket.AcceptanceCriteria, acText{ID: ac.ID, Text: ac.Text})
	}
	for _, e := range t.Task.Memory {
		tm.Memory = append(tm.Memory, memoryText{Section: e.Section, Body: e.Body})
	}
	first, err := json.Marshal(tm)
	if err != nil {
		return nil, err
	}
	msgs := []common.ModelMessage{{Role: "user", Content: string(first)}}
	for i, o := range t.History {
		call, err := json.Marshal(action{Action: "tool", Tool: o.Call.Name, Args: o.Call.Args})
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, common.ModelMessage{Role: "assistant", Content: string(call)})
		om := observationMessage{Observation: Observation{Call: ToolCall{Name: o.Call.Name}, Output: o.Output, Error: o.Error}}
		if i == len(t.History)-1 {
			om.TokensLeft, om.ToolCallsLeft = t.TokensLeft, t.ToolCallsLeft
		}
		raw, err := json.Marshal(om)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, common.ModelMessage{Role: "user", Content: string(raw)})
	}
	if closing != "" {
		msgs = append(msgs, common.ModelMessage{Role: "user", Content: closing})
	}
	return msgs, nil
}

func (m ModelResearcher) complete(ctx context.Context, t Turn, closing string) (action, Usage, error) {
	if m.Models == nil {
		return action{}, Usage{}, fmt.Errorf("%w: no model router", ports.ErrInvalid)
	}
	msgs, err := m.messages(t, closing)
	if err != nil {
		return action{}, Usage{}, err
	}
	logical, maxTokens, schema := m.Logical, m.MaxTokens, actionSchema
	if logical == "" {
		logical = ModelLogical
	}
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	resp, err := m.Models.Complete(ctx, common.ModelRequest{
		Logical: logical, System: m.system(t.Task), Messages: msgs, JSONSchema: &schema,
		MaxTokens: maxTokens, RunID: t.Task.RunID, Stage: common.StageS03b,
	})
	use := Usage{TokensIn: resp.TokensIn, TokensOut: resp.TokensOut, CostUSDMicros: resp.CostUsdMicros}
	if err != nil {
		return action{}, use, err
	}
	raw := []byte(resp.JSON)
	if len(raw) == 0 {
		raw = []byte(resp.Text)
	}
	var a action
	if err := json.Unmarshal(raw, &a); err != nil {
		return action{}, use, fmt.Errorf("%w: not JSON", ErrBadAction)
	}
	return a, use, nil
}

// Next implements Researcher.
func (m ModelResearcher) Next(ctx context.Context, t Turn) (Step, Usage, error) {
	a, use, err := m.complete(ctx, t, "")
	if err != nil {
		return Step{}, use, err
	}
	switch {
	case a.Action == "tool" && a.Tool != "":
		return Step{Call: &ToolCall{Name: a.Tool, Args: a.Args}}, use, nil
	case a.Action == "final" && a.Brief != nil:
		return Step{Final: a.Brief}, use, nil
	}
	return Step{}, use, fmt.Errorf("%w: action %q", ErrBadAction, a.Action)
}

const finalizeMessage = `{"instruction":"The budget is spent. Reply now with {\"action\":\"final\",\"brief\":{...}} holding what you established so far. Put everything you could not establish in unknownQuestions."}`

// Finalize implements Researcher.
func (m ModelResearcher) Finalize(ctx context.Context, t Turn) (Brief, Usage, error) {
	a, use, err := m.complete(ctx, t, finalizeMessage)
	if err != nil {
		return Brief{}, use, err
	}
	if a.Action != "final" || a.Brief == nil {
		return Brief{}, use, fmt.Errorf("%w: finalize answered %q", ErrBadAction, a.Action)
	}
	return *a.Brief, use, nil
}
