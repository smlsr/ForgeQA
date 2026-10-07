# Datadog monitors

The alerts of FORGEQA/spec/OTEL.md, one monitor each. Metrics are the `forgeqa_*` catalog of
`pkg/util/otel` (OTel meter, exported through the collector). Create them in Datadog from this
list; a threshold change is a change to this file. Notify channel for all of them: `#forge-qa-alerts`.

| # | Monitor | Query (Datadog metric query, `env:prod`) | Threshold | Window |
|---|---|---|---|---|
| 1 | Stage error rate | `sum:forgeqa_stage_duration_ms.count{status:error} by {stage}.as_count() / sum:forgeqa_stage_duration_ms.count{*} by {stage}.as_count()` | > 5 % | 15 min |
| 2 | Manual SLA breach | `sum:forgeqa_manual_sla_breaches_total{*} by {project_id}.as_count()` | > 0 | 5 min |
| 3 | Budget stop | `sum:forgeqa_budget_stops_total{*} by {project_id}.as_count()` | > 0 | 5 min |
| 4 | Bus consumer lag | `sum:forgeqa_bus_published_total{*} by {type}.as_count() - sum:forgeqa_bus_consumed_total{*} by {type}.as_count()` | > 100 | 10 min |
| 5 | Webhook signature failures spike | `sum:forgeqa_webhook_deliveries_total{status:signature_invalid} by {source}.as_count()` | > 10 | 5 min |
| 6 | Integrity failure | `sum:forgeqa_integrity_failures_total{*} by {check}.as_count()` | > 0 | 5 min |

Notes

- Monitor 1 is the "stage error rate" alert named on the P-005 ticket (`stage error rate > 5%/15m`).
- Traces: failed business operations are marked `error_code` with status Error by `otel.RecordFailure` and
  logged at error level on every call. Head sampling (`OTEL_TRACES_SAMPLER_ARG`) can still drop the trace of a
  failure; the error log line and the metrics above are never sampled.
- Never alert on a label that is not in the catalog; the helper rejects it at the call site.
