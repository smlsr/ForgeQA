package scenario

import (
	"encoding/json"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func TestValidate_validScenarioPasses(t *testing.T) {
	rep := Validate(validScenario())
	if !rep.OK() || len(rep.Warnings) != 0 {
		t.Fatalf("report = %+v, want clean", rep)
	}
	if err := ValidateSchema(validScenario().Timeline()); err != nil {
		t.Fatalf("schema: %v", err)
	}
}

func TestValidate_AC2_overlapWithoutStartMs(t *testing.T) {
	s := validScenario()
	s.Turns = append(s.Turns, common.VoiceTurn{Party: "caller", Lang: "es-MX", Text: "Espere", Overlap: true})
	rep := Validate(s)
	if rep.OK() {
		t.Fatal("overlap turn without startMs validated")
	}
	if !hasIssue(rep.Errors, "turns[2].startMs") {
		t.Fatalf("errors %v do not name turns[2].startMs", rep.Errors)
	}
	if !strings.Contains(rep.Err().Error(), "turns[2].startMs") {
		t.Fatalf("Err() = %v", rep.Err())
	}

	s.Turns[2].StartMs = 2500
	if rep := Validate(s); !rep.OK() {
		t.Fatalf("overlap with startMs rejected: %v", rep.Errors)
	}
}

func TestValidate_AC2_dtmfWithX(t *testing.T) {
	s := validScenario()
	s.Turns[1].DTMF = "12X#"
	rep := Validate(s)
	if !hasIssue(rep.Errors, "turns[1].dtmf") {
		t.Fatalf("errors %v do not name turns[1].dtmf", rep.Errors)
	}
	if got := rep.Errors[0].Message; !strings.Contains(got, `"X"`) {
		t.Fatalf("message %q does not name the digit", got)
	}

	s.Turns[1].DTMF = "12*#A"
	if rep := Validate(s); !rep.OK() {
		t.Fatalf("valid DTMF rejected: %v", rep.Errors)
	}
}

func TestValidate_AC5_overlapOnFirstTurn(t *testing.T) {
	s := validScenario()
	s.Turns[0].Overlap, s.Turns[0].StartMs = true, 100
	if rep := Validate(s); !hasIssue(rep.Errors, "turns[0].overlap") {
		t.Fatalf("errors %v", rep.Errors)
	}
}

func TestValidate_AC5_languageTags(t *testing.T) {
	for tag, ok := range map[string]bool{"es-MX": true, "en": true, "zh-Hant-TW": true, "en_US": false, "english": false, "": false, "xx": false, "e": false} {
		if got := ValidLanguage(tag); got != ok {
			t.Errorf("ValidLanguage(%q) = %v, want %v", tag, got, ok)
		}
	}
	s := validScenario()
	s.Turns[0].Lang = "es_MX"
	s.Languages.Agent = "klingon!"
	rep := Validate(s)
	if !hasIssue(rep.Errors, "turns[0].lang") || !hasIssue(rep.Errors, "languages.agent") {
		t.Fatalf("errors %v", rep.Errors)
	}
}

func TestValidate_AC5_partyAlternationWarns(t *testing.T) {
	s := validScenario()
	s.Turns[1].Party, s.Turns[1].Lang = "caller", "es-MX"
	rep := Validate(s)
	if !rep.OK() {
		t.Fatalf("alternation must be a warning, got errors %v", rep.Errors)
	}
	if !hasIssue(rep.Warnings, "turns[1].party") {
		t.Fatalf("warnings %v", rep.Warnings)
	}
}

func TestValidate_AC5_turnFields(t *testing.T) {
	s := validScenario()
	s.Turns[0].Party = "bot"
	s.Turns[1].Text = ""
	s.Turns[1].GapMs = -5
	rep := Validate(s)
	for _, path := range []string{"turns[0].party", "turns[1].text", "turns[1].gapMs"} {
		if !hasIssue(rep.Errors, path) {
			t.Errorf("errors %v lack %s", rep.Errors, path)
		}
	}
	s = validScenario()
	s.Turns[1].Text, s.Turns[1].DTMF = "", "5"
	if rep := Validate(s); !rep.OK() {
		t.Fatalf("a dtmf-only turn must be valid: %v", rep.Errors)
	}
}

func exp(source, location, op string, expected any, ac string) common.VoiceExpectation {
	raw, _ := json.Marshal(expected)
	return common.VoiceExpectation{Source: source, Location: location, Op: op, Expected: raw, ACID: ac}
}

func TestValidate_AC5_expectationVocabulary(t *testing.T) {
	cases := []struct {
		name string
		e    common.VoiceExpectation
		path string
	}{
		{"unknown source", exp("EMPATHY", "x", "=", 1, "AC-1"), "expectations[0].source"},
		{"numeric op on transcript", exp("TRANSCRIPT", "elements[].index", ">=", 1, "AC-1"), "expectations[0].op"},
		{"range on app", exp("APP", "TransactionID", "Range", "1,2", "AC-1"), "expectations[0].op"},
		{"unknown op", exp("STATS", "legs", "~", 2, "AC-1"), "expectations[0].op"},
		{"numeric not equal", exp("STATS", "legs", "!=", 3, "AC-1"), "expectations[0].expected"},
		{"range shape", exp("SCORE", "analysis.csat_score.score", "Range", "high", "AC-1"), "expectations[0].expected"},
		{"string op with number", exp("TRANSCRIPT", "elements[].text", "Contains", 7, "AC-1"), "expectations[0].expected"},
		{"missing expected", common.VoiceExpectation{Source: "STATS", Location: "legs", Op: "=", ACID: "AC-1"}, "expectations[0].expected"},
		{"missing location", exp("STATS", "", "=", 2, "AC-1"), "expectations[0].location"},
		{"missing acId", exp("STATS", "legs", "=", 2, ""), "expectations[0].acId"},
		{"foreign acId", exp("STATS", "legs", "=", 2, "AC-9"), "expectations[0].acId"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := validScenario()
			s.Expectations = []common.VoiceExpectation{tc.e}
			if rep := Validate(s); !hasIssue(rep.Errors, tc.path) {
				t.Fatalf("errors %v lack %s", rep.Errors, tc.path)
			}
		})
	}
}

