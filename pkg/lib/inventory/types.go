package inventory

import (
	"time"
)

// Framework names a test framework.
type Framework string

// Detected frameworks.
const (
	FrameworkGoTest     Framework = "gotest"
	FrameworkVitest     Framework = "vitest"
	FrameworkJest       Framework = "jest"
	FrameworkPlaywright Framework = "playwright"
	FrameworkPytest     Framework = "pytest"
	FrameworkJUnit      Framework = "junit"
	FrameworkCypress    Framework = "cypress"
	FrameworkK6         Framework = "k6"
	FrameworkPromptfoo  Framework = "promptfoo"
	FrameworkNodeTest   Framework = "nodetest"
)

// Kind is the test kind of an entry.
type Kind string

// Entry kinds. They are the kinds the inventory screen filters on.
const (
	KindUnit        Kind = "unit"
	KindIntegration Kind = "integration"
	KindE2E         Kind = "e2e"
	KindAPI         Kind = "api"
	KindContract    Kind = "contract"
	KindPerf        Kind = "perf"
	KindSecurity    Kind = "security"
	KindA11y        Kind = "a11y"
	KindVisual      Kind = "visual"
	KindVoice       Kind = "voice"
	KindAI          Kind = "ai"
)

// Status is the outcome of one earlier run of a test.
type Status string

// Result statuses kept in Entry.LastResults.
const (
	StatusPass    Status = "pass"
	StatusFail    Status = "fail"
	StatusFlaky   Status = "flaky"
	StatusSkipped Status = "skipped"
)

// HistoryWindow is how many earlier runs feed the flake score.
const HistoryWindow = 20

// LastResultsKept is how many recent results an entry carries.
const LastResultsKept = 5

// RunResult is one earlier run of a test.
type RunResult struct {
	RunID  string `json:"runId"`
	Status Status `json:"status"`
}

// Entry is one test.
type Entry struct {
	// ID is "<file>::<name>".
	ID        string    `json:"id"`
	File      string    `json:"file"`
	Name      string    `json:"name"`
	Line      int       `json:"line,omitempty"`
	Framework Framework `json:"framework"`
	Kind      Kind      `json:"kind"`
	Tags      []string  `json:"tags,omitempty"`
	Areas     []string  `json:"areas,omitempty"`
	ACRefs    []string  `json:"acRefs,omitempty"`
	// Ticket is the @ticket annotation of the test or its file.
	Ticket            string      `json:"ticket,omitempty"`
	SymbolsReferenced []string    `json:"symbolsReferenced,omitempty"`
	DurationP50Ms     int64       `json:"durationP50Ms,omitempty"`
	LastResults       []RunResult `json:"lastResults,omitempty"`
	FlakeScore        float64     `json:"flakeScore"`
	// FlakeRisk is set when FlakeScore is above the project's flakeScoreRisk.
	FlakeRisk bool `json:"flakeRisk,omitempty"`
}

// Package is a directory with detected frameworks.
type Package struct {
	Dir        string      `json:"dir"`
	Frameworks []Framework `json:"frameworks"`
}

// Index is the inventory of one commit. It is what the object store caches.
type Index struct {
	ProjectID string `json:"projectId"`
	// Commit is the ref the index was built at.
	Commit string `json:"commit"`
	// BaseCommit is the commit the index was rebuilt from; empty for a full build.
	BaseCommit string    `json:"baseCommit,omitempty"`
	BuiltAt    time.Time `json:"builtAt"`
	Packages   []Package `json:"packages"`
	Entries    []Entry   `json:"entries"`
	// FlakeScoreRisk is the threshold the flags below were computed with.
	FlakeScoreRisk float64 `json:"flakeScoreRisk"`
	// Flaky lists the ids of the entries above FlakeScoreRisk.
	Flaky []string `json:"flaky,omitempty"`
}

// Stats says how a build went.
type Stats struct {
	// Incremental is true when the build started from a cached index.
	Incremental bool
	// Parsed is how many files went through the parser.
	Parsed int
	// Removed is how many cached files were dropped because they were deleted.
	Removed int
	// CacheHit is true when the cache already held the requested commit.
	CacheHit bool
}

// Project identifies the project an index belongs to.
type Project struct {
	ID       string
	TenantID string
}

// Request is one Build call.
type Request struct {
	Project Project
	// Ref is the commit to index.
	Ref string
	// ChangedFiles are the paths that changed since the last indexed commit. Nil
	// asks the builder to ask the SCM for the diff; an empty non-nil slice means
	// nothing changed.
	ChangedFiles []string
	// TicketRef is the ticket of the run; it labels the acceptance criterion
	// references of changed files that carry no @ticket annotation.
	TicketRef string
	// Full forces a rebuild from scratch.
	Full bool
}

// Result is what Build returns.
type Result struct {
	Index Index
	Stats Stats
}

// AreaRule maps paths to an area slug.
type AreaRule struct {
	Slug      string
	PathGlobs []string
}
