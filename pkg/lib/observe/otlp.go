package observe

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxOTLPBody = 16 << 20

// OTLPCapture is an OTLP/HTTP receiver that records the spans and metrics the
// system under test emits during a test. It speaks the JSON encoding on
// /v1/traces and /v1/metrics (point the exporter at it with
// OTEL_EXPORTER_OTLP_PROTOCOL=http/json); protobuf bodies are refused with 415.
// Attributes whose name may carry a credential are redacted when read back.
type OTLPCapture struct {
	mu      sync.Mutex
	spans   []Span
	samples []Sample
}

// NewOTLPCapture returns an empty receiver.
func NewOTLPCapture() *OTLPCapture { return &OTLPCapture{} }

// Handler returns the receiver's HTTP handler.
func (o *OTLPCapture) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/traces", o.serve(o.ingestTraces))
	mux.HandleFunc("/v1/metrics", o.serve(o.ingestMetrics))
	return mux
}

func (o *OTLPCapture) serve(ingest func([]byte) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			http.Error(w, "only OTLP/HTTP JSON is supported", http.StatusUnsupportedMediaType)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxOTLPBody))
		if err != nil {
			http.Error(w, "unreadable body", http.StatusBadRequest)
			return
		}
		if err := ingest(body); err != nil {
			http.Error(w, "malformed OTLP JSON", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}
}

// AddSpan records a span directly.
func (o *OTLPCapture) AddSpan(s Span) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.spans = append(o.spans, s)
}

// AddSample records a metric sample directly; Series is the metric name.
func (o *OTLPCapture) AddSample(s Sample) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.samples = append(o.samples, s)
}

// Reset forgets everything recorded.
func (o *OTLPCapture) Reset() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.spans, o.samples = nil, nil
}

type otlpValue struct {
	String *string  `json:"stringValue"`
	Int    any      `json:"intValue"`
	Double *float64 `json:"doubleValue"`
	Bool   *bool    `json:"boolValue"`
}

func (v otlpValue) text() string {
	switch {
	case v.String != nil:
		return *v.String
	case v.Int != nil:
		return anyString(v.Int)
	case v.Double != nil:
		return strconv.FormatFloat(*v.Double, 'f', -1, 64)
	case v.Bool != nil:
		return strconv.FormatBool(*v.Bool)
	}
	return ""
}

func anyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

type otlpAttr struct {
	Key   string    `json:"key"`
	Value otlpValue `json:"value"`
}

func attrMap(attrs []otlpAttr) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		m[a.Key] = a.Value.text()
	}
	return m
}

func nano(v any) time.Time {
	n, err := strconv.ParseInt(anyString(v), 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(0, n).UTC()
}

func (o *OTLPCapture) ingestTraces(body []byte) error {
	var doc struct {
		ResourceSpans []struct {
			Resource   struct{ Attributes []otlpAttr } `json:"resource"`
			ScopeSpans []struct {
				Spans []struct {
					Name       string `json:"name"`
					Start      any    `json:"startTimeUnixNano"`
					End        any    `json:"endTimeUnixNano"`
					Attributes []otlpAttr
					Status     struct {
						Code any `json:"code"`
					} `json:"status"`
				} `json:"spans"`
			} `json:"scopeSpans"`
		} `json:"resourceSpans"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, rs := range doc.ResourceSpans {
		res := attrMap(rs.Resource.Attributes)
		for _, ss := range rs.ScopeSpans {
			for _, sp := range ss.Spans {
				attrs := attrMap(sp.Attributes)
				for k, v := range res {
					if _, ok := attrs[k]; !ok {
						attrs[k] = v
					}
				}
				o.spans = append(o.spans, Span{
					Name: sp.Name, Status: statusName(sp.Status.Code), Start: nano(sp.Start), End: nano(sp.End), Attrs: attrs,
				})
			}
		}
	}
	return nil
}

func statusName(code any) string {
	var s string
	switch x := code.(type) {
	case float64:
		s = strconv.Itoa(int(x))
	case string:
		s = strings.ToUpper(x)
	}
	switch s {
	case "1", "STATUS_CODE_OK":
		return "ok"
	case "2", "STATUS_CODE_ERROR":
		return "error"
	default:
		return "unset"
	}
}

type otlpPoint struct {
	Time  any        `json:"timeUnixNano"`
	AsInt any        `json:"asInt"`
	AsDbl *float64   `json:"asDouble"`
	Attrs []otlpAttr `json:"attributes"`
}

func (o *OTLPCapture) ingestMetrics(body []byte) error {
	var doc struct {
		ResourceMetrics []struct {
			ScopeMetrics []struct {
				Metrics []struct {
					Name string `json:"name"`
					Sum  *struct {
						DataPoints []otlpPoint `json:"dataPoints"`
					} `json:"sum"`
					Gauge *struct {
						DataPoints []otlpPoint `json:"dataPoints"`
					} `json:"gauge"`
				} `json:"metrics"`
			} `json:"scopeMetrics"`
		} `json:"resourceMetrics"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, rm := range doc.ResourceMetrics {
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				var points []otlpPoint
				if m.Sum != nil {
					points = append(points, m.Sum.DataPoints...)
				}
				if m.Gauge != nil {
					points = append(points, m.Gauge.DataPoints...)
				}
				for _, p := range points {
					var v float64
					switch {
					case p.AsDbl != nil:
						v = *p.AsDbl
					default:
						f, err := strconv.ParseFloat(anyString(p.AsInt), 64)
						if err != nil {
							continue
						}
						v = f
					}
					o.samples = append(o.samples, Sample{Time: nano(p.Time), Series: m.Name, Value: v})
				}
			}
		}
	}
	return nil
}

// OTLP is the adapter for the otlp-capture source.
type OTLP struct{ capture *OTLPCapture }

var _ ObservationAdapter = (*OTLP)(nil)

// NewOTLP returns the adapter that reads from c. For trace assertions the query
// is a span name; for metric assertions it is a metric name. Both accept
// "re:<regexp>".
func NewOTLP(c *OTLPCapture) *OTLP { return &OTLP{capture: c} }

// Source implements ObservationAdapter.
func (*OTLP) Source() Source { return SourceOTLPCapture }

// Fetch implements ObservationAdapter.
func (a *OTLP) Fetch(ctx context.Context, req Request) (Result, error) {
	match := func(s string) bool { return s == req.Query }
	if rest, ok := strings.CutPrefix(req.Query, "re:"); ok {
		m, err := lineMatcher("re:" + rest)
		if err != nil {
			return Result{}, err
		}
		match = m
	}
	a.capture.mu.Lock()
	defer a.capture.mu.Unlock()
	var res Result
	if req.Kind == KindMetric {
		for _, s := range a.capture.samples {
			if match(s.Series) {
				res.Samples = append(res.Samples, s)
			}
		}
		return res, ctx.Err()
	}
	for _, s := range a.capture.spans {
		if !match(s.Name) {
			continue
		}
		attrs := make(map[string]string, len(s.Attrs))
		for k, v := range s.Attrs {
			if IsForbiddenAttribute(k) {
				v = redacted
			}
			attrs[k] = v
		}
		s.Attrs = attrs
		res.Spans = append(res.Spans, s)
	}
	return res, ctx.Err()
}
