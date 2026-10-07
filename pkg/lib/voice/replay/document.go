package replay

// DocumentVersion is the replay.json schema version.
const DocumentVersion = 1

// Document is replay.json: everything the HTML page shows, as data, for the
// console's React viewer.
type Document struct {
	Version        int            `json:"version"`
	Scenario       ScenarioInfo   `json:"scenario"`
	IDs            IDs            `json:"ids"`
	Overall        string         `json:"overall"`
	Classification Classification `json:"classification"`
	Verdicts       []Verdict      `json:"verdicts"`
	Audio          AudioInfo      `json:"audio"`
	Timeline       Timeline       `json:"timeline"`
	Turns          []TurnDoc      `json:"turns"`
	Native         []NativeResult `json:"native"`
	Agent          []AgentResult  `json:"agent"`
	Panels         Panels         `json:"panels"`
	Artifacts      []ArtifactLink `json:"artifacts"`
}

// ScenarioInfo names the scenario and the route it ran on.
type ScenarioInfo struct {
	ID    string   `json:"id,omitempty"`
	Name  string   `json:"name"`
	Route string   `json:"route"`
	ACIDs []string `json:"acIds"`
}

// IDs are the identifiers that tie the page to the call and the run.
type IDs struct {
	RunID         string `json:"runId,omitempty"`
	TransactionID string `json:"transactionId"`
	ServerCID     string `json:"serverCid,omitempty"`
	ClientCID     string `json:"clientCid,omitempty"`
}

// Classification says why the run ended as it did.
type Classification struct {
	Class  string `json:"class"`
	Reason string `json:"reason,omitempty"`
}

// Verdict is the outcome for one acceptance criterion.
type Verdict struct {
	ACID   string `json:"acId"`
	Status string `json:"status"`
	Tests  int    `json:"tests"`
	Failed int    `json:"failed"`
}

// AudioInfo describes the two recordings and which channel carries which party.
type AudioInfo struct {
	Input    AudioRef `json:"input"`
	Output   AudioRef `json:"output"`
	Channels Channels `json:"channels"`
}

// AudioRef is one recording; URL is empty when it was not produced.
type AudioRef struct {
	Label      string `json:"label"`
	URL        string `json:"url,omitempty"`
	DurationMs int    `json:"durationMs,omitempty"`
}

// Channels maps parties to stereo channels (L or R).
type Channels struct {
	Caller string `json:"caller"`
	Agent  string `json:"agent"`
}

// Timeline is the call on a millisecond axis from answer.
type Timeline struct {
	DurationMs int            `json:"durationMs"`
	Turns      []TimelineTurn `json:"turns"`
	Overlaps   []Overlap      `json:"overlaps"`
	DTMF       []DTMFMark     `json:"dtmf"`
}

// TimelineTurn is one turn's span on the axis.
type TimelineTurn struct {
	Index   int    `json:"index"`
	Party   string `json:"party"`
	Lang    string `json:"lang,omitempty"`
	StartMs int    `json:"startMs"`
	EndMs   int    `json:"endMs"`
}

// Overlap is the span two turns are heard at the same time.
type Overlap struct {
	StartMs int    `json:"startMs"`
	EndMs   int    `json:"endMs"`
	Turns   [2]int `json:"turns"`
}

// DTMFMark is a keypress sequence at the start of the turn that sent it.
type DTMFMark struct {
	AtMs   int    `json:"atMs"`
	Digits string `json:"digits"`
	Party  string `json:"party"`
	Turn   int    `json:"turn"`
}

// TurnDoc is a turn with its position and displayed WER.
type TurnDoc struct {
	Index int `json:"index"`
	Turn
}

// Panels are the STATS, QA and SCORE summaries.
type Panels struct {
	Stats Panel `json:"stats"`
	QA    Panel `json:"qa"`
	Score Panel `json:"score"`
}

// Panel is one summary. When Produced is false, Message says what to do.
type Panel struct {
	Source   string `json:"source"`
	Produced bool   `json:"produced"`
	Message  string `json:"message,omitempty"`
	Rows     []Row  `json:"rows"`
}

// Row is one labelled value of a panel; Note carries a rationale.
type Row struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Note  string `json:"note,omitempty"`
}

// ArtifactLink is a raw artifact the page links to.
type ArtifactLink struct {
	Source   string `json:"source"`
	URL      string `json:"url,omitempty"`
	Produced bool   `json:"produced"`
}