func TestValidate_AC5_validExpectations(t *testing.T) {
	s := validScenario()
	s.Expectations = []common.VoiceExpectation{
		exp("STATS", "legs", "=", 2, "AC-1"),
		exp("STATS", "sessions[{APP.ClientCID}].telephony.bye_rx", "=", true, "AC-1"),
		exp("STATS", "sessions[{APP.ClientCID}].translation_latency_ms", "<=", 1500, "AC-1"),
		exp("SCORE", "analysis.csat_score.score", "Range", "1,5", "AC-1"),
		exp("QA", "intent_primary", "!=", "N/A", "AC-1"),
		exp("TRANSCRIPT", "elements[].text", "ContainsAnyI", "49.99|forty-nine ninety-nine", "AC-1"),
		{Source: "SCORE", Location: "call_id", Op: "NOTNULL", ACID: "AC-1"},
	}
	if rep := Validate(s); !rep.OK() {
		t.Fatalf("errors %v", rep.Errors)
	}
}

func TestValidate_AC5_transcriptEqualityWarns(t *testing.T) {
	s := validScenario()
	s.Expectations = []common.VoiceExpectation{exp("TRANSCRIPT", "elements[].text", "=", "hola", "AC-1")}
	rep := Validate(s)
	if !rep.OK() || !hasIssue(rep.Warnings, "expectations[0].op") {
		t.Fatalf("report %+v", rep)
	}
}

func TestValidate_AC5_agentAssertionsAndAudio(t *testing.T) {
	s := validScenario()
	s.AgentAssertions = []common.VoiceAgentAssertion{
		{Kind: "wer", Target: "caller", Threshold: 0.15},
		{Kind: "magic", Target: "x", Threshold: 1},
		{Kind: "chrf", Target: "", Threshold: 4},
	}
	s.Audio.SampleRate = 16000
	s.Audio.Codec = "mp3"
	s.Audio.Channels = common.VoiceChannels{Caller: "L", Agent: "L"}
	s.Audio.LeadInMs = -1
	rep := Validate(s)
	for _, path := range []string{"agentAssertions[1].kind", "agentAssertions[2].target", "agentAssertions[2].threshold",
		"audio.sampleRate", "audio.codec", "audio.channels", "audio.leadInMs"} {
		if !hasIssue(rep.Errors, path) {
			t.Errorf("errors %v lack %s", rep.Errors, path)
		}
	}
	if hasIssue(rep.Errors, "agentAssertions[0].kind") {
		t.Errorf("valid assertion flagged: %v", rep.Errors)
	}
}

func TestValidate_AC5_statusRules(t *testing.T) {
	s := validScenario()
	s.Route = ""
	if rep := Validate(s); !hasIssue(rep.Errors, "route") {
		t.Fatalf("draft without route: %v", rep.Errors)
	}
	s.Status = StatusNeedsRoute
	if rep := Validate(s); !hasIssue(rep.Errors, "routeRequest") {
		t.Fatalf("needs_route without request: %v", rep.Errors)
	}
	s.RouteRequest = &RouteRequest{Dest: "12345-x", Features: []string{"x"}, Languages: []string{"es"}, Reason: "none"}
	if rep := Validate(s); !rep.OK() {
		t.Fatalf("needs_route with request: %v", rep.Errors)
	}
	if s.CanCompile() {
		t.Fatal("a needs_route scenario must not compile")
	}
	s.Status = "bogus"
	if rep := Validate(s); !hasIssue(rep.Errors, "status") {
		t.Fatalf("bogus status: %v", rep.Errors)
	}
	if rep := ValidateTimeline(common.VoiceScenario{}); rep.OK() {
		t.Fatal("empty timeline validated")
	}
}

func TestValidate_AC5_schemaRejectsBadTimeline(t *testing.T) {
	tl := validScenario().Timeline()
	tl.Turns[0].Party = "bot"
	tl.Turns[1].DTMF = "12X"
	err := ValidateSchema(tl)
	if err == nil {
		t.Fatal("schema accepted a bad timeline")
	}
	for _, want := range []string{"/turns/0/party", "/turns/1/dtmf"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
}

func TestOpsFor_vocabulary(t *testing.T) {
	has := func(ops []string, op string) bool {
		for _, o := range ops {
			if o == op {
				return true
			}
		}
		return false
	}
	if has(OpsFor("TRANSCRIPT"), "Range") || !has(OpsFor("TRANSCRIPT"), "ContainsAnyI") {
		t.Errorf("TRANSCRIPT ops %v", OpsFor("TRANSCRIPT"))
	}
	if !has(OpsFor("STATS"), "Range") || !has(OpsFor("STATS"), "NOTNULL") {
		t.Errorf("STATS ops %v", OpsFor("STATS"))
	}
}
