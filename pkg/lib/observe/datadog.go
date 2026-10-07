package observe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// DefaultDatadogURL is the US1 API host.
const DefaultDatadogURL = "https://api.datadoghq.com"

// Datadog reads logs (logs search API) and metrics (metrics query API).
type Datadog struct{ cfg HTTPConfig }

var _ ObservationAdapter = (*Datadog)(nil)

// NewDatadog returns a Datadog adapter. Put DD-API-KEY and DD-APPLICATION-KEY in
// cfg.Headers; they are resolved from secret refs by the caller and never logged.
func NewDatadog(cfg HTTPConfig) *Datadog {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultDatadogURL
	}
	return &Datadog{cfg: cfg}
}

// Source implements ObservationAdapter.
func (*Datadog) Source() Source { return SourceDatadog }

// Fetch implements ObservationAdapter.
func (d *Datadog) Fetch(ctx context.Context, req Request) (Result, error) {
	if req.Kind == KindMetric {
		return d.metrics(ctx, req)
	}
	return d.logs(ctx, req)
}

type ddLogsResponse struct {
	Data []struct {
		Attributes struct {
			Timestamp  string         `json:"timestamp"`
			Message    string         `json:"message"`
			Status     string         `json:"status"`
			Service    string         `json:"service"`
			Host       string         `json:"host"`
			Attributes map[string]any `json:"attributes"`
		} `json:"attributes"`
	} `json:"data"`
}

func (d *Datadog) logs(ctx context.Context, req Request) (Result, error) {
	filter := map[string]string{"query": req.Query}
	if !req.From.IsZero() {
		filter["from"] = req.From.UTC().Format(time.RFC3339Nano)
	}
	if !req.To.IsZero() {
		filter["to"] = req.To.UTC().Format(time.RFC3339Nano)
	}
	page := map[string]int{}
	if req.Limit > 0 {
		page["limit"] = min(req.Limit, 1000)
	}
	payload, err := json.Marshal(map[string]any{"filter": filter, "sort": "timestamp", "page": page})
	if err != nil {
		return Result{}, fmt.Errorf("%w: datadog: %v", ErrRejected, err)
	}
	u, err := d.cfg.endpoint("/api/v2/logs/events/search", nil)
	if err != nil {
		return Result{}, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		return Result{}, fmt.Errorf("%w: datadog: %v", ErrRejected, err)
	}
	hreq.Header.Set("Content-Type", "application/json")
	body, err := d.cfg.do(hreq, SourceDatadog)
	if err != nil {
		return Result{}, err
	}
	var resp ddLogsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return Result{}, fmt.Errorf("%w: datadog: the answer is not JSON: %v", ErrUnreachable, err)
	}
	var res Result
	for _, e := range resp.Data {
		a := e.Attributes
		at, _ := time.Parse(time.RFC3339Nano, a.Timestamp)
		line := newLine(a.Message, at.UTC())
		if !at.IsZero() {
			line.Time = at.UTC()
		}
		if line.Fields == nil {
			line.Fields = map[string]string{}
		}
		flatten("", a.Attributes, line.Fields, 0)
		for k, v := range map[string]string{"status": a.Status, "service": a.Service, "host": a.Host} {
			if v != "" {
				if _, ok := line.Fields[k]; !ok {
					line.Fields[k] = v
				}
			}
		}
		res.Lines = append(res.Lines, line)
	}
	return res, nil
}

type ddMetricsResponse struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Series []struct {
		Expression string       `json:"expression"`
		Scope      string       `json:"scope"`
		Pointlist  [][]*float64 `json:"pointlist"`
	} `json:"series"`
}

func (d *Datadog) metrics(ctx context.Context, req Request) (Result, error) {
	to := req.To
	if to.IsZero() {
		to = time.Now()
	}
	from := req.From
	if from.IsZero() {
		from = to.Add(-time.Hour)
	}
	q := url.Values{"query": {req.Query}, "from": {strconv.FormatInt(from.Unix(), 10)}, "to": {strconv.FormatInt(to.Unix()+1, 10)}}
	body, err := d.cfg.get(ctx, SourceDatadog, "/api/v1/query", q)
	if err != nil {
		return Result{}, err
	}
	var resp ddMetricsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return Result{}, fmt.Errorf("%w: datadog: the answer is not JSON: %v", ErrUnreachable, err)
	}
	if resp.Status != "" && resp.Status != "ok" {
		return Result{}, fmt.Errorf("%w: datadog: %s", ErrRejected, snippet([]byte(resp.Error)))
	}
	var res Result
	for _, s := range resp.Series {
		name := s.Expression
		if s.Scope != "" {
			name += "{" + s.Scope + "}"
		}
		for _, pt := range s.Pointlist {
			if len(pt) != 2 || pt[0] == nil || pt[1] == nil || math.IsNaN(*pt[1]) {
				continue
			}
			res.Samples = append(res.Samples, Sample{Time: time.UnixMilli(int64(*pt[0])).UTC(), Series: name, Value: *pt[1]})
		}
	}
	return res, nil
}
