package brief

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// SchemaName is the JSON Schema every brief is validated against.
const SchemaName = "code-brief"

// Where a how-to command came from.
const (
	SourceMemory     = "memory"
	SourceDiscovered = "discovered"
	SourceUnknown    = "unknown"
)

// How-to keys, used in HowTo.Sources.
const (
	HowBuild = "build"
	HowRun   = "run"
	HowSeed  = "seed"
	HowTest  = "test"
)

// ErrInvalidBrief means a brief does not satisfy schemas/code-brief.json or
// the rules the schema cannot state.
var ErrInvalidBrief = errors.New("brief: invalid code brief")

// DataStructure is a type, table or message with its fields and users.
type DataStructure struct {
	Name   string   `json:"name"`
	Fields []string `json:"fields,omitempty"`
	UsedBy []string `json:"usedBy,omitempty"`
}

// StepRef is one step of a workflow: a symbol and where it is defined.
type StepRef struct {
	Symbol string `json:"symbol"`
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
}

// Workflow is an ordered path through the code. Steps carries the symbol of
// every StepRef, which is the shape schemas/code-brief.json knows; StepRefs
// carries the file and line.
type Workflow struct {
	Name     string    `json:"name"`
	Steps    []string  `json:"steps,omitempty"`
	StepRefs []StepRef `json:"stepRefs,omitempty"`
	Mermaid  string    `json:"mermaid,omitempty"`
}

// TestRef is an existing test and the criteria it relates to.
type TestRef struct {
	File        string   `json:"file"`
	RelatesToAC []string `json:"relatesToAc,omitempty"`
}

// HowTo says how to build, run, seed and test the system. Sources holds, per
// command, where it came from: memory, discovered or unknown.
type HowTo struct {
	Build   string            `json:"build,omitempty"`
	Run     string            `json:"run,omitempty"`
	Seed    string            `json:"seed,omitempty"`
	Test    string            `json:"test,omitempty"`
	Sources map[string]string `json:"sources,omitempty"`
}

// Command returns the command of a how-to key.
func (h HowTo) Command(key string) string {
	switch key {
	case HowBuild:
		return h.Build
	case HowRun:
		return h.Run
	case HowSeed:
		return h.Seed
	case HowTest:
		return h.Test
	}
	return ""
}

func (h *HowTo) set(key, cmd string) {
	switch key {
	case HowBuild:
		h.Build = cmd
	case HowRun:
		h.Run = cmd
	case HowSeed:
		h.Seed = cmd
	case HowTest:
		h.Test = cmd
	}
}

// HowToKeys lists the how-to keys in display order.
var HowToKeys = []string{HowBuild, HowRun, HowSeed, HowTest}

// Question is an unknown the brief could not settle. Blocks names the step or
// criterion ids that cannot be written without the answer; a question with
// blocks becomes a clarification question.
type Question struct {
	Text   string   `json:"text"`
	Why    string   `json:"why,omitempty"`
	Blocks []string `json:"blocks,omitempty"`
}

// Brief is the S03b CodeBrief. The fields without a comment are those of
// schemas/code-brief.json; the others are additions the schema allows.
type Brief struct {
	EntryPoints    []string        `json:"entryPoints,omitempty"`
	DataStructures []DataStructure `json:"dataStructures,omitempty"`
	Workflows      []Workflow      `json:"workflows,omitempty"`
	Config         []string        `json:"config,omitempty"`
	Integrations   []string        `json:"integrations,omitempty"`
	ExistingTests  []string        `json:"existingTests,omitempty"`
	// ExistingTestRefs adds the criteria each existing test relates to.
	ExistingTestRefs []TestRef `json:"existingTestRefs,omitempty"`
	TestingRisks     []string  `json:"testingRisks,omitempty"`
	HowTo            HowTo     `json:"howTo"`
	Unknowns         []string  `json:"unknowns,omitempty"`
	// UnknownQuestions adds why and blocks to every unknown.
	UnknownQuestions []Question `json:"unknownQuestions,omitempty"`
	// Truncated is set by the worker when a budget stopped the research.
	Truncated bool `json:"truncated,omitempty"`
	// IntegrityNote is set by the worker when the researcher tried to write.
	IntegrityNote string `json:"integrityNote,omitempty"`
	Tokens        int    `json:"tokens,omitempty"`
	WallMs        int64  `json:"wallMs,omitempty"`
}

