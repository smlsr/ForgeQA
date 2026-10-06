---
title: Dapr qa-bus pub/sub
ticket: P-010
audience: technical
related: [P-003, P-004, P-006, P-018]
updated: 2026-10-06
---
# Dapr qa-bus pub/sub

`qa-api`, `qa-worker` and `qa-poller` talk to each other only through the Dapr pub/sub component `qa-bus`. Every message is a CloudEvents 1.0 envelope whose type comes from one catalog, `pkg/lib/bus/types.go`, which a test keeps equal to [`BUS_EVENTS.md`](../contracts/BUS_EVENTS.md). `pkg/lib/bus` is the only code that publishes or consumes: it builds and validates the envelope, strips secrets, dedupes redeliveries and retries failing handlers. Delivery is at-least-once; the consumer makes it effectively once.

## How it works

```mermaid
sequenceDiagram
  participant API as qa-api
  participant D1 as daprd (qa-api)
  participant R as qa-bus (Redis Streams / GCP Pub/Sub)
  participant D2 as daprd (qa-worker)
  participant W as qa-worker
  participant DB as qa_bus_dedupe
  API->>API: Publisher.Publish(run.started)
  Note over API: catalog + required keys + forbidden-key guard + redact
  API->>D1: PublishEvent(qa-bus, topic = type, CloudEvent)
  D1->>R: append to topic com.forgeqa.run.started
  R-->>D2: deliver (consumer group = app-id)
  D2->>W: POST /bus/events/com.forgeqa.run.started
  W->>DB: claim (qa-worker, event id)
  alt first delivery
    W->>W: handler (up to 5 attempts, backoff)
    W-->>D2: {"status":"SUCCESS"}
  else redelivery
    W-->>D2: {"status":"SUCCESS"} (handler not run, dedupe hit)
  end
  W->>D2: Publisher.Publish(stage.completed)
  D2->>R: topic com.forgeqa.stage.completed
  R-->>API: deliver (SSE fan-out); the poller consumes run.finished
```

**Topics equal type names.** A subscription is programmatic: the app answers `GET /dapr/subscribe` with one entry per registered type (`pubsubname` from `QA_BUS_COMPONENT`, `topic` = type, route `/bus/events/<type>`). Dapr then posts each event to that route. The subscription server is the app's health port (8081 for the worker, 8082 for the poller).

**Envelope.** `Publisher.Publish(ctx, Event{Type, Subject, Data})` builds `specversion` 1.0, `id` (ULID), `source` `forge-qa/<cmd>`, `type`, `subject`, `time` (UTC) and `datacontenttype` `application/json`. An empty subject becomes `runId`, `projectId` or `queueId` from the data, in that order. `DaprPublisher` sends it through the go-sdk gRPC client (`DAPR_GRPC_PORT`) with content type `application/cloudevents+json`, so the sidecar passes the envelope through unchanged. The sidecar connection opens on the first publish, so a process can start before its sidecar.

**What `Publish` refuses**, before anything leaves the process:

| Input | Result |
|---|---|
| a type that is not in `Catalog` | `bus: unknown type` |
| a data key missing from the type's required list | `bus: missing data key` |
| no subject and none derivable | `bus: missing subject` |
| data that is not a JSON object | `bus: invalid data` |
| any key, at any depth, matching `authorization`, `secret`, `token`, `prompt`, `completion` or `bytes` (case-insensitive substring) | `bus: forbidden key` |

Data is round-tripped through JSON first, so a struct field or a typed slice cannot hide a key. What survives is passed through `redact.Map`: a Bearer token, JWT or card number in a value is masked (`Bearer ***`) and the event still goes out. The refused key's path (never its value) is logged at warn level.

**Consuming.** `Subscriber.Handle(type, handler)` registers one handler per type (the type must be in the catalog). `Subscriber.Deliver` does this for every delivery:

1. No handler for the type: `DROP`, error log.
2. Claim `(consumer, event id)` in `qa_bus_dedupe`. Claim fails (database down): `RETRY`, so Dapr redelivers.
3. Already claimed: `SUCCESS` without running the handler; `forgeqa_bus_dedupe_hits_total` and `forgeqa_bus_consumed_total{status="deduped"}` go up.
4. Run the handler, up to 5 attempts with exponential backoff (200 ms, doubling, capped at 5 s, jittered; `pkg/util/retry`). A panic counts as an error.
5. Success: `SUCCESS`. All attempts failed: `DROP`, error log with event id and type (never the data), `forgeqa_bus_consumed_total{status="dropped"}`. If the context ends while the handler runs (shutdown), the claim is released and the answer is `RETRY`, so a stopping process never loses an event.

A malformed delivery (not a CloudEvent, wrong `specversion`, type different from the route) is answered `DROP`.

