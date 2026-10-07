package observe

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Prometheus reads metrics with PromQL.
type Prometheus struct {
	cfg     HTTPConfig
	instant bool
	step    time.Duration
}

var _ ObservationAdapter = (*Prometheus)(nil)

// PrometheusOptions tunes the adapter.
type PrometheusOptions struct {
	// Instant asks for the value at the start and at the end of the window with
	// two instant queries instead of one range query. Use it for a counter that
	// may not have a sample inside a short window.
	Instant bool
	// Step is the range query resolution. Default 1 s.
	Step time.Duration
}

// NewPrometheus returns a Prometheus adapter.
func NewPrometheus(cfg HTTPConfig, o PrometheusOptions) *Prometheus {
	if o.Step <= 0 {
		o.Step = time.Second
	}
	return &Prometheus{cfg: cfg, instant: o.Instant, step: o.Step}
}

// Source implements ObservationAdapter.
func (*Prometheus) Source() Source { return SourcePrometheus }

type promResponse struct {
	Status    string `json:"status"`
	ErrorType string `json:"errorType"`
	Error     string `json:"error"`
	Data      struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
			Values [][]any           `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

// Fetch implements ObservationAdapter.
func (p *Prometheus) Fetch(ctx context.Context, req Request) (Result, error) {
	if req.To.IsZero() {
		req.To = time.Now()
	}
	if req.From.IsZero() {
		req.From = req.To.Add(-time.Minute)
	}
	var res Result
	if p.instant {
		for _, at := range []time.Time{req.From, req.To} {
			q := url.Values{"query": {req.Query}, "time": {promTime(at)}}
			s, err := p.query(ctx, "/api/v1/query", q)
			if err != nil {
				return Result{}, err
			}
			res.Samples = append(res.Samples, s...)
		}
		return res, nil
	}
	q := url.Values{"query": {req.Query}, "start": {promTime(req.From)}, "end": {promTime(req.To)}, "step": {strconv.FormatFloat(p.step.Seconds(), 'f', -1, 64)}}
	s, err := p.query(ctx, "/api/v1/query_range", q)
	if err != nil {
		return Result{}, err
	}
	res.Samples = s
	return res, nil
}

func (p *Prometheus) query(ctx context.Context, path string, q url.Values) ([]Sample, error) {
	body, err := p.cfg.get(ctx, SourcePrometheus, path, q)
	if err != nil {
		return nil, err
	}
	var resp promResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("%w: prometheus: the answer is not JSON: %v", ErrUnreachable, err)
	}
	if resp.Status != "success" {
		return nil, fmt.Errorf("%w: prometheus: %s: %s", ErrRejected, resp.ErrorType, snippet([]byte(resp.Error)))
	}
	var out []Sample
	for _, r := range resp.Data.Result {
		series := seriesName(r.Metric)
		points := r.Values
		if len(r.Value) == 2 {
			points = append(points, r.Value)
		}
		for _, pt := range points {
			if s, ok := promSample(series, pt); ok {
				out = append(out, s)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out, nil
}

func promSample(series string, pt []any) (Sample, bool) {
	if len(pt) != 2 {
		return Sample{}, false
	}
	ts, ok := pt[0].(float64)
	if !ok {
		return Sample{}, false
	}
	raw, ok := pt[1].(string)
	if !ok {
		return Sample{}, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return Sample{}, false
	}
	sec, frac := math.Modf(ts)
	return Sample{Time: time.Unix(int64(sec), int64(frac*1e9)).UTC(), Series: series, Value: v}, true
}

func promTime(t time.Time) string {
	return strconv.FormatFloat(float64(t.UnixNano())/1e9, 'f', 3, 64)
}

func seriesName(labels map[string]string) string {
	name := labels["__name__"]
	keys := make([]string, 0, len(labels))
	for k := range labels {
		if k != "__name__" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%q", k, labels[k]))
	}
	if len(parts) == 0 {
		return name
	}
	return name + "{" + strings.Join(parts, ",") + "}"
}
