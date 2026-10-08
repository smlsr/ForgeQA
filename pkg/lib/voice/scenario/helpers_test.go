package scenario

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// stubModels replies with a scripted JSON body and records every request.
type stubModels struct {
	mu       sync.Mutex
	replies  []string
	requests []common.ModelRequest
	err      error
}

func (s *stubModels) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, req)
	if s.err != nil {
		return common.ModelResponse{}, s.err
	}
	body := "{}"
	if len(s.replies) > 0 {
		i := len(s.requests) - 1
		if i >= len(s.replies) {
			i = len(s.replies) - 1
		}
		body = s.replies[i]
	}
	return common.ModelResponse{Text: body, JSON: json.RawMessage(body)}, nil
}

func (s *stubModels) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, nil
}

func loadRoutes(t *testing.T) []Route {
	t.Helper()
	data, err := os.ReadFile("testdata/routes.json")
	if err != nil {
		t.Fatalf("read routes: %v", err)
	}
	var routes []Route
	if err := json.Unmarshal(data, &routes); err != nil {
		t.Fatalf("parse routes: %v", err)
	}
	return routes
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func voiceStep(id, ac, action, expected string) common.Step {
	return common.Step{ID: id, ACID: ac, Action: action, Expected: expected, ProvedBy: []string{VoiceSkillKey}}
}

func ticketWith(key, summary string, acs ...common.AcceptanceCriterion) common.Ticket {
	return common.Ticket{Key: key, Summary: summary, AcceptanceCriteria: acs}
}

func ac(id, text string) common.AcceptanceCriterion {
	return common.AcceptanceCriterion{ID: id, Kind: common.AcKindHappy, Text: text}
}

func validScenario() VoiceScenario {
	return VoiceScenario{
		VoiceScenario: common.VoiceScenario{
			ID:        "01J8ZQ7Y9K2M3N4P5Q6R7S8T9V",
			Name:      "refund",
			ACIDs:     []string{"AC-1"},
			Route:     "12345-deepl",
			Languages: &common.VoiceLanguages{Caller: "es-MX", Agent: "en-US"},
			Turns: []common.VoiceTurn{
				{Party: "caller", Lang: "es-MX", Text: "Hola"},
				{Party: "agent", Lang: "en-US", Text: "Hello", GapMs: 600},
			},
			Audio: defaultAudio(Route{}),
		},
		Status: StatusDraft,
	}
}

func hasIssue(issues []Issue, path string) bool {
	for _, i := range issues {
		if i.Path == path {
			return true
		}
	}
	return false
}
