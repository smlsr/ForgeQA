package assert

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const samplesDir = "../../../../FORGEQA/e2e-spec/examples/artifacts"

func sample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(samplesDir, name))
	if err != nil {
		t.Fatalf("read sample %s: %v", name, err)
	}
	return b
}

// scriptMatchingSample is the scenario whose scripted text is what
// sample_transcript.json transcribes: the agent greeting spoken in three
// chunks, one caller turn and a closing "Okay".
func scriptMatchingSample() []common.VoiceTurn {
	return []common.VoiceTurn{
		{Party: "agent", Lang: "en-US", Text: "Thank you for calling us. If you would like to not be recorded for monitoring purposes, please press 1."},
		{Party: "caller", Lang: "es-ES", Text: "Ahorita te mando mensaje por Teams."},
		{Party: "agent", Lang: "en-US", Text: "Okay"},
	}
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %.12f, want %.12f", name, got, want)
	}
}

func asserts(kind, target string, threshold float64) common.VoiceAgentAssertion {
	return common.VoiceAgentAssertion{Kind: kind, Target: target, Threshold: threshold}
}

// transcriptJSON builds a TRANSCRIPT with one element per (party, text, translated).
func transcriptJSON(t *testing.T, start string, elems ...[3]string) []byte {
	t.Helper()
	type el struct {
		Participant string `json:"participant"`
		Timestamp   string `json:"timestamp"`
		Text        string `json:"text"`
		Translated  string `json:"translated,omitempty"`
		Source      string `json:"source"`
		Target      string `json:"target"`
	}
	doc := struct {
		CallID   string `json:"callid"`
		StartTS  string `json:"startts"`
		Elements []el   `json:"elements"`
	}{CallID: "call-1", StartTS: start}
	for i, e := range elems {
		doc.Elements = append(doc.Elements, el{
			Participant: e[0], Text: e[1], Translated: e[2], Source: "ES-ES", Target: "EN-US",
			Timestamp: fmt.Sprintf("2026-01-01T10:00:%02d.500Z", i+1),
		})
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// statsJSON builds a STATS with an answered inbound session and the given
// numeric fields on that session.
func statsJSON(t *testing.T, fields map[string]float64) []byte {
	t.Helper()
	session := map[string]any{
		"telephony": map[string]any{"answer_time": "2026-01-01T10:00:00.000Z", "is_agent": false},
	}
	for k, v := range fields {
		session[k] = v
	}
	b, err := json.Marshal(map[string]any{
		"legs": 2,
		"sessions": map[string]any{
			"in":  session,
			"out": map[string]any{"telephony": map[string]any{"answer_time": "0001-01-01T00:00:00Z", "is_agent": true}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// scriptedModels is a mock judge: it answers by the content of the request and
// records every request.
type scriptedModels struct {
	mu       sync.Mutex
	requests []common.ModelRequest
	answer   func(req common.ModelRequest) (common.ModelResponse, error)
}

func (m *scriptedModels) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	m.mu.Lock()
	m.requests = append(m.requests, req)
	m.mu.Unlock()
	return m.answer(req)
}

func (m *scriptedModels) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, nil
}

// mockJudge returns 5 for adequate pairs and 2 as soon as one pair carries the
// mistranslation marker.
func mockJudge() *scriptedModels {
	return &scriptedModels{answer: func(req common.ModelRequest) (common.ModelResponse, error) {
		body := req.Messages[0].Content
		score, why := 5, "every pair keeps the speaker's meaning"
		if strings.Contains(body, mistranslationMarker) {
			score, why = 2, "the translation says something the speaker did not say"
		}
		j := fmt.Sprintf(`{"score":%d,"reasoning":%q}`, score, why)
		return common.ModelResponse{Text: j, JSON: json.RawMessage(j), TokensIn: 100, TokensOut: 20, CostUsdMicros: 300}, nil
	}}
}

const mistranslationMarker = "El gato come pescado"
