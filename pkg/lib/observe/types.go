package observe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// RunHeader is the HTTP header the observability skill adds to a test action so
// that the system under test logs and traces carry the run marker.
const RunHeader = "X-Forge-QA-Run"

// RunEnv is the environment variable that carries the same marker to a process.
const RunEnv = "FORGE_QA_RUN"

// Kind is what an assertion looks at.
type Kind string

// Declared Kind values.
const (
	KindLog    Kind = "log"
	KindMetric Kind = "metric"
	KindStat   Kind = "stat"
	KindTrace  Kind = "trace"
)

// Source is where an assertion reads from.
type Source string

// Declared Source values.
const (
	SourceLoki        Source = "loki"
	SourceDatadog     Source = "datadog"
	SourcePrometheus  Source = "prometheus"
	SourceStdout      Source = "stdout"
	SourceFile        Source = "file"
	SourceOTLPCapture Source = "otlp-capture"
	SourceTwoway      Source = "twoway"
)

// sourceKinds lists the kinds each source can answer.
var sourceKinds = map[Source][]Kind{
	SourceLoki:        {KindLog},
	SourceDatadog:     {KindLog, KindMetric},
	SourcePrometheus:  {KindMetric},
	SourceStdout:      {KindLog},
	SourceFile:        {KindLog},
	SourceOTLPCapture: {KindTrace, KindMetric},
	SourceTwoway:      {KindStat},
}

// Hint tells S10 why an observation did not match.
type Hint string

// Declared Hint values.
const (
	// HintMissing: the source answered and holds nothing for the query.
	HintMissing Hint = "observation_missing"
	// HintUnmet: signal exists but the expectation does not hold.
	HintUnmet Hint = "expectation_unmet"
	// HintUnexpected: an absent expectation found signal.
	HintUnexpected Hint = "unexpected_observation"
	// HintUnreachable: the source could not be reached; the environment is at fault.
	HintUnreachable Hint = "environment_unreachable"
	// HintUnauthorized: the source refused our credentials; the environment is at fault.
	HintUnauthorized Hint = "source_unauthorized"
	// HintRejected: the source rejected the query; the test is at fault.
	HintRejected Hint = "query_rejected"
	// HintUnconfigured: no adapter is registered for the source.
	HintUnconfigured Hint = "source_unconfigured"
	// HintInvalid: the assertion failed validation and no source was queried.
	HintInvalid Hint = "assertion_invalid"
)

// Errors an adapter returns. Verify turns them into hints; they are not
// returned from Verify itself.
var (
	// ErrUnreachable means the source could not be reached or answered with a server error.
	ErrUnreachable = errors.New("observe: source unreachable")
	// ErrUnauthorized means the source refused the credentials.
	ErrUnauthorized = errors.New("observe: source unauthorized")
	// ErrRejected means the source rejected the query.
	ErrRejected = errors.New("observe: query rejected")
	// ErrInvalidAssertion means an assertion failed validation.
	ErrInvalidAssertion = errors.New("observe: invalid assertion")
	// ErrForbiddenAttribute means an assertion names an attribute that may carry a credential.
	ErrForbiddenAttribute = fmt.Errorf("%w: forbidden attribute", ErrInvalidAssertion)
)

// Window selects the time range of an assertion by marks recorded with
// Verifier.Mark. A mark may also be an RFC 3339 time. An empty FromMark starts at
// the Verifier's Since; an empty ToMark ends now.
type Window struct {
	FromMark string `json:"fromMark,omitempty"`
	ToMark   string `json:"toMark,omitempty"`
}

// CountExpect compares the number of matches (the counter delta for metrics).
type CountExpect struct {
	Op string  `json:"op"`
	N  float64 `json:"n"`
}

// ValueExpect compares the latest value of a metric or statistic.
type ValueExpect struct {
	Op string  `json:"op"`
	V  float64 `json:"v"`
}

// PercentileExpect compares the p-th percentile (0 < p <= 100) of the samples of a metric.
type PercentileExpect struct {
	P  float64 `json:"p"`
	Op string  `json:"op"`
	V  float64 `json:"v"`
}

