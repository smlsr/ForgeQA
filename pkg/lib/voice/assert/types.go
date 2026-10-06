// Package assert evaluates the agent-side voice assertions of a scenario
// (word error rate, chrF, judge, timing, trend) over the artifacts one twoway
// call produced and merges them with the native results into a VoiceRunResult
// (FORGEQA/spec/VOICE-TWOWAY.md). It imports only the standard library,
// pkg/common and pkg/lib/ports.
package assert

import (
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Party is who spoke: the caller or the agent leg of the call.
type Party string

// Declared Party values.
const (
	PartyCaller Party = "caller"
	PartyAgent  Party = "agent"
)

// Artifact source names (the keys of common.TwowayRunResult.Artifacts).
const (
	SourceTranscript = "TRANSCRIPT"
	SourceStats      = "STATS"
	SourceQA         = "QA"
)

// Assertion kinds (common.VoiceAgentAssertion.Kind).
const (
	KindWER    = "wer"
	KindChrF   = "chrf"
	KindJudge  = "judge"
	KindTiming = "timing"
	KindTrend  = "trend"
)

// Metric names read from STATS and QA by timing assertions and trends.
const (
	MetricTTSTTFA   = "tts_ttfa_ms"
	MetricE2ELat    = "e2e_latency_ms"
	MetricDeadAir   = "dead_air_time"
	targetLatency   = "latency"
	targetWER       = "wer"
	targetOverall   = "overall"
	targetTurns     = "turns"
	targetTurnPref  = "turn:"
	targetTranslate = "translation"
)

// Observation is one transcript element in the shape the assertions read.
// RelMs is the element's timestamp minus the call's answer time.
type Observation struct {
	Index      int    `json:"index"`
	Party      Party  `json:"party"`
	RelMs      int64  `json:"relMs"`
	Text       string `json:"text"`
	Translated string `json:"translated,omitempty"`
	Source     string `json:"source,omitempty"`
	Target     string `json:"target,omitempty"`
}

// Observations is everything the assertions know about one call. Metrics maps
// a STATS or QA field name to its values: one per session that carries it.
type Observations struct {
	CallID     string               `json:"callId,omitempty"`
	AnswerTime time.Time            `json:"answerTime,omitempty"`
	Turns      []Observation        `json:"turns,omitempty"`
	Metrics    map[string][]float64 `json:"metrics,omitempty"`
}

// Artifacts holds the raw bytes of the artifacts a call produced. Empty means
// the artifact never arrived.
type Artifacts struct {
	Transcript []byte
	Stats      []byte
	QA         []byte
}

// PassSummary is what a past pass of the same scenario left behind for trends.
type PassSummary struct {
	WER          float64 `json:"wer"`
	LatencyP95Ms float64 `json:"latencyP95Ms,omitempty"`
}

// Config holds the gates and limits. A zero field takes its default.
type Config struct {
	// WERMax is the gate voice.werMax; default 0.15.
	WERMax float64
	// JudgeMin is the gate voice.judgeMin; default 4.
	JudgeMin float64
	// ChrFMin is the pass mark of a chrf assertion with threshold 0; default 0.5.
	ChrFMin float64
	// WERDrift is the largest tolerated WER increase over the baseline; default 0.05.
	WERDrift float64
	// LatencyDrift is the largest tolerated p95 latency increase as a fraction; default 0.20.
	LatencyDrift float64
	// TrendWindow is how many prior passes form the baseline; default 3.
	TrendWindow int
	// JudgeModel is the logical model the judge calls; default qa-judge.
	JudgeModel string
	// JudgeMaxPairs caps the transcript pairs sent in one judge call; default 20.
	JudgeMaxPairs int
	// JudgeMaxTokens caps the judge completion; default 400.
	JudgeMaxTokens int
}

// DefaultConfig returns the documented defaults.
func DefaultConfig() Config {
	return Config{
		WERMax: 0.15, JudgeMin: 4, ChrFMin: 0.5, WERDrift: 0.05, LatencyDrift: 0.20,
		TrendWindow: 3, JudgeModel: "qa-judge", JudgeMaxPairs: 20, JudgeMaxTokens: 400,
	}
}

func (c Config) withDefaults() Config {
	d := DefaultConfig()
	if c.WERMax <= 0 {
		c.WERMax = d.WERMax
	}
	if c.JudgeMin <= 0 {
		c.JudgeMin = d.JudgeMin
	}
	if c.ChrFMin <= 0 {
		c.ChrFMin = d.ChrFMin
	}
	if c.WERDrift <= 0 {
		c.WERDrift = d.WERDrift
	}
	if c.LatencyDrift <= 0 {
		c.LatencyDrift = d.LatencyDrift
	}
	if c.TrendWindow <= 0 {
		c.TrendWindow = d.TrendWindow
	}
	if c.JudgeModel == "" {
		c.JudgeModel = d.JudgeModel
	}
	if c.JudgeMaxPairs <= 0 {
		c.JudgeMaxPairs = d.JudgeMaxPairs
	}
	if c.JudgeMaxTokens <= 0 {
		c.JudgeMaxTokens = d.JudgeMaxTokens
	}
	return c
}

// Status is the outcome of one assertion.
type Status string

// Declared Status values. Risk is a trend note: it never fails the call.
// Error means the assertion could not be evaluated.
const (
	StatusPass  Status = "pass"
	StatusFail  Status = "fail"
	StatusRisk  Status = "risk"
	StatusError Status = "error"
)

// Note is a machine-readable remark attached to an assertion, for example a
// wer_drift RISK note with the values behind it.
type Note struct {
	Code    string             `json:"code"`
	Message string             `json:"message"`
	Values  map[string]float64 `json:"values,omitempty"`
}

// AssertionResult is the outcome of one agent assertion. Op says how Observed
// was compared with Threshold ("<=" or ">="). Cause explains an Error result.
type AssertionResult struct {
	Kind      string                `json:"kind"`
	Target    string                `json:"target"`
	Status    Status                `json:"status"`
	Observed  float64               `json:"observed"`
	Threshold float64               `json:"threshold"`
	Op        string                `json:"op,omitempty"`
	Evidence  []string              `json:"evidence,omitempty"`
	Reasoning string                `json:"reasoning,omitempty"`
	Notes     []Note                `json:"notes,omitempty"`
	ACIDs     []string              `json:"acIds,omitempty"`
	Cause     common.Classification `json:"cause,omitempty"`
}

// Key is the name an Input.ACMap uses for the assertion: "<kind>:<target>".
func (r AssertionResult) Key() string { return r.Kind + ":" + r.Target }

// RunIDs are the identifiers twoway reported for the call.
type RunIDs struct {
	TransactionID string `json:"transactionId,omitempty"`
	ServerCID     string `json:"serverCid,omitempty"`
	ClientCID     string `json:"clientCid,omitempty"`
}

// ACResult is the merged status of one acceptance criterion.
type ACResult struct {
	ACID     string          `json:"acId"`
	Status   common.AcStatus `json:"status"`
	Evidence []string        `json:"evidence,omitempty"`
}

// Gate is a project threshold checked by the call: voice.werMax or voice.judgeMin.
type Gate struct {
	Name     string  `json:"name"`
	Limit    float64 `json:"limit"`
	Observed float64 `json:"observed"`
	Op       string  `json:"op"`
	Passed   bool    `json:"passed"`
}

// VoiceRunResult is the merged outcome of one voice call: the native twoway
// results, the agent-side assertions, the status of every criterion, the gates
// and why it failed. Classification is empty when nothing failed.
type VoiceRunResult struct {
	ScenarioID     string                `json:"scenarioId,omitempty"`
	Route          string                `json:"route,omitempty"`
	IDs            RunIDs                `json:"ids"`
	WER            float64               `json:"wer"`
	Native         []common.TestResult   `json:"native,omitempty"`
	Agent          []AssertionResult     `json:"agent,omitempty"`
	PerAC          []ACResult            `json:"perAc,omitempty"`
	Gates          []Gate                `json:"gates,omitempty"`
	Classification common.Classification `json:"classification,omitempty"`
	Passed         bool                  `json:"passed"`
}
