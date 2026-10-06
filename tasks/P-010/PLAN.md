---
ticket: P-010
prompt: Implement P-010
branch: warp/P-010-FQA-237
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:30
---
# P-010 — Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type catalog, dedupe

## Goal
`pkg/lib/bus` gives every process one CloudEvents envelope, one type catalog (equal to `docs/technical/contracts/BUS_EVENTS.md`), a redacting `Publisher`, an idempotent retrying `Subscriber` and a `FakeBus`; the Dapr components and compose sidecars exist; a dev-only `/v1/_debug/publish` handler publishes through the bus.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestBus_AC1_DebugPublishReachesSubscriberAsCloudEvent` (in-process sidecar double: debug handler → DaprPublisher → Subscriber over HTTP); `TestBus_AC1_ComposeSidecarsAndComponents` (static compose/component checks); `TestBusIntegration_AC1_DebugRoute` (build tag `busintegration`, runs against `make compose-up`) | `go test ./pkg/lib/bus/... -run AC1`, `go test ./cmd/qa-api/handlers/debug -run AC1` | todo |
| AC-2 | `TestBus_AC2_ForbiddenKeyRefusedNothingPublished`, `TestBus_AC2_BearerValueRedacted` | `go test ./pkg/lib/bus/... -run AC2` | todo |
| AC-3 | `TestBus_AC3_UnknownTypeRefused`, `TestBus_AC3_TypesMatchBusEventsDoc` | `go test ./pkg/lib/bus/... -run AC3` | todo |
| AC-4 | `TestBus_AC4_RedeliveryRunsHandlerOnce` | `go test ./pkg/lib/bus/... -run AC4` | todo |
| AC-5 | the whole package: FakeBus, envelope validation, catalog sync, redaction guard, dedupe, retry-then-drop | `go test ./pkg/lib/bus/...` | todo |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/bus/` — `types.go` (consts + `Catalog`), `event.go` (envelope, validation, redaction guard), `publisher.go` (`Publisher`, `DaprPublisher`), `subscriber.go` (`Subscriber`, retry, dedupe, Dapr HTTP routes), `dedupe.go` (`DedupeStore`, memory + SQL), `metrics.go`, `fake.go` (`FakeBus`), `doc.go`, tests
- `cmd/qa-api/handlers/debug/` — `POST /v1/_debug/publish` handler (QA_ENV=dev + platform_admin)
- `cmd/qa-api/routes.go` — append-only shared file: one `registerRoutes` that mounts the debug handler
- `deploy/dapr/components/` — `qa-bus.yaml` (redis streams), `qa-bus.gcp.yaml`, `qa-statestore.yaml`, `config.yaml`
- `deploy/compose/dapr/docker-compose.dapr.yml` — daprd sidecars (qa-api, placeholders qa-worker/qa-poller) + bus probe subscriber; `deploy/compose/docker-compose.yml` include list (append-only)
- `docs/technical/platform/dapr-qa-bus-pub-sub.md`, `docs/technical/contracts/BUS_EVENTS.md` and `CONFIG-KEYS.md` (live contracts seeded from the pack; they are not on `main` yet)
- `go.mod`, `go.sum` — `github.com/dapr/go-sdk` only (ticket-mandated, same precedent as P-004)

## Steps
- [x] 1. Plan committed
- [ ] 2. Live contracts: `BUS_EVENTS.md`, `CONFIG-KEYS.md` seeded + my entries — proves: AC-3 doc sync
- [ ] 3. `types.go`, `event.go`, redaction guard — proves: AC-2, AC-3
- [ ] 4. `publisher.go` (`DaprPublisher` over the go-sdk client) — proves: AC-1 (publish side)
- [ ] 5. `dedupe.go`, `metrics.go`, `subscriber.go` — proves: AC-4, retry-then-drop
- [ ] 6. `fake.go` — proves: AC-5
- [ ] 7. Dapr components, compose sidecars, probe — proves: AC-1 static + integration
- [ ] 8. Debug handler + `routes.go` — proves: AC-1
- [ ] Docs: technical page `docs/technical/platform/dapr-qa-bus-pub-sub.md`
- [ ] Verify: every AC command, `make check`, self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
- `qa_bus_dedupe.event_id` is the primary key, so two consumers of one event would collide. The stored key is `<consumer>:<event id>` and `consumer` keeps the plain name. Existing migration is not edited. Source: ticket "per consumer" + 004.
- `fromStage` in `run.started` is optional: AC-1 publishes the other six keys only. `BUS_EVENTS.md` marks it `fromStage?`. Required keys = the catalog's data (min) column without `?`; a unit test keeps `Catalog` and the table equal.
- Subject defaults to `runId`, `projectId` or `queueId` from the data when the caller leaves it empty; publishing with none of them is an error (envelope requires `subject`).
- Forbidden key check walks nested maps and slices after normalising Data through JSON (so structs and typed slices cannot hide a key). Key regexp from the ticket, case-insensitive substring. Value redaction is `redact.Map`.
- Retry: the handler is called up to 5 times in process (`pkg/util/retry`, exponential backoff), then the delivery is DROPped with an error log and `forgeqa_bus_consumed_total{status="dropped"}`. Shutdown mid-handler releases the dedupe claim and answers RETRY so Dapr redelivers.
- The dedupe claim is taken before the handler runs (insert-or-skip), so concurrent duplicates also run once.
- Subscriber speaks the Dapr programmatic-subscription protocol itself (`GET /dapr/subscribe`, `POST /bus/events/<type>`) over chi. The go-sdk `service/http` package pulls `gorilla/mux`, which `scripts/forbidden.sh` rejects; only the go-sdk `client` package is imported.
- SQL dedupe uses `database/sql` through a one-method interface (`ExecContext`) so the caller passes its GORM `*sql.DB`; no driver is imported here. `pkg/lib/db.WithTenant` is not on `main`; `qa_bus_dedupe` has no tenant column so it does not need it.
- Metrics are an in-package `Metrics` interface with a counter implementation; the OTel meter adapter belongs to the telemetry ticket. Names and labels are the catalog in the ticket.
- `docs/bus.md` named in the ticket is outside the lock list; the api → worker → api/poller sequence diagram lives in the technical page instead.

## Blockers
<!-- filled during build -->

## Re-plans

## Verification

## Review
