---
ticket: P-005
prompt: Implement P-005
branch: warp/P-005-FQA-235
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:15
---
# P-005 — OpenTelemetry helper, collector compose, span budget, metric catalog

## Goal
`pkg/util/otel` is the only way app code creates spans and metrics: OTLP gRPC to the collector, at most 3 spans and 5 allow-listed, redacted attributes per request, module gating, and a `forgeqa_*` metric registry that rejects unknown names and labels. `deploy/otel/` holds the real collector pipeline (OTLP in, Datadog out) and the alert list.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestOtel_AC1_HealthzSpanReachesCollector` | `go test ./pkg/util/otel -run AC1` | pending |
| AC-2 | `TestOtel_AC2_FourthSpanReturnsParentAndLogs` | `go test ./pkg/util/otel -run AC2` | pending |
| AC-3 | `TestOtel_AC3_ModuleGatingAndAttributeAllowList` | `go test ./pkg/util/otel -run AC3` | pending |
| AC-4 | `TestOtel_AC4_UnknownMetricOrLabel` | `go test ./pkg/util/otel -run AC4` | pending |
| AC-5 | `TestOtel_AC5_ForbiddenGateRejectsDatadogTracer` + the package tests | `go test ./pkg/util/otel/... && make forbidden` | pending |
| NFR-1 | `TestOtel_NFR1_FiveAttributesMax` | `go test ./pkg/util/otel -run NFR1` | pending |

## Files (all inside my lock units)
- `pkg/util/otel/` — `Init`, `StartSpan`, `WithBudget`, `RecordFailure`, `Meter`, `Counter`/`Histogram`/`Gauge`, `HTTPMiddleware`, catalog
- `deploy/otel/collector.yaml`, `deploy/otel/monitors.md`
- `docs/technical/platform/opentelemetry-helper-collector-compose-span.md`
- `tasks/P-005/`
- `go.mod`, `go.sum` — OpenTelemetry modules only (ticket mandates them, see Decisions)

## Steps
- [x] 1. Plan committed
- [ ] 2. Catalog + registry + metric handles — proves AC-4
- [ ] 3. Init, gating, sampler, resource — proves AC-3
- [ ] 4. StartSpan, budget, attribute guard, RecordFailure — proves AC-2, NFR-1
- [ ] 5. HTTPMiddleware + OTLP receiver test — proves AC-1
- [ ] 6. Collector config, monitors.md, collector config test
- [ ] 7. AC-5 forbidden gate test, doc.go
- [ ] 8. Technical page
- [ ] 9. Verify: AC commands, `make check`, diff review; RESULT.json; PR

## Decisions
(filled while building)

## Blockers
(filled while building)
