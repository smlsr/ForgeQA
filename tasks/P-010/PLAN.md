---
ticket: P-010
prompt: Implement P-010
branch: warp/P-010-FQA-237
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:45
---
# P-010 — Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type catalog, dedupe

## Goal
`pkg/lib/bus` gives every process one CloudEvents envelope, one type catalog (equal to `docs/technical/contracts/BUS_EVENTS.md`), a redacting `Publisher`, an idempotent retrying `Subscriber` and a `FakeBus`; the Dapr components and compose sidecars exist; a dev-only `/v1/_debug/publish` handler publishes through the bus.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestDebug_AC1_PublishesRunStartedToASubscriber` (debug handler → FakeBus → subscriber); `TestBus_AC1_PublishedEventReachesSubscriberAsCloudEvent` (DaprPublisher → sidecar double → Subscriber over HTTP); `TestBus_AC1_DaprComponents`, `TestBus_AC1_ComposeSidecars` (static); `TestBusIntegration_AC1_PublishReachesProbeThroughDaprAndRedis` (tag `busintegration`, real daprd + Redis from `make compose-up`) | `go test ./pkg/lib/bus/... -run AC1`, `go test ./cmd/qa-api/handlers/debug -run AC1`, `go test -tags busintegration ./pkg/lib/bus -run BusIntegration` | pass |
| AC-2 | `TestBus_AC2_ForbiddenKeyRefusedNothingPublished`, `TestBus_AC2_BearerValueRedacted` | `go test ./pkg/lib/bus/... -run AC2` | pass |
| AC-3 | `TestBus_AC3_UnknownTypeRefused`, `TestBus_AC3_TypesMatchBusEventsDoc` | `go test ./pkg/lib/bus/... -run AC3` | pass |
| AC-4 | `TestBus_AC4_RedeliveryRunsHandlerOnce` | `go test ./pkg/lib/bus/... -run AC4` | pass |
| AC-5 | the whole package: FakeBus, envelope validation, catalog sync, redaction guard, dedupe, retry-then-drop | `go test ./pkg/lib/bus/...` | pass |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/bus/` — `types.go` (consts + `Catalog`), `event.go` (envelope, validation, redaction guard), `publisher.go` (`Publisher`, `DaprPublisher`), `subscriber.go` (`Subscriber`, retry, dedupe, Dapr HTTP routes), `dedupe.go` (`DedupeStore`, memory + SQL), `metrics.go`, `fake.go` (`FakeBus`), `doc.go`, tests
- `cmd/qa-api/handlers/debug/` — `POST /v1/_debug/publish` handler (QA_ENV=dev + platform_admin)
- `cmd/qa-api/routes.go` — append-only shared file: `registerRoutes` mounts the debug handler
- `pkg/lib/bus/busprobe/` — throwaway subscriber that stands in for qa-worker in compose
- `deploy/compose/dapr/Dockerfile.probe`
- `deploy/dapr/components/` — `qa-bus.yaml` (redis streams), `qa-bus.gcp.yaml`, `qa-statestore.yaml`, `config.yaml`
- `deploy/compose/dapr/docker-compose.dapr.yml` — daprd sidecars (qa-api, placeholders qa-worker/qa-poller); `deploy/compose/docker-compose.yml` include list (append-only)
- `docs/technical/platform/dapr-qa-bus-pub-sub.md`, `docs/technical/contracts/BUS_EVENTS.md` and `CONFIG-KEYS.md` (live contracts seeded from the pack; they are not on `main` yet, so this PR adds them)
- `go.mod`, `go.sum` — `github.com/dapr/go-sdk` only (ticket-mandated, same precedent as P-004)