**Dedupe table.** `qa_bus_dedupe(event_id PK, consumer, seen_at)` comes from migration 004. Because the primary key is the event id alone, the stored `event_id` is `<consumer>:<event id>`; two consumers of one event each get a row, and `consumer` holds the plain name. `Subscriber.RunSweeper(ctx, interval)` deletes rows older than 7 days. `SQLDedupe` works over any `ExecContext` (give it the `*sql.DB` under the service's GORM handle); `MemoryDedupe` is the in-memory one.

**FakeBus.** `bus.NewFakeBus(cmd)` is a `Publisher` that applies the same validation and redaction, records every event (`Events`, `EventsOfType`) and delivers synchronously to consumers registered with `Subscribe(consumer, type, handler)` through a real `Subscriber` with its own dedupe store. `Redeliver(ctx, id)` plays an at-least-once redelivery; `Acks(id)` returns each consumer's last answer; `Metrics` holds the counters. A refused event is not recorded. Retry waits use a fake clock, so a failing handler costs no time.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `bus.Publisher`, `bus.DaprPublisher`, `bus.FakeBus` | `Publish(ctx, Event) error` |
| Go | `bus.Subscriber` | `Handle`, `Deliver`, `Routes`, `Sweep`, `RunSweeper` |
| Go | `bus.Catalog`, `bus.Type*` | publishers, subscribers, required and optional data keys per type |
| Go | `bus.DedupeStore` | `Claim`, `Release`, `Sweep`; `SQLDedupe`, `MemoryDedupe` |
| Go | `bus.Metrics`, `bus.Counters` | in-memory counters; the OTel meter adapter plugs in behind `Metrics` |
| HTTP (app side) | `GET /dapr/subscribe`, `POST /bus/events/{type}` | Dapr programmatic subscription protocol |
| HTTP (dev only) | `POST /v1/_debug/publish` | body `{"type","subject"?,"data"}`; 202 on success; `QA_ENV=dev` and `platform_admin`; mounted by `registerRoutes` in `cmd/qa-api/routes.go` |
| Bus events | all of [`BUS_EVENTS.md`](../contracts/BUS_EVENTS.md) | constants in `types.go` |

The debug route answers 401 without claims, 403 without `platform_admin`, 400 with a code (`unknown_type`, `forbidden_key`, `missing_key`, `missing_subject`, `invalid_data`, `invalid_body`) for an event the publisher refuses, and 502 `bus_unavailable` when the sidecar fails (the transport error is not echoed).

## Data

`qa_bus_dedupe` (migration 004, [`SCHEMA-ADDENDUM.md`](../contracts/SCHEMA-ADDENDUM.md)). Event data carries ids and object keys only; see the do-not-publish list in `BUS_EVENTS.md`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_BUS_COMPONENT` | `qa-bus` | all | no |
| `DAPR_HTTP_PORT` | 3500 | all | no |
| `DAPR_GRPC_PORT` | 50001 | all (the go-sdk client reads it) | no |
| `QA_ENV` | `prod` | all (`dev` mounts the debug route) | no |
| `QA_PROBE_TYPES` | `com.forgeqa.run.started` | busprobe only | no |
| `QA_BUS_COMPONENT_FILE` | `../../dapr/components/qa-bus.yaml` | compose only: which component file the sidecars mount | no |

Components are in `deploy/dapr/components/`:

- `qa-bus.yaml`: `pubsub.redis` (Redis Streams) at `redis:6379`, `enableTLS` false, `consumerID` `{appID}` so each app is its own consumer group (every app sees every event; replicas of one app share the work).
- `qa-bus.gcp.yaml`: `pubsub.gcp.pubsub`, same component name. `${GCP_PROJECT_ID}` is substituted by the deploy tooling; credentials come from workload identity. Exactly one of the two files is mounted into a sidecar; set `QA_BUS_COMPONENT_FILE=../../dapr/components/qa-bus.gcp.yaml` for compose.
- `qa-statestore.yaml`: `state.redis`, for locks when the SQL lock misses (`qa_locks` stays the source of truth).

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Sidecar not ready or down | `Publish` returns an error wrapped with the type; the caller decides | `bus publish failed` error log, no `forgeqa_bus_published_total` |
| Handler keeps failing | 5 attempts, then `DROP` | `bus handler failed, delivery dropped` error log; `forgeqa_bus_consumed_total{status="dropped"}`; alert "drop after retries" |
| `qa_bus_dedupe` unreachable | `RETRY`; the handler does not run | `bus dedupe claim failed` error log; `{status="retry"}` |
| Same event delivered twice | second delivery acknowledged, handler not run | `forgeqa_bus_dedupe_hits_total` +1 |
| Process stops mid-handler | claim released, `RETRY`, redelivered to another replica | `{status="retry"}` |
| Hard crash mid-handler | the claim row stays, so the redelivery is acknowledged without running; handlers must keep their own side effects idempotent | none; reconcile from the run state in Postgres |
| Event with a forbidden key | publish refused, nothing sent | `bus publish refused` warn log with the key path; the caller gets `bus: forbidden key` |

## Observability

Logs use `pkg/util/log` (redacting writer) with `service` and `module=bus`; event id, type and subject are logged, event data never. Metrics (the `forgeqa_*` catalog): `forgeqa_bus_published_total{type}`, `forgeqa_bus_consumed_total{type,status}` (`ok`, `deduped`, `dropped`, `retry`), `forgeqa_bus_dedupe_hits_total{type}`. They are counted through the `bus.Metrics` interface; the process telemetry wiring supplies the OpenTelemetry meter.

## Run and test locally

```bash
go test ./pkg/lib/bus/... ./cmd/qa-api/handlers/debug
make compose-up                      # redis, placement, sidecars, busprobe
go test -tags busintegration ./pkg/lib/bus -run BusIntegration -v
```

The integration test publishes through the qa-poller sidecar (loopback 15001) and reads the event back from the busprobe that stands in for `qa-worker` (loopback 18081, `GET /received`). `qa-worker` and `qa-poller` in `deploy/compose/dapr/docker-compose.dapr.yml` are placeholders: W-001 and C-007 replace the apps and keep the app-ids and app-ports.
