package replay

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

const testNonce = "TESTNONCE0123456"

const (
	urlIn  = "https://artifacts.example.test/qa/t1/p1/FQA-1/pass1/voice/input.wav?X-Sig=abc123&X-Expires=900"
	urlOut = "https://artifacts.example.test/qa/t1/p1/FQA-1/pass1/voice/output_mock.wav?X-Sig=def456&X-Expires=900"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func f64(v float64) *float64 { return &v }

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func mockScenario() common.VoiceScenario {
	return common.VoiceScenario{
		ID:        "01JFAKESCENARIO000000000001",
		Name:      "Order status with a PIN",
		ACIDs:     []string{"AC-1", "AC-2", "AC-3"},
		Route:     "12345",
		Languages: &common.VoiceLanguages{Caller: "en-US", Agent: "es-ES"},
		Turns:     []common.VoiceTurn{{Party: "caller", Lang: "en-US", Text: "Hello"}},
		Audio: &common.VoiceAudio{
			SampleRate: 8000,
			Channels:   common.VoiceChannels{Caller: "L", Agent: "R"},
			Codec:      "pcmu",
		},
	}
}

// mockResult is what the voice-mock run produces: an overlap between the first
// two turns, a DTMF turn, one turn the ASR got slightly wrong.
func mockResult() VoiceRunResult {
	return VoiceRunResult{
		Scenario:      mockScenario(),
		RunID:         "01JFAKERUN00000000000000001",
		TransactionID: "CAmock0001",
		ServerCID:     "srv-0001@0.0.0.0",
		ClientCID:     "cli-0001@0.0.0.0",
		Turns: []Turn{
			{Party: "caller", Lang: "en-US", Scripted: "Hello, I need help with my order.", ASR: "hello i need help with my order",
				Translated: "Hola, necesito ayuda con mi pedido.", StartMs: 0, EndMs: 3200},
			{Party: "agent", Lang: "es-ES", Scripted: "Claro, ¿me da su número de pedido?", ASR: "claro me da su número de pedido",
				Translated: "Sure, can I have your order number?", StartMs: 3000, EndMs: 6500},
			{Party: "caller", Lang: "en-US", DTMF: "1234#", StartMs: 7000, EndMs: 8200},
			{Party: "caller", Lang: "en-US", Scripted: "My order is one two three four.", ASR: "my order is one two three for",
				Translated: "Mi pedido es uno dos tres cuatro.", StartMs: 8500, EndMs: 10500, QualityFlags: []string{"low_confidence"}},
			{Party: "agent", Lang: "es-ES", Scripted: "Su pedido sale hoy.", ASR: "su pedido sale hoy",
				Translated: "Your order ships today.", StartMs: 10800, EndMs: 13000, WER: f64(0)},
		},
		Native: []NativeResult{
			{Name: "LegsCheck", Source: "STATS", Location: "legs", Op: "=", Expected: "2", Have: "2", Status: StatusPass, ACID: "AC-1"},
			{Name: "Agent_Asks_Order_Number", Source: "TRANSCRIPT", Location: "elements[].translated", Op: "ContainsI", Expected: "order number", Have: "Sure, can I have your order number?", Status: StatusPass, ACID: "AC-1"},
			{Name: "Agent_DTMF_Count", Source: "STATS", Location: "sessions[{APP.ServerCID}].telephony.dtmf_count", Op: "=", Expected: "5", Have: "5", Status: StatusPass, ACID: "AC-2"},
			{Name: "CSAT_Min", Source: "SCORE", Location: "analysis.csat_score.score", Op: ">=", Expected: "4", Have: "4", Status: StatusPass, ACID: "AC-3"},
		},
		Agent: []AgentResult{
			{Kind: "wer", Target: "caller turn 4", Threshold: 0.15, Measured: 0.143, Status: StatusPass, ACID: "AC-1"},
			{Kind: "timing", Target: "e2e_latency_ms", Threshold: 1500, Measured: 940, Status: StatusPass, ACID: "AC-3"},
		},
	}
}

func mockArtifacts(t *testing.T) Artifacts {
	t.Helper()
	base := "https://artifacts.example.test/qa/t1/p1/FQA-1/pass1/voice/"
	return Artifacts{
		SourceTranscript: {URL: base + "CAmock0001.json?X-Sig=t", Body: readTestdata(t, "transcript.json")},
		SourceStats:      {URL: base + "CAmock0001_stats.json?X-Sig=s", Body: readTestdata(t, "stats.json")},
		SourceQA:         {URL: base + "CAmock0001_qa.json?X-Sig=q", Body: readTestdata(t, "qa.json")},
		SourceScore:      {URL: base + "CAmock0001_score.json?X-Sig=c", Body: readTestdata(t, "score.json")},
	}
}

func mockAudio() (Audio, Audio) {
	return Audio{URL: urlIn, DurationMs: 14000}, Audio{URL: urlOut, DurationMs: 14000}
}

func renderMock(t *testing.T, mutate func(*VoiceRunResult, Artifacts)) Output {
	t.Helper()
	res, art := mockResult(), mockArtifacts(t)
	if mutate != nil {
		mutate(&res, art)
	}
	in, out := mockAudio()
	o, err := Render(res, art, in, out, Options{Nonce: testNonce})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func failingResult() VoiceRunResult {
	r := mockResult()
	r.Native[3].Have, r.Native[3].Status = "2", StatusFail
	r.Agent[0].Measured, r.Agent[0].Status = 0.31, StatusFail
	return r
}

var spaceRun = regexp.MustCompile(`[ \t]+`)

// normalizeHTML makes a golden comparison independent of indentation and blank
// lines, and of the nonce.
func normalizeHTML(s, nonce string) string {
	s = strings.ReplaceAll(s, nonce, "NONCE")
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(spaceRun.ReplaceAllString(line, " "))
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden %s missing: run go test ./pkg/lib/voice/replay/... -update (%v)", name, err)
	}
	if string(want) != got {
		t.Errorf("golden %s differs (run with -update to accept):\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}
