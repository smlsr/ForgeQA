package observe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Defaults of Options.
const (
	DefaultPollTimeout  = 30 * time.Second
	DefaultPollInterval = time.Second
	DefaultMaxLines     = 200
	DefaultMaxSamples   = 100
	defaultConcurrency  = 4
	redacted            = "[REDACTED]"
)

// Options configures a Verifier.
type Options struct {
	// Adapters are the sources assertions may name; one per Source.
	Adapters []ObservationAdapter
	// Evidence stores excerpts. Without it excerpts are not stored.
	Evidence ports.Evidence
	// Store persists qa_observations rows. Without it nothing is persisted.
	Store Store
	// Clock drives marks and polling. Default is the wall clock.
	Clock clock.Clock
	// Marks holds the named instants windows refer to. Default is a new set.
	Marks *Marks
	// Marker is what log lines and spans must carry; the test action injects it
	// as RunHeader or RunEnv. Default is the run id.
	Marker string
	// Since starts a window that has no FromMark. Zero means unbounded.
	Since time.Time
	// PollTimeout bounds how long an unmatched assertion is retried. Default 30 s;
	// a negative value turns polling off.
	PollTimeout time.Duration
	// PollInterval is the wait between retries. Default 1 s.
	PollInterval time.Duration
	// MaxLines caps the lines or spans of an excerpt. Default 200.
	MaxLines int
	// MaxSamples caps the samples of an excerpt. Default 100.
	MaxSamples int
	// Concurrency is how many assertions run at once. Default 4.
	Concurrency int
}

// Verifier evaluates assertions against their sources.
type Verifier struct {
	opts     Options
	adapters map[Source]ObservationAdapter
}

// New returns a Verifier. Two adapters for one source are an error.
func New(o Options) (*Verifier, error) {
	if o.Clock == nil {
		o.Clock = clock.Real{}
	}
	if o.Marks == nil {
		o.Marks = NewMarks()
	}
	if o.PollTimeout == 0 {
		o.PollTimeout = DefaultPollTimeout
	}
	if o.PollInterval <= 0 {
		o.PollInterval = DefaultPollInterval
	}
	if o.MaxLines <= 0 {
		o.MaxLines = DefaultMaxLines
	}
	if o.MaxSamples <= 0 {
		o.MaxSamples = DefaultMaxSamples
	}
	if o.Concurrency <= 0 {
		o.Concurrency = defaultConcurrency
	}
	v := &Verifier{opts: o, adapters: map[Source]ObservationAdapter{}}
	for _, a := range o.Adapters {
		if a == nil {
			return nil, fmt.Errorf("%w: nil adapter", ports.ErrInvalid)
		}
		if _, dup := v.adapters[a.Source()]; dup {
			return nil, fmt.Errorf("%w: two adapters for source %s", ports.ErrInvalid, a.Source())
		}
		v.adapters[a.Source()] = a
	}
	return v, nil
}

// Marks returns the marks windows resolve against.
func (v *Verifier) Marks() *Marks { return v.opts.Marks }

// Mark records name at the current time and returns that time.
func (v *Verifier) Mark(name string) time.Time {
	t := v.opts.Clock.Now()
	v.opts.Marks.Set(name, t)
	return t
}

type runKey struct{}

// WithRun returns a context that tells Verify which run the observations belong to.
func WithRun(ctx context.Context, r common.Run) context.Context {
	return context.WithValue(ctx, runKey{}, r)
}

// RunFrom returns the run stored by WithRun, or the zero value.
func RunFrom(ctx context.Context) common.Run {
	r, _ := ctx.Value(runKey{}).(common.Run)
	return r
}

// Verify evaluates every assertion and returns one Observation per assertion, in
// order. An assertion that cannot be answered is an unmatched Observation with a
// Hint, never an error. The error reports a cancelled context, a missing run, or
// evidence and store failures (the observations are still returned).
func (v *Verifier) Verify(ctx context.Context, assertions []Assertion) ([]Observation, error) {
	run := RunFrom(ctx)
	if run.ID == "" {
		return nil, fmt.Errorf("%w: observe.WithRun must name the run", ports.ErrInvalid)
	}
	out := make([]Observation, len(assertions))
	for i, a := range assertions {
		out[i] = Observation{
			Observation: common.Observation{
				ID: ids.New(), RunID: run.ID, CaseID: a.CaseID, Kind: string(a.Kind), Source: string(a.Source), Query: redact.String(a.Query),
			},
			ACID: a.ACID,
		}
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
		sem  = make(chan struct{}, v.opts.Concurrency)
	)
	for i := range assertions {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := v.verifyOne(ctx, run, assertions[i], &out[i]); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return out, err
	}
	return out, errors.Join(errs...)
}

