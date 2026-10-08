---
title: Runs API
ticket: A-002
audience: technical
related: [P-008, P-010, P-018, W-001]
updated: 2026-10-07
---
# Runs API

Starting a run is the entry to everything. The runs API creates the run row with the right pass number and mode, takes the per-ticket lock, queues the work, and publishes `com.forgeqa.run.started` so the worker wakes over the bus (never over HTTP). It also serves the run to the console and to Jira readers: the list, the detail, the stage outputs and a live event stream. It answers questions Q1 (what happened in a run) and Q7 (can another project see my run: no).

The code is `pkg/lib/runs` (the service and the stream hub) and `cmd/qa-api/handlers/runs` (the HTTP layer). The worker side, which reads the queue and honours `options.stages`, is the [worker skeleton](../worker/worker-skeleton.md).

## How it works

```mermaid
sequenceDiagram
  participant C as console / CLI
  participant A as qa-api handlers/runs
  participant S as pkg/lib/runs Service
  participant D as Postgres
  participant B as qa-bus
  participant W as qa-worker
  C->>A: POST /v1/runs (Bearer, X-Forge-Project)
  A->>S: Start(claims, project, request)
  S->>D: tx 1 (read): project active, replay by key, ticket exists, steps gate
  S->>D: tx 2: insert qa_locks, next pass, qa_runs queued, qa_work_queue queued, qa_audit
  S->>B: com.forgeqa.run.started (after commit)
  A-->>C: 202 Run
  B->>W: run.started
  W->>B: stage.completed, run.awaiting, run.finished
  B->>A: events (qa-api subscriber)
  A->>C: SSE frames (Hub fan-out per run)
```

### Start

`POST /v1/runs` with `{ticketRef, trigger, mode, fromStage?, ref?, options?}` and the `X-Forge-Project` header.

