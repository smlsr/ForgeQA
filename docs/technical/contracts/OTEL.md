# OpenTelemetry

SDK in-process → OTLP gRPC `OTEL_EXPORTER_OTLP_ENDPOINT` (default `localhost:4317`) → collector → Datadog exporter.

Do **not** use Datadog APM SDK or DogStatsD in app code.

## Span budget

Max **3 spans per request**:

1. `http.server` (middleware)
2. `pipeline.stage` OR `db.tx` (not both unless needed — prefer stage)
3. `egress` (Jira/Bitbucket/model) if any

No DB auto-instrument. No request/response bodies on spans.

## Attributes (≤5, low cardinality)

`service.name`, `module`, `tenant_id`, `project_id`, `http.route` (template not raw query).

## zerolog

Every line: `service`, `module`, `req_id`. Errors: 100% of business failures. Filter at collector.

Env:

```
OTEL_SERVICE_NAME=qa-api
OTEL_EXPORTER_OTLP_ENDPOINT=otel-collector:4317
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
```

## Metric catalog (`forgeqa_*`, OTel meter; labels from the ≤5 low-cardinality set + the ones listed)
| name | type | labels |
|---|---|---|
| forgeqa_http_requests_total | counter | http.route, status_class |
| forgeqa_http_request_ms | histogram | http.route |
| forgeqa_runs_started_total / finished_total | counter | project_id, mode, overall |
| forgeqa_stage_duration_ms | histogram | stage, status |
| forgeqa_stage_cost_usd_micros | counter | stage, model |
| forgeqa_model_tokens_total | counter | model, direction(in|out) |
| forgeqa_skill_executions_total | counter | skill_key, status |
| forgeqa_skill_duration_ms | histogram | skill_key |
| forgeqa_integrity_failures_total | counter | check |
| forgeqa_classification_total | counter | class |
| forgeqa_manual_queue_depth | gauge | project_id, state |
| forgeqa_manual_sla_breaches_total | counter | project_id |
| forgeqa_kicked_back_total | counter | project_id, reason |
| forgeqa_clarifications_open | gauge | project_id |
| forgeqa_bus_published_total / consumed_total / dedupe_hits_total | counter | type |
| forgeqa_webhook_deliveries_total | counter | source, status |
| forgeqa_evidence_bytes_total | counter | kind |
| forgeqa_budget_stops_total | counter | project_id |
| forgeqa_voice_calls_total | counter | route, status |
| forgeqa_voice_wer | histogram | route |
Alerts (Datadog monitors, documented in deploy/otel/monitors.md): stage error rate > 5 %/15 min,
manual SLA breach, budget stop, bus consumer lag, webhook signature failures spike, integrity failure.
