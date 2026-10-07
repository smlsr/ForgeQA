---
title: OpenTelemetry helper, collector and span budget
ticket: P-005
audience: technical
related: [P-004, P-001, P-003]
updated: 2026-10-06
---
# OpenTelemetry helper, collector and span budget

Every trace and metric of FORGE-QA leaves a process through one package, `pkg/util/otel`, as OTLP over gRPC to a collector. The collector, not the application, holds the Datadog exporter and its API key. The package turns the rules of `FORGEQA/spec/OTEL.md` into code so they hold for every ticket: at most 3 spans per request or stage, at most 5 attributes per span from a fixed list, module gating, and a metric registry that rejects unknown names and labels. No Datadog SDK is imported anywhere; `make forbidden` fails the build if one is.

## How it works

```mermaid
flowchart LR
  subgraph proc [qa-api, qa-worker, qa-poller]
    code[handlers and stages] --> helper[pkg/util/otel]
    helper -->|spans| tp[SDK tracer provider]
    helper -->|metrics| mp[SDK meter provider]
  end
  tp -->|OTLP gRPC :4317| col[collector]
  mp -->|OTLP gRPC :4317| col
  col -->|deploy/otel/collector.yaml| dd[Datadog]
  col -->|collector.local.yaml, compose| logs[debug exporter log]
```

**Init.** `otel.Init(ctx, "qa-api")` returns `shutdown(ctx)`, which flushes and stops both providers; call it before exit. It builds a resource (`service.name`, `service.version` from `QA_VERSION`, `deployment.environment` from `QA_ENV`), the sampler from `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG`, an OTLP trace exporter with a batch processor, and an OTLP metric reader (15 s). `OTEL_SERVICE_NAME`, when set, wins over the argument. `otel.InitWith(ctx, otel.Options{...})` takes an environment function and in-memory exporters for tests.

**Span budget.**

```mermaid
sequenceDiagram
  participant M as HTTPMiddleware
  participant S as StartSpan
  participant B as spanBudget on ctx
  M->>B: WithBudget(ctx) fresh counter
  M->>S: http.server (1)
  S->>B: count 1
  S->>S: stage or db.tx (2), egress (3)
  S->>B: count 2, 3
  S->>B: 4th call: count 4 > 3
  S-->>M: parent span back, End() is a no-op, debug span_budget_exceeded
```

`StartSpan(ctx, module, name, attrs...)` returns the new context and span. Each request (the middleware), each bus message and each pipeline stage calls `WithBudget(ctx)` once at its root; a context without a budget gets one on the first `StartSpan`. The fourth span of a budget is not created: the caller receives the parent span wrapped so that `defer span.End()` cannot close it, and one debug line `span_budget_exceeded` names the span. Spans of a gated module do not count.

**Attributes.** Only `service.name`, `module`, `tenant_id`, `project_id`, `http.route`, `stage`, `skill_key`, `overall` and `error_code` are kept; any other key (`body`, `authorization`, ...) is dropped with a debug line `span_attribute_dropped`. A span keeps at most 5 distinct keys (`module` is set by `StartSpan` and counts); the sixth is dropped with `span_attribute_budget_exceeded`. String values pass through `redact.String`. Event attributes are dropped, `RecordError` stores only the event name, and a status description is redacted. The filter sits on the span object that `StartSpan` returns, so `span.SetAttributes` is safe to call directly.

**Module gating.** `OTEL_TRACES_ENABLED=false` makes every span a no-op. `OTEL_TRACE_MODULES=api,worker` limits spans to those modules (case-insensitive); empty or `*` means all. A span of a module that is not listed is a no-op span that shares the parent's context, so it never writes to the parent. Metrics are not gated.

**Failures.** `otel.RecordFailure(span, err, code)` sets status Error with `code` as description, sets `error_code`, and writes an error log line `operation_failed` with `error_code` and `trace_id` (the error text is redacted by the logger). The log line is written for every failure; head sampling can still drop the trace of a failure, so alerts use the logs and the `forgeqa_*` metrics, which are never sampled.

**HTTP.** `otel.HTTPMiddleware("api")` is Chi middleware: it continues a `traceparent` header, starts a fresh budget, creates one `http.server` span, and after the handler sets `http.route` to the Chi route template (`/v1/runs/{id}`); an unmatched request gets `unmatched`, never the raw path. A 5xx response marks the span failed with `error_code=http_<status>`. It also records `forgeqa_http_requests_total` and `forgeqa_http_request_ms`, even when the module is gated.

