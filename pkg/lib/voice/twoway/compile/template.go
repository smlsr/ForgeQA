package compile

import (
	"encoding/json"
	"fmt"
)

// DSLVersion is written to every template's forge block.
const DSLVersion = "1"

// Sources a test may read. The registry decides which of them exist; these are
// the ones the compiler itself needs to name.
const (
	SourceAPP        = "APP"
	SourceTranscript = "TRANSCRIPT"
	SourceStats      = "STATS"
	SourceQA         = "QA"
	SourceScore      = "SCORE"
)

// Operations of the twoway DSL.
const (
	OpIsNull       = "ISNULL"
	OpNotNull      = "NOTNULL"
	OpEqual        = "="
	OpNotEqual     = "!="
	OpLess         = "<"
	OpGreater      = ">"
	OpLessEqual    = "<="
	OpGreaterEqual = ">="
	OpRange        = "Range"
	OpContains     = "Contains"
	OpNotContains  = "NotContains"
	OpContainsI    = "ContainsI"
	OpNotContainsI = "NotContainsI"
	OpContainsAnyI = "ContainsAnyI"
	OpRegexMatch   = "RegexMatch"
)

// Test is one native test of a template. Expected is always a string; twoway
// parses it by ValueType.
type Test struct {
	Name      string `json:"name"`
	Source    string `json:"source"`
	Location  string `json:"location"`
	ValueType string `json:"valueType"`
	Operation string `json:"operation"`
	Expected  string `json:"expected"`
}

// Participant documents one party of the call. twoway ignores it.
type Participant struct {
	Role     string `json:"role"`
	Language string `json:"language"`
}

// ACMapEntry links a test to the acceptance criteria it proves.
type ACMapEntry struct {
	TestName string   `json:"testName"`
	ACIDs    []string `json:"acIds"`
}

// Forge is the back-reference the compiler writes. twoway ignores unknown
// keys, so the block is always present.
type Forge struct {
	ScenarioID  string       `json:"scenarioId,omitempty"`
	TicketKey   string       `json:"ticketKey,omitempty"`
	RunID       string       `json:"runId,omitempty"`
	DSLVersion  string       `json:"dslVersion,omitempty"`
	GeneratedAt string       `json:"generatedAt,omitempty"`
	ACMap       []ACMapEntry `json:"acMap,omitempty"`
}

// Template mirrors FORGEQA/e2e-spec/template.go plus the documentation keys
// twoway ignores. AudioLength is seconds as the mixer reports it; twoway reads
// an integer, so Lint warns about a fractional value.
type Template struct {
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	AudioFilename string        `json:"audioFilename"`
	AudioLength   float64       `json:"audioLength,omitempty"`
	AudioPackets  int           `json:"audioPackets,omitempty"`
	Participants  []Participant `json:"participants,omitempty"`
	Forge         *Forge        `json:"forge,omitempty"`
	Tests         []Test        `json:"tests"`
}

// Marshal returns the indented JSON twoway reads.
func Marshal(t Template) ([]byte, error) {
	out, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("compile: marshal template %q: %w", t.Name, err)
	}
	return append(out, '\n'), nil
}

// ParseTemplate reads a template file. Unknown keys such as glossary_info are
// ignored, as twoway ignores them.
func ParseTemplate(data []byte) (Template, error) {
	var t Template
	if err := json.Unmarshal(data, &t); err != nil {
		return Template{}, fmt.Errorf("compile: parse template: %w", err)
	}
	return t, nil
}
