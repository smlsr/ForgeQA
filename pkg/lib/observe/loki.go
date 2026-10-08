package observe

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"time"
)

// Loki reads logs with LogQL over the HTTP query_range API.
type Loki struct{ cfg HTTPConfig }

var _ ObservationAdapter = (*Loki)(nil)

// NewLoki returns a Loki adapter. Add an X-Scope-OrgID header in cfg.Headers for a multi-tenant Loki.
func NewLoki(cfg HTTPConfig) *Loki { return &Loki{cfg: cfg} }

// Source implements ObservationAdapter.
func (*Loki) Source() Source { return SourceLoki }

type lokiResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Stream map[string]string `json:"stream"`
			Values [][]string        `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

// Fetch implements ObservationAdapter.
func (l *Loki) Fetch(ctx context.Context, req Request) (Result, error) {
	q := url.Values{"query": {req.Query}, "direction": {"forward"}}
	if !req.From.IsZero() {
		q.Set("start", unixNano(req.From))
	}
	if !req.To.IsZero() {
		q.Set("end", unixNano(req.To))
	}
	if req.Limit > 0 {
		q.Set("limit", strconv.Itoa(req.Limit))
	}
	body, err := l.cfg.get(ctx, SourceLoki, "/loki/api/v1/query_range", q)
	if err != nil {
		return Result{}, err
	}
	var resp lokiResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return Result{}, fmt.Errorf("%w: loki: the answer is not JSON: %v", ErrUnreachable, err)
	}
	var res Result
	for _, s := range resp.Data.Result {
		for _, v := range s.Values {
			if len(v) < 2 {
				continue
			}
			var at time.Time
			if ns, err := strconv.ParseInt(v[0], 10, 64); err == nil {
				at = time.Unix(0, ns).UTC()
			}
			line := newLine(v[1], at)
			if line.Fields == nil {
				line.Fields = map[string]string{}
			}
			for k, val := range s.Stream {
				if _, ok := line.Fields[k]; !ok {
					line.Fields[k] = val
				}
			}
			res.Lines = append(res.Lines, line)
		}
	}
	sort.SliceStable(res.Lines, func(i, j int) bool { return res.Lines[i].Time.Before(res.Lines[j].Time) })
	return res, nil
}
