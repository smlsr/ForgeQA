// Package replay renders a voice call as evidence a reviewer can read and
// listen to: a self-contained HTML page (two-column transcript, timeline,
// audio players, twoway native results, agent assertions, STATS/QA/SCORE
// summaries), a replay.json for the console viewer and a compact markdown
// summary for the Jira comment.
//
// The page loads nothing from outside: its CSS and its one script are inline
// and guarded by a per-render nonce, and the Content-Security-Policy that
// Output.CSP carries allows no other source except the two audio URLs.
package replay

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Evidence keys the replay is stored under.
const (
	EvidenceKeyHTML = "voice/replay.html"
	EvidenceKeyJSON = "voice/replay.json"
)

// Artifact sources a call produces.
const (
	SourceTranscript = "TRANSCRIPT"
	SourceStats      = "STATS"
	SourceQA         = "QA"
	SourceScore      = "SCORE"
)

// Sources lists the artifact sources in display order.
var Sources = []string{SourceTranscript, SourceStats, SourceQA, SourceScore}

// Statuses of a test, assertion or acceptance criterion.
const (
	StatusPass = "pass"
	StatusFail = "fail"
	StatusRisk = "risk"
	StatusSkip = "skipped"
	StatusErr  = "error"
)

// Classifications of a run.
const (
	ClassPass        = "pass"
	ClassProduct     = "product"
	ClassEnvironment = "environment"
)

// Turn is one observed turn of the call, normalized by the artifact ingestion:
// the party comes from the transcript participant, and times are milliseconds
// from the moment the call was answered.
type Turn struct {
	Party        string   `json:"party"`
	Lang         string   `json:"lang,omitempty"`
	Scripted     string   `json:"scripted,omitempty"`
	ASR          string   `json:"asr,omitempty"`
	Translated   string   `json:"translated,omitempty"`
	StartMs      int      `json:"startMs"`
	EndMs        int      `json:"endMs"`
	DTMF         string   `json:"dtmf,omitempty"`
	WER          *float64 `json:"wer,omitempty"`
	QualityFlags []string `json:"qualityFlags,omitempty"`
}

// NativeResult is one test twoway evaluated itself, with the Have: and
// Expected: values parsed from its output.
type NativeResult struct {
	Name     string `json:"name"`
	Source   string `json:"source"`
	Location string `json:"location"`
	Op       string `json:"op"`
	Expected string `json:"expected"`
	Have     string `json:"have,omitempty"`
	Status   string `json:"status"`
	ACID     string `json:"acId,omitempty"`
}

// AgentResult is one assertion the agent evaluated on the same artifacts.
type AgentResult struct {
	Kind      string  `json:"kind"`
	Target    string  `json:"target"`
	Threshold float64 `json:"threshold"`
	Measured  float64 `json:"measured"`
	Status    string  `json:"status"`
	ACID      string  `json:"acId,omitempty"`
	Rationale string  `json:"rationale,omitempty"`
}

// VoiceRunResult is the merged outcome of one voice run.
type VoiceRunResult struct {
	Scenario      common.VoiceScenario `json:"scenario"`
	RunID         string               `json:"runId,omitempty"`
	TransactionID string               `json:"transactionId"`
	ServerCID     string               `json:"serverCid,omitempty"`
	ClientCID     string               `json:"clientCid,omitempty"`
	Turns         []Turn               `json:"turns"`
	Native        []NativeResult       `json:"native,omitempty"`
	Agent         []AgentResult        `json:"agent,omitempty"`
	// Missing names the sources the driver reported as never produced.
	Missing []string `json:"missing,omitempty"`
	// Classification is the caller's verdict class. Empty lets Render derive it.
	Classification string `json:"classification,omitempty"`
}

// Artifact is one raw output of the call. An empty Body means it was not read.
type Artifact struct {
	URL  string `json:"url,omitempty"`
	Body []byte `json:"-"`
}

// Artifacts maps a source name (TRANSCRIPT, STATS, QA, SCORE) to its artifact.
type Artifacts map[string]Artifact

// Audio is one recording the page plays.
type Audio struct {
	URL        string `json:"url,omitempty"`
	DurationMs int    `json:"durationMs,omitempty"`
}

// Options tunes Render and RenderSummary.
type Options struct {
	// Nonce guards the inline style and script. Empty draws 16 random bytes.
	Nonce string
	// ReplayURL is where the summary links the full page.
	ReplayURL string
}

// Output is a rendered replay.
type Output struct {
	// HTML is the self-contained page.
	HTML string
	// ReplayJSON is the document the console's React viewer reads.
	ReplayJSON []byte
	// CSP is the Content-Security-Policy header value to serve the page with.
	CSP string
	// Nonce is the nonce the page was rendered with.
	Nonce string
}
