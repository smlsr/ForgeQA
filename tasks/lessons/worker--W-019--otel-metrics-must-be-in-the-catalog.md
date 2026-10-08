---
area: worker
ticket: W-019
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# A metric name that is not in `pkg/util/otel/catalog.go` panics the stage
**Pattern.** The stage recorded `forgeqa_suites_total` and `forgeqa_suite_duration_ms`. `otel.Counter` panics for a name outside the catalog, and the pipeline runner turned the panic into a failed stage in every test (`stage S09 panicked: otel: unknown_metric`).
**Rule.** Before recording a metric, read `pkg/util/otel/catalog.go` and use an existing name with its declared labels (`forgeqa_skill_executions_total{skill_key,status}`, `forgeqa_evidence_bytes_total{kind}`). A new metric belongs in that file, which is not a lock unit of a stage ticket: ask for it in the ticket's blockers instead of inventing one.
**Check.** `grep -n 'otel\.\(Counter\|Histogram\|Gauge\)("' <your package>` lists only names present in the catalog.
