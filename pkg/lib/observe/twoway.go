package observe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ArtifactOpener returns the JSON artifact of a twoway source ("STATS", "QA" or
// "SCORE") of the current run, for example from the evidence store.
type ArtifactOpener func(ctx context.Context, source string) ([]byte, error)

// Twoway reads one number out of the STATS, QA or SCORE artifacts of a twoway
// voice run. The query is "<SOURCE>:<dotted.path>", for example
// "STATS:e2e_latency_ms" or "SCORE:analysis.csat_score.score". A path segment
// that is a number indexes an array. Booleans read as 1 and 0; numeric strings
// as their number.
type Twoway struct{ open ArtifactOpener }

var _ ObservationAdapter = (*Twoway)(nil)

// NewTwoway returns the adapter for the twoway source.
func NewTwoway(open ArtifactOpener) *Twoway { return &Twoway{open: open} }

// Source implements ObservationAdapter.
func (*Twoway) Source() Source { return SourceTwoway }

// Fetch implements ObservationAdapter. A missing artifact is the environment's
// fault (the bucket object never arrived), so it wraps ErrUnreachable.
func (t *Twoway) Fetch(ctx context.Context, req Request) (Result, error) {
	src, path, ok := strings.Cut(req.Query, ":")
	src = strings.ToUpper(strings.TrimSpace(src))
	if !ok || (src != "STATS" && src != "QA" && src != "SCORE") || strings.TrimSpace(path) == "" {
		return Result{}, fmt.Errorf("%w: twoway query must be STATS|QA|SCORE:<dotted.path>, got %q", ErrRejected, req.Query)
	}
	raw, err := t.open(ctx, src)
	if err != nil {
		return Result{}, fmt.Errorf("%w: twoway: artifact %s is not available: %v", ErrUnreachable, src, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return Result{}, fmt.Errorf("%w: twoway: artifact %s is not JSON: %v", ErrUnreachable, src, err)
	}
	cur := doc
	for _, seg := range strings.Split(strings.TrimSpace(path), ".") {
		switch x := cur.(type) {
		case map[string]any:
			next, ok := x[seg]
			if !ok {
				return Result{}, nil
			}
			cur = next
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(x) {
				return Result{}, nil
			}
			cur = x[i]
		default:
			return Result{}, nil
		}
	}
	v, ok := numeric(cur)
	if !ok {
		return Result{}, fmt.Errorf("%w: twoway: %s:%s is not a number", ErrRejected, src, path)
	}
	return Result{Samples: []Sample{{Series: src + ":" + path, Value: v}}}, nil
}

func numeric(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}
