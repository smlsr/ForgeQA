package common

import "encoding/json"

// VoiceLanguages names the language each party speaks.
type VoiceLanguages struct {
	Caller string `json:"caller" desc:"Caller language tag, for example en-US."`
	Agent  string `json:"agent" desc:"Agent language tag."`
}

// VoiceTurn is one spoken turn of a scenario.
type VoiceTurn struct {
	Party   string `json:"party" enum:"caller,agent" desc:"caller or agent."`
	Lang    string `json:"lang" desc:"Language tag of the turn."`
	Text    string `json:"text" desc:"Spoken text."`
	SSML    string `json:"ssml,omitempty" desc:"SSML override of the text."`
	Voice   string `json:"voice,omitempty" desc:"TTS voice name."`
	StartMs int    `json:"startMs,omitempty" minimum:"0" desc:"Absolute start offset in milliseconds."`
	GapMs   int    `json:"gapMs,omitempty" minimum:"0" desc:"Silence before the turn in milliseconds."`
	DTMF    string `json:"dtmf,omitempty" pattern:"^[0-9A-D*#]+$" desc:"DTMF digits sent in band."`
	Overlap bool   `json:"overlap,omitempty" desc:"Whether the turn may overlap the previous one."`
}

// VoiceExpectation is a native twoway expectation evaluated on an output artifact.
type VoiceExpectation struct {
	Source    string          `json:"source" enum:"APP,TRANSCRIPT,STATS,QA,SCORE" desc:"Artifact the expectation reads."`
	Location  string          `json:"location" desc:"Dot path into the artifact."`
	Op        string          `json:"op" desc:"Comparison operation, for example Contains or Range."`
	Expected  json.RawMessage `json:"expected,omitempty" desc:"Expected value; type depends on the operation."`
	ACID      string          `json:"acId,omitempty" desc:"Criterion the expectation proves."`
	Tolerance float64         `json:"tolerance,omitempty" minimum:"0" desc:"Allowed deviation for numeric comparisons."`
}

// VoiceAgentAssertion is an assertion evaluated by the agent rather than by twoway.
type VoiceAgentAssertion struct {
	Kind      string  `json:"kind" enum:"wer,chrf,judge,timing,trend" desc:"wer, chrf, judge, timing or trend."`
	Target    string  `json:"target" desc:"What the assertion measures."`
	Threshold float64 `json:"threshold" desc:"Pass threshold."`
}

// VoiceChannels maps parties to stereo channels.
type VoiceChannels struct {
	Caller string `json:"caller" enum:"L,R" desc:"Channel carrying the caller."`
	Agent  string `json:"agent" enum:"L,R" desc:"Channel carrying the agent."`
}

// VoiceAudio configures the generated WAV.
type VoiceAudio struct {
	SampleRate     int           `json:"sampleRate" enum:"8000" desc:"Sample rate in hertz; always 8000."`
	Channels       VoiceChannels `json:"channels" desc:"Channel assignment."`
	Codec          string        `json:"codec" enum:"pcmu,pcm16" desc:"pcmu round-trips through mu-law; pcm16 does not."`
	LeadInMs       int           `json:"leadInMs,omitempty" minimum:"0" desc:"Silence before the first turn for call setup and greeting."`
	HangupOffsetMs int           `json:"hangupOffsetMs,omitempty" minimum:"0" desc:"Delay between the last turn and hangup."`
}

// VoiceScenario is a qa_voice_scenarios.timeline body (FORGEQA/spec/VOICE-TWOWAY.md).
type VoiceScenario struct {
	ID              string                `json:"id,omitempty" desc:"Scenario id (ULID)."`
	Name            string                `json:"name" desc:"Scenario name."`
	ACIDs           []string              `json:"acIds,omitempty" desc:"Criteria the scenario proves."`
	Route           string                `json:"route" desc:"twoway route destination."`
	Languages       *VoiceLanguages       `json:"languages,omitempty" desc:"Languages of the two parties."`
	Turns           []VoiceTurn           `json:"turns" minItems:"1" desc:"Ordered turns."`
	Expectations    []VoiceExpectation    `json:"expectations,omitempty" desc:"Native twoway expectations."`
	AgentAssertions []VoiceAgentAssertion `json:"agentAssertions,omitempty" desc:"Agent-side assertions."`
	Audio           *VoiceAudio           `json:"audio,omitempty" desc:"Audio settings."`
}

// TwowayTest is one native test of a twoway template.
type TwowayTest struct {
	Name      string          `json:"name" desc:"Unique test name within the template."`
	Source    string          `json:"source" enum:"APP,TRANSCRIPT,STATS,QA,SCORE" desc:"Artifact the test reads."`
	Location  string          `json:"location" desc:"Dot path into the artifact."`
	ValueType string          `json:"valueType,omitempty" enum:"int,int32,int64,string,bool" desc:"Value type; required except for ISNULL and NOTNULL."`
	Operation string          `json:"operation" desc:"Comparison operation. There is no numeric !=."`
	Expected  json.RawMessage `json:"expected,omitempty" desc:"Expected value."`
}

// TwowayForge links a template back to the scenario that produced it.
type TwowayForge struct {
	ScenarioID string            `json:"scenarioId,omitempty" desc:"Scenario id."`
	RunID      string            `json:"runId,omitempty" desc:"Run id."`
	ACMap      map[string]string `json:"acMap,omitempty" desc:"Test name to criterion id."`
}

// TwowayTemplate is a compiled twoway template (FORGEQA/spec/VOICE-TWOWAY.md).
type TwowayTemplate struct {
	Name          string       `json:"name" desc:"Template name."`
	Description   string       `json:"description,omitempty" desc:"What the template checks."`
	AudioFilename string       `json:"audioFilename" desc:"WAV file the call plays."`
	AudioLength   float64      `json:"audioLength,omitempty" minimum:"0" desc:"Length of the audio in seconds."`
	AudioPackets  int          `json:"audioPackets,omitempty" minimum:"0" desc:"Number of 20 ms packets."`
	Tests         []TwowayTest `json:"tests" minItems:"1" desc:"Native tests."`
	Forge         *TwowayForge `json:"forge,omitempty" desc:"Back-reference written by the compiler; twoway ignores it."`
}
