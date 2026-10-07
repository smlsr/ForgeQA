package brief_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/brief"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// queueModels answers with queued replies and records the requests.
type queueModels struct {
	replies []common.ModelResponse
	err     error
	reqs    []common.ModelRequest
}

func (q *queueModels) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	q.reqs = append(q.reqs, req)
	if q.err != nil {
		return common.ModelResponse{}, q.err
	}
	r := q.replies[0]
	q.replies = q.replies[1:]
	r.TokensIn, r.TokensOut, r.CostUsdMicros = 100, 10, 5
	return r, nil
}

func (q *queueModels) Embed(context.Context, string, []string) ([][]float32, error) { return nil, nil }

var _ ports.Models = (*queueModels)(nil)

func reply(s string) common.ModelResponse {
	return common.ModelResponse{Text: s, JSON: json.RawMessage(s)}
}

func turn() brief.Turn {
	tk := task("AC-1")
	tk.Tools = brief.Specs()
	tk.Memory = []common.MemoryEntry{{Section: common.MemorySectionTestCommands, Body: "`make test`"}}
	return brief.Turn{Task: tk, TokensLeft: 1000, ToolCallsLeft: 5, History: []brief.Observation{
		{Call: brief.ToolCall{Name: "search", Args: json.RawMessage(`{"pattern":"Consume"}`)}, Output: "consumer.go:24:func Consume("},
	}}
}

func TestModelResearcher_nextParsesToolCallsAndFinalBriefs(t *testing.T) {
	m := &queueModels{replies: []common.ModelResponse{
		reply(`{"action":"tool","tool":"open_file","args":{"path":"consumer.go"}}`),
		reply(`{"action":"final","brief":{"howTo":{"test":"make test"},"entryPoints":["Consume"]}}`),
	}}
	r := brief.ModelResearcher{Models: m, Prompt: "You are the researcher."}

	step, use, err := r.Next(context.Background(), turn())
	if err != nil || step.Call == nil || step.Call.Name != "open_file" || !strings.Contains(string(step.Call.Args), "consumer.go") {
		t.Fatalf("tool step = %+v, %v", step, err)
	}
	if use.TokensIn != 100 || use.TokensOut != 10 || use.CostUSDMicros != 5 || use.Total() != 110 {
		t.Errorf("usage = %+v", use)
	}
	step, _, err = r.Next(context.Background(), turn())
	if err != nil || step.Final == nil || step.Final.HowTo.Test != "make test" || step.Final.EntryPoints[0] != "Consume" {
		t.Fatalf("final step = %+v, %v", step, err)
	}

	req := m.reqs[0]
	if req.Logical != "qa-researcher" || req.Stage != common.StageS03b || req.RunID != "r-1" || req.JSONSchema == nil || req.MaxTokens != 4096 {
		t.Errorf("request = %+v", req)
	}
	if !strings.HasPrefix(req.System, "You are the researcher.") || !strings.Contains(req.System, "`search`") || strings.Contains(req.System, "write_file") {
		t.Errorf("system prompt lacks the tools or advertises a write tool: %q", req.System)
	}
	roles := ""
	for _, msg := range req.Messages {
		roles += msg.Role[:1]
	}
	if roles != "uau" {
		t.Errorf("roles = %s, want task, assistant action, observation", roles)
	}
	first := req.Messages[0].Content
	if !strings.Contains(first, `"id":"AC-1"`) || !strings.Contains(first, "make test") {
		t.Errorf("task message lacks the criteria or the memory: %s", first)
	}
	if last := req.Messages[2].Content; !strings.Contains(last, `"tokensLeft":1000`) || !strings.Contains(last, "consumer.go:24") {
		t.Errorf("observation message = %s", last)
	}
}

func TestModelResearcher_badAnswersAreErrBadAction(t *testing.T) {
	for name, text := range map[string]string{
		"not json":       `I will search now`,
		"tool no name":   `{"action":"tool"}`,
		"final no brief": `{"action":"final"}`,
		"unknown action": `{"action":"think"}`,
	} {
		t.Run(name, func(t *testing.T) {
			m := &queueModels{replies: []common.ModelResponse{{Text: text}}}
			_, use, err := brief.ModelResearcher{Models: m}.Next(context.Background(), turn())
			if !errors.Is(err, brief.ErrBadAction) {
				t.Fatalf("Next = %v, want ErrBadAction", err)
			}
			if use.Total() == 0 {
				t.Error("a rejected answer was still paid for")
			}
		})
	}
}

func TestModelResearcher_finalizeAsksForAFinalBriefAndReportsRouterErrors(t *testing.T) {
	m := &queueModels{replies: []common.ModelResponse{reply(`{"action":"final","brief":{"howTo":{},"testingRisks":["partial"]}}`)}}
	b, _, err := brief.ModelResearcher{Models: m, Logical: "qa-explorer"}.Finalize(context.Background(), turn())
	if err != nil || b.TestingRisks[0] != "partial" {
		t.Fatalf("Finalize = %+v, %v", b, err)
	}
	if m.reqs[0].Logical != "qa-explorer" || !strings.Contains(m.reqs[0].Messages[len(m.reqs[0].Messages)-1].Content, "budget is spent") {
		t.Errorf("finalize request = %+v", m.reqs[0])
	}

	m = &queueModels{replies: []common.ModelResponse{reply(`{"action":"tool","tool":"search"}`)}}
	if _, _, err := (brief.ModelResearcher{Models: m}).Finalize(context.Background(), turn()); !errors.Is(err, brief.ErrBadAction) {
		t.Errorf("finalize answering a tool call = %v", err)
	}
	m = &queueModels{err: ports.ErrBudgetExceeded}
	if _, _, err := (brief.ModelResearcher{Models: m}).Next(context.Background(), turn()); !errors.Is(err, ports.ErrBudgetExceeded) {
		t.Errorf("router error = %v", err)
	}
	if _, _, err := (brief.ModelResearcher{}).Next(context.Background(), turn()); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no router = %v", err)
	}
}

func TestModelResearcher_neverPutsTheToolArgumentsOfAnObservationBackInTheMessage(t *testing.T) {
	m := &queueModels{replies: []common.ModelResponse{reply(`{"action":"final","brief":{"howTo":{}}}`)}}
	tn := turn()
	tn.History[0].Call.Args = json.RawMessage(`{"pattern":"Consume"}`)
	if _, _, err := (brief.ModelResearcher{Models: m}).Next(context.Background(), tn); err != nil {
		t.Fatal(err)
	}
	obs := m.reqs[0].Messages[2].Content
	if strings.Contains(obs, `"args"`) {
		t.Errorf("the observation repeats the call arguments: %s", obs)
	}
}