// Normalize trims the brief, fills the string fields of the live schema from
// the rich ones, and records the source of every how-to command: a command
// without a source is discovered, an empty command is unknown.
func (b *Brief) Normalize() {
	b.EntryPoints = cleanStrings(b.EntryPoints)
	b.Config = cleanStrings(b.Config)
	b.Integrations = cleanStrings(b.Integrations)
	b.TestingRisks = cleanStrings(b.TestingRisks)
	b.Unknowns = cleanStrings(b.Unknowns)
	b.ExistingTests = cleanStrings(b.ExistingTests)
	for i := range b.DataStructures {
		d := &b.DataStructures[i]
		d.Name = strings.TrimSpace(d.Name)
		d.Fields, d.UsedBy = cleanStrings(d.Fields), cleanStrings(d.UsedBy)
	}
	for i := range b.Workflows {
		w := &b.Workflows[i]
		w.Name = strings.TrimSpace(w.Name)
		w.Mermaid = strings.TrimSpace(w.Mermaid)
		if len(w.Steps) == 0 {
			for _, s := range w.StepRefs {
				w.Steps = append(w.Steps, s.Symbol)
			}
		}
	}
	for _, t := range b.ExistingTestRefs {
		if f := strings.TrimSpace(t.File); f != "" && !slices.Contains(b.ExistingTests, f) {
			b.ExistingTests = append(b.ExistingTests, f)
		}
	}
	qs := b.UnknownQuestions[:0:0]
	for _, q := range b.UnknownQuestions {
		q.Text, q.Why = strings.TrimSpace(q.Text), strings.TrimSpace(q.Why)
		q.Blocks = cleanStrings(q.Blocks)
		if q.Text == "" {
			continue
		}
		qs = append(qs, q)
		if !slices.Contains(b.Unknowns, q.Text) {
			b.Unknowns = append(b.Unknowns, q.Text)
		}
	}
	b.UnknownQuestions = qs
	b.normalizeHowTo()
}

func (b *Brief) normalizeHowTo() {
	h := &b.HowTo
	sources := map[string]string{}
	for _, k := range HowToKeys {
		cmd := strings.TrimSpace(h.Command(k))
		h.set(k, cmd)
		src := h.Sources[k]
		switch {
		case cmd == "":
			src = SourceUnknown
		case src != SourceMemory && src != SourceDiscovered:
			src = SourceDiscovered
		}
		sources[k] = src
	}
	h.Sources = sources
}

func cleanStrings(in []string) []string {
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// Validate checks the brief against schemas/code-brief.json and the rules the
// schema cannot state. Call Normalize first.
func (b Brief) Validate() error {
	raw, err := json.Marshal(b)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidBrief, err)
	}
	if err := jsonschema.Validate(SchemaName, raw); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidBrief, err)
	}
	for _, d := range b.DataStructures {
		if d.Name == "" {
			return fmt.Errorf("%w: a data structure has no name", ErrInvalidBrief)
		}
	}
	for _, w := range b.Workflows {
		if w.Name == "" {
			return fmt.Errorf("%w: a workflow has no name", ErrInvalidBrief)
		}
		for _, s := range w.StepRefs {
			if strings.TrimSpace(s.Symbol) == "" {
				return fmt.Errorf("%w: workflow %q has a step without a symbol", ErrInvalidBrief, w.Name)
			}
		}
	}
	for _, t := range b.ExistingTestRefs {
		if strings.TrimSpace(t.File) == "" {
			return fmt.Errorf("%w: an existing test has no file", ErrInvalidBrief)
		}
	}
	for _, k := range HowToKeys {
		if s := b.HowTo.Sources[k]; s != "" && s != SourceMemory && s != SourceDiscovered && s != SourceUnknown {
			return fmt.Errorf("%w: howTo source of %s is %q, want memory, discovered or unknown", ErrInvalidBrief, k, s)
		}
	}
	return nil
}

// BlockingQuestions returns the unknowns that block a step, in order.
func (b Brief) BlockingQuestions() []Question {
	var out []Question
	for _, q := range b.UnknownQuestions {
		if len(q.Blocks) > 0 {
			out = append(out, q)
		}
	}
	return out
}