**Metrics.** `otel.Catalog()` lists the instruments of the OTEL.md table (`forgeqa_*`); `TestOtel_CatalogMatchesSpecTable` parses that table and fails when the Go slice and the document differ. `otel.Counter(name).Add(ctx, n, otel.Labels{...})`, `otel.Histogram(name).Record(...)` and `otel.Gauge(name).Set(...)` reject an unknown name, a name of another kind, and a label that is not listed for the metric. Under `go test`, and with `QA_ENV=dev` or `test`, the call panics with the offending name. With `QA_ENV=prod` it writes an error log line (`unknown_metric`, `unknown_metric_label`, `wrong_metric_kind`) and drops the sample. `otel.Meter()` is the raw meter for the rare case no catalog entry fits; do not use it for new metrics without adding them to OTEL.md and the catalog.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `Init(ctx, serviceName) (shutdown func(context.Context) error, err error)` | Reads the environment below. |
| Go | `InitWith(ctx, Options)` | Test seam: `Getenv`, `SpanExporter` (synchronous), `MetricReader`, `Logger`. |
| Go | `StartSpan(ctx, module, name, attrs...) (context.Context, trace.Span)` | Budget, gating, attribute filter. |
| Go | `WithBudget(ctx) context.Context` | New budget at a request, message or stage root. |
| Go | `RecordFailure(span, err, code)` | Status Error, `error_code`, error log. |
| Go | `HTTPMiddleware(module) func(http.Handler) http.Handler` | Chi. |
| Go | `Counter`, `Histogram`, `Gauge`, `Labels`, `Catalog`, `Meter` | Registry-checked metrics. |
| Config | `deploy/otel/collector.yaml` | OTLP in; `memory_limiter`, `attributes/sanitize`, `batch`; exporters `datadog` and `debug`. |
| Config | `deploy/otel/collector.local.yaml` | Same pipeline, `debug` exporter only, no API key. |
| Doc | `deploy/otel/monitors.md` | The six Datadog monitors. |

## Data

No tables and no bus events. Span and metric data are the OTLP payloads described above; resource attributes are `service.name`, `service.version`, `deployment.environment` and the SDK identity.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `OTEL_SERVICE_NAME` | the `Init` argument | every process | no |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` (`host:port` is plain gRPC; `http://` or `https://` URLs are accepted) | every process | no |
| `OTEL_TRACES_ENABLED` | `true` | every process | no |
| `OTEL_TRACE_MODULES` | empty (all modules) | every process | no |
| `OTEL_TRACES_SAMPLER` | `parentbased_always_on` (also `always_on`, `always_off`, `traceidratio`, `parentbased_always_off`, `parentbased_traceidratio`) | every process | no |
| `OTEL_TRACES_SAMPLER_ARG` | `1` (ratio 0 to 1) | samplers with a ratio | no |
| `QA_ENV` | `dev` | resource attribute; `prod` makes metric misuse log instead of panic | no |
| `QA_VERSION` | `dev` | resource attribute `service.version` | no |
| `DD_API_KEY`, `DD_SITE` | none, `datadoghq.com` | collector only (`collector.yaml`) | `DD_API_KEY` |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Collector unreachable | Spans and metrics are dropped after the exporter's retries; the request path is never blocked | warn line `otel_export_error` |
| Invalid sampler name or ratio | `Init` returns an error | Startup fails with the variable name |
| Unknown metric or label (`prod`) | Sample dropped | error line with the name |
| Fourth span in one budget | Parent returned, no span created | debug line `span_budget_exceeded` |
| Attribute not allowed, or sixth attribute | Dropped | debug line with the key |
| Datadog rejects the key | The collector's `datadog` exporter logs the error; the `debug` exporter keeps working | collector log |

## Observability

Log lines: `span_budget_exceeded`, `span_attribute_dropped`, `span_attribute_budget_exceeded` (debug); `operation_failed`, `unknown_metric`, `unknown_metric_label`, `wrong_metric_kind` (error); `otel_export_error` (warn). Metrics: the catalog above; the HTTP middleware feeds `forgeqa_http_requests_total` and `forgeqa_http_request_ms`. Alerts are in `deploy/otel/monitors.md`.

## Run and test locally

```bash
go test ./pkg/util/otel/... -cover        # budget, gating, allow-list, redaction, registry, collector configs
go test ./pkg/util/otel -run AC1 -v       # real OTLP gRPC exporter against an in-process receiver
make forbidden                            # fails on a Datadog tracer import
docker run --rm -v $PWD/deploy/otel/collector.local.yaml:/etc/otelcol/config.yaml:ro \
  -p 4317:4317 otel/opentelemetry-collector-contrib:0.111.0 --config=/etc/otelcol/config.yaml
OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317 OTEL_TRACE_MODULES=api OTEL_TRACES_SAMPLER=always_on ./bin/qa-api
```

The compose service `otel-collector` still mounts the placeholder config; switching its mount to `deploy/otel/collector.local.yaml` and calling `otel.Init` and `otel.HTTPMiddleware("api")` in `cmd/qa-api` are listed in the ticket's blockers (they are outside this ticket's lock units).
