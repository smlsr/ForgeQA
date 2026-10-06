---
ticket: P-005
prompt: Implement P-005
branch: warp/P-005-FQA-235
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:15
---
# P-005 — OpenTelemetry helper, collector compose, span budget, metric catalog

## Goal
`pkg/util/otel` is the only way app code creates spans and metrics: OTLP gRPC to the collector, at most 3 spans and 5 allow-listed, redacted attributes per request, module gating, and a `forgeqa_*` metric registry that rejects unknown names and labels. `deploy/otel/` holds the real collector pipeline (OTLP in, Datadog out) and the alert list.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestOtel_AC1_HealthzSpanReachesCollector` | `go test ./pkg/util/otel -run AC1` | pass |
| AC-2 | `TestOtel_AC2_FourthSpanReturnsParentAndLogs` | `go test ./pkg/util/otel -run AC2` | pass |
| AC-3 | `TestOtel_AC3_ModuleGatingAndAttributeAllowList` | `go test ./pkg/util/otel -run AC3` | pass |
| AC-4 | `TestOtel_AC4_UnknownMetricOrLabel` | `go test ./pkg/util/otel -run AC4` | pass |
| AC-5 | `TestOtel_AC5_ForbiddenGateRejectsDatadogTracer` + the package tests | `go test ./pkg/util/otel/... && make forbidden` | pass |
| NFR-1 | `TestOtel_NFR1_FiveAttributesMax` | `go test ./pkg/util/otel -run NFR1` | pass |

## Files (all inside my lock units)
- `pkg/util/otel/` — `Init`, `StartSpan`, `WithBudget`, `RecordFailure`, `Meter`, `Counter`/`Histogram`/`Gauge`, `HTTPMiddleware`, catalog
- `deploy/otel/collector.yaml`, `deploy/otel/monitors.md`
- `docs/technical/platform/opentelemetry-helper-collector-compose-span.md`
- `tasks/P-005/`
- `go.mod`, `go.sum` — OpenTelemetry modules only (ticket mandates them, see Decisions)

## Steps
- [x] 1. Plan committed
- [x] 2. Catalog + registry + metric handles — proves AC-4
- [x] 3. Init, gating, sampler, resource — proves AC-3
- [x] 4. StartSpan, budget, attribute guard, RecordFailure — proves AC-2, NFR-1
- [x] 5. HTTPMiddleware + OTLP receiver test — proves AC-1
- [x] 6. Collector config, monitors.md, collector config test
- [x] 7. AC-5 forbidden gate test, doc.go
- [x] 8. Technical page
- [x] 9. Verify: AC commands, `make check`, diff review; RESULT.json; PR

## Decisions
- Pinned `go.opentelemetry.io/otel` v1.34.0: newer lines raise the `go` directive above 1.23.0. go.mod and go.sum are outside the lock list; ticket mandates the modules (ticket > lock list).
- Server span is made with the SDK tracer, not otelhttp: only the route template and the budget are needed.
- `StartSpan` returns `(ctx, span)`; the fourth span returns the parent wrapped so `defer span.End()` is a no-op. A context without a budget gets one on first use; roots call `WithBudget`.
- Attribute guard is a wrapper around the SDK span (not only a StartSpan filter) so direct `span.SetAttributes`, events and `RecordError` are filtered too.
- Registry resolves instruments from the current provider at call time, so a second `Init` (tests) never keeps a stale meter. Panic mode: `go test` or `QA_ENV` dev/test; log-and-drop: `QA_ENV=prod`.
- Collector: `debug` exporter replaces the removed `logging` exporter; two config files because the Datadog exporter requires `DD_API_KEY`.
- `docs/technical/contracts/OTEL.md` is absent; the catalog test falls back to `FORGEQA/spec/OTEL.md`.
- AC-1 proved twice: in-process OTLP receiver in CI, and the pinned collector image locally (log kept in the run artifacts).

## Blockers
- Outside my lock units: call `otel.Init` and `HTTPMiddleware("api")` in `cmd/qa-api`; point the compose collector mount at `deploy/otel/collector.local.yaml`; add `DataDog/datadog-go` to `scripts/forbidden.sh` (`dd-trace-go` is already covered and tested).
- `make check` stops at the frontend step on this runner (Node 22.14 vs jsdom engines); Go gates, docs-check and forbidden are green.

## Verification
- `go test ./pkg/util/otel/... -cover -race`: ok, 93.8 %.
- AC1 to AC5 and NFR1 commands: all ok (see RESULT.json).
- `make fmt-check vet lint test forbidden docs-check`: ok.
- Collector image 0.111.0 `validate` ok for both configs; real run printed the `http.server` span with `http.route=/healthz` and `service.name=qa-api`.

## Review
Self-reviewed the full diff: inside lock units except go.mod/go.sum (recorded), no dead code, errors and logs redacted, no body or header ever on a span.