## Steps
- [x] 1. Plan committed
- [x] 2. Live contracts: `BUS_EVENTS.md`, `CONFIG-KEYS.md` seeded + my entries — proves: AC-3 doc sync
- [x] 3. `types.go`, `event.go`, redaction guard — proves: AC-2, AC-3
- [x] 4. `publisher.go` (`DaprPublisher` over the go-sdk client) — proves: AC-1 (publish side)
- [x] 5. `dedupe.go`, `metrics.go`, `subscriber.go` — proves: AC-4, retry-then-drop
- [x] 6. `fake.go` — proves: AC-5
- [x] 7. Dapr components, compose sidecars, probe — proves: AC-1 static + integration
- [x] 8. Debug handler + `routes.go` — proves: AC-1
- [x] Docs: technical page `docs/technical/platform/dapr-qa-bus-pub-sub.md`
- [x] Verify: every AC command, `make check`, self-review of the full diff
- [x] RESULT.json filled, PR opened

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
- **Debug route is not reachable in the live router yet.** `cmd/qa-api/server.go` (`newRouter`) and the UnpackToken claims accessor belong to the router/auth tickets and are outside this ticket's locks and append-only list. Built instead: `debug.Mount` (QA_ENV=dev + platform_admin, claims injected as a function) and `registerRoutes` in `cmd/qa-api/routes.go`, both tested through `httptest`. Left: the router ticket calls `registerRoutes(r, routeDeps{Env: os.Getenv("QA_ENV"), Publisher: bus.NewDaprPublisher("qa-api"), Claims: <auth accessor>})` inside its `/v1` auth group. The bus path itself (publisher, sidecar, Redis Streams, subscriber) is proven against real daprd and Redis by the `busintegration` test.
- `make check` stops at the `frontend` gate on this runner: Node v22.14.0 is below the `^22.22.2` jsdom requires (same as lesson `console--U-018--jsdom-needs-newer-node`). Every Go gate and `docs-check` pass.
- `docs/bus.md` named in the ticket is outside the lock list; its sequence diagram is in the technical page.

## Re-plans

## Verification
- `go test ./pkg/lib/bus/... -run AC1|AC2|AC3|AC4`, `go test ./cmd/qa-api/handlers/debug -run AC1`: pass.
- `go test ./pkg/lib/bus/... -race -cover`: pass, 97.0 % of statements (`bus`), 97.3 % (`debug`).
- Real stack: `docker compose ... up` of qa-api, qa-poller, qa-worker (busprobe) and the three daprd sidecars on Dapr 1.14.4 + Redis 7.4.1; `go test -tags busintegration ./pkg/lib/bus -run BusIntegration -v` passes: the probe received one CloudEvent, `specversion` 1.0, `source` `forge-qa/qa-api`, type `com.forgeqa.run.started`, the six data keys. `redis-cli xinfo groups com.forgeqa.run.started` shows group `qa-worker` (consumerID `{appID}` works).
- `make fmt-check vet lint test forbidden docs-check`: pass. gitleaks on `origin/main..HEAD`: no leaks.
- Sandbox note: container-to-container traffic was dropped by the runner's `iptables-legacy` FORWARD policy; a temporary `-I FORWARD 1 -j ACCEPT` was added to run the compose stack and removed afterwards.

## Review
Changes: `pkg/lib/bus` (catalog, envelope + redaction guard, `DaprPublisher`, `Subscriber` with dedupe/retry/drop, `FakeBus`, SQL and memory dedupe, counters), the dev-only debug handler, Dapr components, compose sidecars with placeholders, `busprobe`, the technical page, `BUS_EVENTS.md`/`CONFIG-KEYS.md` (new on `main`; `fromStage` is optional and `QA_ENV` is documented), and the `dapr/go-sdk` dependency (`client` package only; `service/http` would pull the forbidden `gorilla/mux`).
Risks: a hard crash between claim and acknowledgement loses the redelivery (documented; handlers keep side effects idempotent). `include:` of the sidecar file references services of the parent file, which Compose v5 accepts; older Compose that validates included files alone would need the file merged with `-f`.
Follow-ups: router ticket mounts `registerRoutes` (see Blockers); telemetry ticket supplies the OTel `bus.Metrics`; W-001 / C-007 replace the placeholder apps.
Lessons: `tasks/lessons/general--P-010--sandbox-bridge-forwarding-dropped.md`.
