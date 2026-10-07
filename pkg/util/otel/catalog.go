package otel

// Kind is the OpenTelemetry instrument type of a catalog metric.
type Kind string

// Instrument kinds used by the catalog.
const (
	KindCounter   Kind = "counter"
	KindHistogram Kind = "histogram"
	KindGauge     Kind = "gauge"
)

// Instrument is one row of the metric catalog in OTEL.md.
type Instrument struct {
	Name   string
	Kind   Kind
	Labels []string
}

// catalog mirrors the "Metric catalog" table of OTEL.md, one entry per metric
// name. TestOtel_CatalogMatchesSpecTable fails when the two drift apart.
var catalog = []Instrument{
	{"forgeqa_http_requests_total", KindCounter, []string{"http.route", "status_class"}},
	{"forgeqa_http_request_ms", KindHistogram, []string{"http.route"}},
	{"forgeqa_runs_started_total", KindCounter, []string{"project_id", "mode", "overall"}},
	{"forgeqa_runs_finished_total", KindCounter, []string{"project_id", "mode", "overall"}},
	{"forgeqa_stage_duration_ms", KindHistogram, []string{"stage", "status"}},
	{"forgeqa_stage_cost_usd_micros", KindCounter, []string{"stage", "model"}},
	{"forgeqa_model_tokens_total", KindCounter, []string{"model", "direction"}},
	{"forgeqa_skill_executions_total", KindCounter, []string{"skill_key", "status"}},
	{"forgeqa_skill_duration_ms", KindHistogram, []string{"skill_key"}},
	{"forgeqa_integrity_failures_total", KindCounter, []string{"check"}},
	{"forgeqa_classification_total", KindCounter, []string{"class"}},
	{"forgeqa_manual_queue_depth", KindGauge, []string{"project_id", "state"}},
	{"forgeqa_manual_sla_breaches_total", KindCounter, []string{"project_id"}},
	{"forgeqa_kicked_back_total", KindCounter, []string{"project_id", "reason"}},
	{"forgeqa_clarifications_open", KindGauge, []string{"project_id"}},
	{"forgeqa_bus_published_total", KindCounter, []string{"type"}},
	{"forgeqa_bus_consumed_total", KindCounter, []string{"type"}},
	{"forgeqa_bus_dedupe_hits_total", KindCounter, []string{"type"}},
	{"forgeqa_webhook_deliveries_total", KindCounter, []string{"source", "status"}},
	{"forgeqa_evidence_bytes_total", KindCounter, []string{"kind"}},
	{"forgeqa_budget_stops_total", KindCounter, []string{"project_id"}},
	{"forgeqa_voice_calls_total", KindCounter, []string{"route", "status"}},
	{"forgeqa_voice_wer", KindHistogram, []string{"route"}},
}

// Catalog returns a copy of the metric catalog.
func Catalog() []Instrument {
	out := make([]Instrument, len(catalog))
	for i, in := range catalog {
		out[i] = Instrument{Name: in.Name, Kind: in.Kind, Labels: append([]string(nil), in.Labels...)}
	}
	return out
}