// FieldMatch matches one field of a log line or one attribute of a span: by
// regular expression when Regex is set, by presence when Present is set, and by
// equality otherwise. In JSON a plain string means equality.
type FieldMatch struct {
	Equals  string `json:"equals,omitempty"`
	Regex   string `json:"regex,omitempty"`
	Present bool   `json:"present,omitempty"`
}

// UnmarshalJSON accepts a string or an object.
func (f *FieldMatch) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = FieldMatch{Equals: s}
		return nil
	}
	type plain FieldMatch
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return fmt.Errorf("observe: field match must be a string or an object: %w", err)
	}
	*f = FieldMatch(p)
	return nil
}

// MarshalJSON writes plain equality as a string.
func (f FieldMatch) MarshalJSON() ([]byte, error) {
	if f.Regex == "" && !f.Present {
		return json.Marshal(f.Equals)
	}
	type plain FieldMatch
	return json.Marshal(plain(f))
}

// Expect is what an assertion requires. Every condition that is set must hold.
// Fields restricts which lines or spans count; on its own it requires at least
// one to match.
type Expect struct {
	Present    bool                  `json:"present,omitempty"`
	Absent     bool                  `json:"absent,omitempty"`
	Count      *CountExpect          `json:"count,omitempty"`
	Value      *ValueExpect          `json:"value,omitempty"`
	Percentile *PercentileExpect     `json:"percentile,omitempty"`
	Fields     map[string]FieldMatch `json:"fields,omitempty"`
}

// Assertion is one thing to observe (the ticket's ObservabilityAssertion).
//
// Query is a LogQL, Datadog or PromQL query for those sources, a substring (or
// "re:<regexp>") for stdout and file, a span or metric name for otlp-capture,
// and "STATS|QA|SCORE:<dotted.path>" for twoway.
type Assertion struct {
	Kind   Kind   `json:"kind"`
	Source Source `json:"source"`
	Query  string `json:"query"`
	Window Window `json:"window,omitempty"`
	Expect Expect `json:"expect"`
	ACID   string `json:"acId,omitempty"`
	CaseID string `json:"caseId,omitempty"`
	// Marker overrides the Verifier's marker for this assertion.
	Marker string `json:"marker,omitempty"`
	// Uncorrelated skips marker filtering, for signal the test action cannot tag.
	Uncorrelated bool `json:"uncorrelated,omitempty"`
}

// Observation is the outcome of one assertion.
type Observation struct {
	common.Observation
	ACID string `json:"acId,omitempty"`
	// Observed is the number of matches, or the counter delta, latest value or
	// percentile when the assertion expects one.
	Observed float64 `json:"observed"`
	// Expected restates the expectation in words.
	Expected string `json:"expected,omitempty"`
	// Hint is set when Matched is false.
	Hint     Hint   `json:"hint,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Attempts int    `json:"attempts"`
	// Excerpt is the stored evidence; ExcerptKey is its key.
	Excerpt    common.ArtifactRef `json:"excerpt,omitempty"`
	DurationMs int64              `json:"durationMs,omitempty"`
}

// Request is what an adapter is asked for.
type Request struct {
	Kind  Kind
	Query string
	// From and To bound the window. A zero value means unbounded.
	From, To time.Time
	// Limit caps the number of lines or samples an adapter should return.
	Limit int
}

// LogLine is one log line.
type LogLine struct {
	Time   time.Time
	Text   string
	Fields map[string]string
}

// Sample is one metric or statistic sample.
type Sample struct {
	Time   time.Time
	Series string
	Value  float64
}

// Span is one recorded span.
type Span struct {
	Name   string
	Status string
	Start  time.Time
	End    time.Time
	Attrs  map[string]string
}

// Result is what an adapter found.
type Result struct {
	Lines   []LogLine
	Samples []Sample
	Spans   []Span
}

// ObservationAdapter reads one source. Fetch returns every item that matches the
// query inside the window; marker, field and expectation checks are Verify's job.
// Errors wrap ErrUnreachable, ErrUnauthorized or ErrRejected so Verify can pick a hint.
type ObservationAdapter interface {
	Source() Source
	Fetch(ctx context.Context, req Request) (Result, error)
}

// Store persists qa_observations rows.
type Store interface {
	Save(ctx context.Context, obs common.Observation) error
}