func (v *Verifier) verifyOne(ctx context.Context, run common.Run, a Assertion, ob *Observation) error {
	start := v.opts.Clock.Now()
	var persist []error
	defer func() {
		ob.DurationMs = v.opts.Clock.Now().Sub(start).Milliseconds()
	}()
	fail := func(h Hint, format string, args ...any) {
		ob.Hint, ob.Detail = h, redact.String(fmt.Sprintf(format, args...))
	}

	var oc outcome
	switch err := v.answer(ctx, run, a, ob, &oc); {
	case err == nil:
		ob.Matched, ob.Observed, ob.Expected = oc.matched, oc.observed, oc.expected
		if !oc.matched {
			ob.Hint, ob.Detail = oc.hint, redact.String(oc.detail)
		}
	case ctx.Err() != nil:
		fail(HintUnreachable, "cancelled: %v", ctx.Err())
		return nil
	default:
		var ae *answerError
		if errors.As(err, &ae) {
			fail(ae.hint, "%s", ae.msg)
		} else {
			fail(HintUnreachable, "%v", err)
		}
	}

	if v.opts.Evidence != nil && (len(oc.lines) > 0 || len(oc.spans) > 0 || len(oc.samples) > 0) {
		ref, err := v.saveExcerpt(ctx, run, a, ob, oc)
		if err != nil {
			ob.Detail = strings.TrimSpace(ob.Detail + " excerpt not stored: " + redact.String(err.Error()))
			persist = append(persist, fmt.Errorf("observe: store excerpt of %s: %w", ob.ID, err))
		} else {
			ob.Excerpt, ob.ExcerptKey = ref, ref.Key
		}
	}
	if v.opts.Store != nil {
		if err := v.opts.Store.Save(ctx, ob.Observation); err != nil {
			persist = append(persist, fmt.Errorf("observe: save observation %s: %w", ob.ID, err))
		}
	}
	l := log.FromCtx(ctx)
	ev := l.Debug().Str("observation_id", ob.ID).Str("kind", ob.Kind).Str("source", ob.Source).Bool("matched", ob.Matched).Int("attempts", ob.Attempts)
	if ob.Hint != "" {
		ev = ev.Str("hint", string(ob.Hint))
	}
	ev.Msg("observe.assertion")
	return errors.Join(persist...)
}

type answerError struct {
	hint Hint
	msg  string
}

func (e *answerError) Error() string { return string(e.hint) + ": " + e.msg }

func (v *Verifier) answer(ctx context.Context, run common.Run, a Assertion, ob *Observation, oc *outcome) error {
	if err := Validate(a); err != nil {
		return &answerError{HintInvalid, err.Error()}
	}
	ad, ok := v.adapters[a.Source]
	if !ok {
		return &answerError{HintUnconfigured, fmt.Sprintf("no adapter is configured for source %s", a.Source)}
	}
	from, to, err := v.opts.Marks.window(a.Window, v.opts.Since)
	if err != nil {
		return &answerError{HintInvalid, err.Error()}
	}
	marker := ""
	if !a.Uncorrelated && (a.Kind == KindLog || a.Kind == KindTrace) {
		if marker = a.Marker; marker == "" {
			if marker = v.opts.Marker; marker == "" {
				marker = run.ID
			}
		}
	}
	limit := v.opts.MaxLines * 50
	if a.Kind == KindMetric || a.Kind == KindStat {
		limit = v.opts.MaxSamples * 50
	}
	deadline := v.opts.Clock.Now().Add(v.opts.PollTimeout)
	for {
		ob.Attempts++
		req := Request{Kind: a.Kind, Query: a.Query, From: from, To: to, Limit: limit}
		if to.IsZero() {
			req.To = v.opts.Clock.Now()
		}
		res, err := ad.Fetch(ctx, req)
		if err != nil {
			return &answerError{hintFor(err), err.Error()}
		}
		*oc = evaluate(a, res, marker, from, to)
		if oc.matched || a.Expect.Absent || v.opts.PollTimeout < 0 {
			return nil
		}
		if !v.opts.Clock.Now().Add(v.opts.PollInterval).Before(deadline) {
			return nil
		}
		if err := v.opts.Clock.Sleep(ctx, v.opts.PollInterval); err != nil {
			return err
		}
	}
}