1. The request is validated. `trigger` is `manual`, `webhook`, `poll`, `schedule`, `console` or `ci` (default `manual`); `mode` is `fresh`, `retest`, `test_fix`, `replan` or `regression` (default `fresh`). `options` is `{dryRun, stages[], planApproval, budgetUsdMicros}`. A project or tenant in the body is ignored, an unknown field is 400.
2. A first read-only transaction checks that the project exists and is not archived, replays an earlier start with the same `Idempotency-Key`, checks that the ticket is a row of `qa_tickets_local` (matching `temp_or_key` or `jira_key`) and, for phase C, the accepted-steps gate. A ticket that is not local is looked up at the tracker when one is configured (`Config.Tracker`, the C-001 port).
3. A second transaction writes. It inserts the lock row `(project, ticket)` with a 2 hour TTL using `ON CONFLICT DO NOTHING`. When a row exists and has not expired, the start is refused with 409 `locked`; an expired row is taken over. The lock row is the serialization point: a second start of the same ticket waits for the first transaction, so the pass number computed next (`max(pass)+1` of the ticket, with `previous_run_id`) cannot be taken twice.
4. The transaction inserts the `qa_runs` row (status `queued`, budget from `options.budgetUsdMicros`, else the project's `budget.perRunUsd`, else 25 USD), the `qa_work_queue` row (state `queued`) and an audit row `run.started`.
5. After the commit the service publishes `com.forgeqa.run.started` with `runId, projectId, ticketRef, pass, mode, phase, fromStage` and, when set, `stages`, `dryRun` and `planApproval`. `fromStage` defaults to `S00` (or the first stage of the phase) so the event always names it. If the publish fails, the run is marked `failed`, its queue row `failed` and the lock released before the error is returned, so a ticket is never held by a run the worker never heard of.

The response is `202` with the `Run` and a `Location` header. A start with an `Idempotency-Key` is replayed by two layers: the HTTP middleware stores the first 2xx response for 24 hours (`Idempotent-Replayed: true`), and the service finds the run by `qa_runs.idempotency_key` when it is called without the middleware. The same key with a different ticket, mode, phase or `fromStage` is 409 `idempotency_conflict`.

### Phases

`POST /v1/phases/run` with `{ticketRef, phase: A|B|C, ref?, options?}` starts a run restricted to a phase: A is `S00 S01 S02`, B is `S03 S03b S04 S05 S06 S07`, C is `S08 S09 S10 S11`. The stage list goes in `options.stages` of the run.started event and `fromStage` is the first stage of the phase. Phase C is refused with 409 `steps_not_accepted` while `pipeline.requireAcceptedSteps` is on and the latest `qa_test_step_sets` revision of the ticket is not `accepted` (or there is none).

### Read

| Route | Answer |
|---|---|
| `GET /v1/runs` | Page of runs of the project, newest first. Filters `ticketRef`, `status`, `mode`, `from`, `to` (RFC 3339, `from` inclusive, `to` exclusive), `limit` (default 50, at most 500), `cursor` |
| `GET /v1/runs/{id}` | The run plus `overall`, `cases[]` from `qa_run_cases`, `stages[]` (summary, no output), `verdict` (overall and case counts) and `links` |
| `GET /v1/runs/{id}/stages` | Every stage result with its `output`, redacted |

`overall` is the verdict's overall when the run has one; otherwise it follows the status: `running` while queued, running or awaiting, `cancelled` for a cancelled run, `fail` for a failed one.

### Events (SSE)

`GET /v1/runs/{id}/events` answers `text/event-stream` with `Cache-Control: no-cache` and `X-Accel-Buffering: no`.

1. The stream subscribes to the in-process `Hub` before it reads the database, so a stage that completes in between is not lost.
2. It replays the stage results after `Last-Event-ID` as `event: com.forgeqa.stage.completed`. The event id is the 1-based position of the stage result by start time, so a reconnecting client passes the last id it saw.
3. If the run has finished already, it sends a `com.forgeqa.run.finished` event and closes.
4. Otherwise it sends live `stage.completed`, `run.awaiting` and `run.finished` events from the bus. A live `stage.completed` continues the numbering. A live event for a stage the replay already covered is dropped.
5. A comment line `: heartbeat` is sent every 15 seconds. The stream ends after `run.finished` or when the client leaves.

The hub is per process and is fed by the qa-api bus subscriber: `hub.Bind(subscriber.Handle)` registers it for the three types. A stream that falls 64 events behind is closed and the client reconnects with `Last-Event-ID`.

### Cancel and resume

`POST /v1/runs/{id}/cancel` ends an active run (queued, running or awaiting): status `cancelled`, queue row `done` with reason `cancelled`, lock released, audit row, and `com.forgeqa.run.finished` with `overall: cancelled`. The worker reads the status at the next stage boundary. Cancelling a cancelled run returns it unchanged and publishes nothing; a run that finished with a result is 409 `not_cancellable`.

`POST /v1/runs/{id}/resume` with an optional `{fromStage}` is only for an `awaiting` run. Without `fromStage` it continues at the stage the run is parked at (the latest `awaiting` stage result, else the run's own `from_stage`). The run becomes `running`, the lock TTL is renewed and `com.forgeqa.run.resumed` is published with `runId, projectId, fromStage, actor`. Resuming a run that is already running from that same stage returns it unchanged; any other state is 409 `not_awaiting`.

## Interfaces

| Method and path | Roles | Success | Errors |
|---|---|---|---|
| `POST /v1/runs` | qa and above | 202 Run | 401, 403, 409 `locked` / `idempotency_conflict`, 422 `project_required` / `ticket_not_found` / `project_archived` / `unprocessable` |
| `POST /v1/phases/run` | qa and above | 202 Run | as above, 409 `steps_not_accepted` |
| `GET /v1/runs` | viewer and above | 200 page | 400, 403 |
| `GET /v1/runs/{id}` | viewer and above | 200 RunDetail | 404 `not_found` |
| `GET /v1/runs/{id}/stages` | viewer and above | 200 page | 404 |
| `GET /v1/runs/{id}/events` | viewer and above | 200 SSE | 404 |
| `POST /v1/runs/{id}/cancel` | qa and above | 200 Run | 404, 409 `not_cancellable` |
| `POST /v1/runs/{id}/resume` | qa and above | 202 Run | 404, 409 `not_awaiting`, 422 |

The 409 `locked` body is `{code, message, holder, expiresAt}`: `holder` is the id of the run that holds the lock. All other errors are `{code, message}`.

### Who may see a run (Q7)

Run reads and the cancel and resume writes are not `Project: true` routes, because a run is addressed by its id. The service decides per run. Row level security has already hidden the runs of other tenants. If the request carries `X-Forge-Project`, it must equal the run's project. Without it, the caller needs a grant on the run's project: `tenant_admin` or `platform_admin`, the project in the token, or a `qa_project_members` row. Anything else is the same `404 {"code":"not_found","message":"run not found"}` as an unknown id, so an id never confirms that a run exists in another project (fixture `fixtures/data/idor-run.json`).

## Data

| Table | Use |
|---|---|
| `qa_runs` | The run. `pass`, `previous_run_id`, `status`, `from_stage`, `phase`, `ref`, `budget_usd_micros`, `idempotency_key` |
| `qa_locks` | One row per `(project, ticket)`, holder is the run id, `expires_at` is start plus 2 hours |
| `qa_work_queue` | The worker's queue row of the run |
| `qa_audit` | `run.started`, `run.cancelled`, `run.resumed` with the caller's subject |
| `qa_stage_results`, `qa_run_cases`, `qa_verdicts` | Read for the detail, the stages and the stream |
| `qa_tickets_local`, `qa_test_step_sets`, `qa_projects.settings` | Read for the ticket check, the phase C gate and the budget |

There is no migration.

## Configuration

| Key | Effect |
|---|---|
| `pipeline.requireAcceptedSteps` (project) | Phase C needs an accepted step set |
| `budget.perRunUsd` (project) | Run budget when the request has none; default 25 USD |
| `runs.Config.LockTTL` | Lock lifetime, default 2 hours |

## Failure modes

| Symptom | Cause and behaviour |
|---|---|
| 409 `locked` | Another run holds the ticket and its lock has not expired. Cancel it, wait for it, or wait for the TTL |
| Run stuck `queued`, then `failed` | The bus refused `run.started`; the service failed the run and released the lock. The 500 reaches the caller, who can retry |
| Stream closes early | The client fell 64 events behind; reconnect with `Last-Event-ID` |
| Cancel answers 200 but the worker keeps going | The worker checks the status at stage boundaries only; the current stage finishes first |

## Observability

Logs carry `service`, `module`, `req_id`, `tenant_id` and `project_id`; no token, prompt or stage output is logged. `forgeqa_runs_started_total{project_id, mode}` counts accepted starts. Audit rows record who started, cancelled and resumed a run.

## How to run it

```bash
make compose-up schema
go test -tags integration ./pkg/lib/runs/... ./cmd/qa-api/... -run Runs
```

The tests carry the `integration` build tag, so `make ci` (which has no database) skips them; the hub tests in `pkg/lib/runs/hub_test.go` run in `make ci`. The tests use `dbtest` (a rolled-back transaction under the `forgeqa_app` role, so row level security applies) and `FakeBus`. `pkg/lib/runs/runstest` arranges tickets, seeded runs and step sets. The routes mount when `routeDeps.Runs` is set in `cmd/qa-api`; the composition root builds `runs.New(runs.Config{DB, Bus, Tracker})`, creates a `runs.NewHub()` and binds it to the bus subscriber.