func hintFor(err error) Hint {
	switch {
	case errors.Is(err, ErrUnauthorized):
		return HintUnauthorized
	case errors.Is(err, ErrRejected):
		return HintRejected
	default:
		return HintUnreachable
	}
}

type excerptDoc struct {
	Source    string       `json:"source"`
	Query     string       `json:"query"`
	Observed  float64      `json:"observed"`
	Matched   bool         `json:"matched"`
	Truncated int          `json:"truncated,omitempty"`
	Spans     []excerptSpn `json:"spans,omitempty"`
	Samples   []excerptSmp `json:"samples,omitempty"`
}

type excerptSpn struct {
	Name   string            `json:"name"`
	Status string            `json:"status,omitempty"`
	Start  *time.Time        `json:"start,omitempty"`
	End    *time.Time        `json:"end,omitempty"`
	Attrs  map[string]string `json:"attrs,omitempty"`
}

type excerptSmp struct {
	Time   *time.Time `json:"time,omitempty"`
	Series string     `json:"series,omitempty"`
	Value  float64    `json:"value"`
}

func (v *Verifier) saveExcerpt(ctx context.Context, run common.Run, a Assertion, ob *Observation, oc outcome) (common.ArtifactRef, error) {
	var (
		kind, name string
		body       bytes.Buffer
	)
	switch {
	case len(oc.lines) > 0:
		kind, name = "log", "logs/observe-"+ob.ID+".log"
		lines, cut := oc.lines, 0
		if len(lines) > v.opts.MaxLines {
			lines, cut = lines[:v.opts.MaxLines], len(lines)-v.opts.MaxLines
		}
		for _, l := range lines {
			body.WriteString(redact.String(l.Text))
			body.WriteByte('\n')
		}
		if cut > 0 {
			fmt.Fprintf(&body, "# truncated: %d more lines\n", cut)
		}
	case len(oc.spans) > 0:
		kind, name = "trace", "traces/observe-"+ob.ID+".json"
		doc := excerptDoc{Source: string(a.Source), Query: redact.String(a.Query), Observed: ob.Observed, Matched: ob.Matched}
		spans := oc.spans
		if len(spans) > v.opts.MaxLines {
			doc.Truncated, spans = len(spans)-v.opts.MaxLines, spans[:v.opts.MaxLines]
		}
		for _, s := range spans {
			es := excerptSpn{Name: redact.String(s.Name), Status: s.Status, Attrs: map[string]string{}}
			if !s.Start.IsZero() {
				t := s.Start
				es.Start = &t
			}
			if !s.End.IsZero() {
				t := s.End
				es.End = &t
			}
			for k, val := range s.Attrs {
				if IsForbiddenAttribute(k) {
					es.Attrs[k] = redacted
				} else {
					es.Attrs[k] = redact.String(val)
				}
			}
			doc.Spans = append(doc.Spans, es)
		}
		if err := writeJSON(&body, doc); err != nil {
			return common.ArtifactRef{}, err
		}
	default:
		kind, name = "observation", "observations/observe-"+ob.ID+".json"
		doc := excerptDoc{Source: string(a.Source), Query: redact.String(a.Query), Observed: ob.Observed, Matched: ob.Matched}
		samples := oc.samples
		if len(samples) > v.opts.MaxSamples {
			doc.Truncated, samples = len(samples)-v.opts.MaxSamples, samples[len(samples)-v.opts.MaxSamples:]
		}
		for _, s := range samples {
			es := excerptSmp{Series: redact.String(s.Series), Value: s.Value}
			if !s.Time.IsZero() {
				t := s.Time
				es.Time = &t
			}
			doc.Samples = append(doc.Samples, es)
		}
		if err := writeJSON(&body, doc); err != nil {
			return common.ArtifactRef{}, err
		}
	}
	return v.opts.Evidence.Save(ctx, run, kind, name, &body)
}

func writeJSON(buf *bytes.Buffer, v any) error {
	enc := json.NewEncoder(buf)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
