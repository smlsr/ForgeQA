---
title: Work queue API and dashboard counters
ticket: A-003
audience: technical
related: [P-003, P-007, P-008, W-001, U-002]
updated: 2026-10-07
---
# Work queue API and dashboard counters

Two read-only endpoints of qa-api feed screen 02 (the agent's work queue) and screen 01 (the dashboard). `GET /v1/queue/work` lists what the agent is doing or waiting on, one item per run. `GET /v1/dashboard` returns the counters every user looks at first from a handful of bounded queries. Neither handler changes a row: the worker owns every state transition in `pkg/lib/workqueue`. The work queue is the agent's queue and is not the human manual inbox (`qa_manual_queue`, `GET /v1/queue/manual`).

Code: `cmd/qa-api/handlers/queue`, `cmd/qa-api/handlers/dashboard` (handler, `Store` interface, GORM store), `pkg/lib/queue` (filter validation, cursor, state grouping), `db/migrations/008_rollups.sql`, route lines in `cmd/qa-api/routes.go` and `pkg/lib/auth/routes.go`. Contract: `api/openapi/forge-qa-console.yaml`.

## How it works

```mermaid
sequenceDiagram
  participant C as console
  participant M as auth chain (Bearer, Project, Require)
  participant H as queue / dashboard handler
  participant S as GormStore
  participant DB as Postgres (row level security)
  C->>M: GET /v1/dashboard, X-Forge-Project: p-hos
  M-->>C: 401 / 403 / 404 not_found (other tenant, nothing else sent)
  M->>H: claims and verified project on the context
  H->>S: Counters(claims, project, now)
  S->>DB: WithTenant: one transaction, tenant set first
  DB-->>S: counters of that project only
  S-->>H: Counters
  H-->>C: 200 JSON
```

The middleware chain of P-008 does the access control. A request for a project of another tenant is the same `404 not_found` as an unknown project, produced before the handler runs, so no counter and no name can leak. Inside the handler, every query also names the verified project and runs in `db.WithTenant`, so row level security is a second wall.

### GET /v1/queue/work

Query: `state` (one of `common.WorkState.Values()`), `phase` (`A`, `B`, `C`), `limit` (default 50, at most 500), `cursor`. Roles: any reader (`viewer` and above).

One SQL statement joins `qa_work_queue` to `qa_runs` (pass, mode, and the phase when the item has none) and, only for parked items, looks up the newest open `qa_clarifications` row (state `awaiting_clarification`) or the newest pending `qa_approvals` row (state `awaiting_plan_approval` or `awaiting_steps_accept`). Items are ordered by `(updated_at, id)` descending with a keyset cursor, so a page never repeats or skips an item when the queue changes between requests. The cursor is opaque (base64 of `updatedAt|id`); a malformed one is `400 bad_request`.

An item looks like:

```json
{
  "id": "wq-1", "runId": "r-clar", "ticketRef": "FQA-2", "pass": 1, "mode": "fresh",
  "phase": "A", "stage": "S02", "state": "awaiting_clarification",
  "reason": "need the target environment", "awaitingReason": "need the target environment",
  "clarificationId": "cl-open", "updatedAt": "2026-10-07T09:04:00Z"
}
```

`pass` and `mode` are `null` for an item without a run; optional fields are absent when empty. An empty project answers `{"items":[],"nextCursor":null}`.

A `state` or `phase` outside the shared enums is `422` with `code` `invalid_state` or `invalid_phase`, a message listing the valid values and a `valid` array. The states come from `common.WorkState` (P-003), the same type the state machine uses, so the filter can never drift from it. `pkg/lib/queue` owns this validation, the cursor, and how the states group for the dashboard (`Live`, `Finished`, `InFlight`); its tests fail when a state is added to the state machine without being placed in one group.

### GET /v1/dashboard

Roles: any reader. Body:

| Field | Meaning |
|---|---|
| `inFlight` | items `running` or in an `awaiting_*` state |
| `workQueue.byState` | an entry for every work state. Live states (`queued`, `running`, `awaiting_*`, `waiting-author`) count every item; `done`, `failed` and `kicked-back` count the last 7 days, so the query stays bounded as history grows |
| `manualQueue` | `pending` and `inReview` counts, and `slaAtRisk`: pending or in-review items whose `sla_due_at` is within 4 hours or already past |
| `lastVerdicts` | the 10 newest verdicts: `ticketRef`, `pass`, `overall`, `at` (the run's `ended_at`) |
| `costTodayUsdMicros`, `costMonthUsdMicros` | from the daily rollup, UTC day and month of the request |
| `budgetMonthUsdMicros` | `qa_projects.quotas.budgetMonthUsdMicros`; else `settings.budget.perDayUsd` x days of the month; else 0 |
| `integrityFailures7d` | verdicts of runs ended in 7 days whose `payload.integrity[]` has an entry with `passed: false` |
| `openClarifications`, `openApprovals` | `qa_clarifications` with status `open`, `qa_approvals` with state `pending` |
| `kickedBack7d` | items in `kicked-back` updated in 7 days |
| `passRate30d` | `pass` verdicts over final verdicts (`pass`, `fail`, `risk`, `kicked_back`) of runs ended in 30 days, 0 to 1; `null` with none |

## Data

`008_rollups.sql` adds `qa_ledger_daily (project_id, day, cost_usd_micros, tokens_in, tokens_out)` with primary key `(project_id, day)` and row level security like every project table. The trigger `qa_work_ledger_daily` upserts the row of the day of each new `qa_work_ledger` entry (`day` is the UTC date of `created_at`), and the migration backfills existing rows. The cost query is a range over that primary key:

```sql
SELECT COALESCE(SUM(cost_usd_micros) FILTER (WHERE day = $today), 0), COALESCE(SUM(cost_usd_micros), 0)
FROM qa_ledger_daily WHERE project_id = $p AND day >= $monthStart AND day <= $today
```

so the work is O(days of the month) and never reads `qa_work_ledger`. The trigger is the one stored function besides `qa_set_tenant` (see `docs/technical/contracts/SCHEMA.md`); a ledger writer must not upsert the rollup itself.

Indexes added by the same migration: `qa_work_queue (project_id, updated_at DESC, id DESC)` for the list order, `qa_runs (project_id, ended_at DESC)` for verdict windows, `qa_manual_queue (project_id, state)`, `qa_clarifications (project_id, status)` and `(run_id, status)`, `qa_approvals (project_id, state)` and `(run_id, state)`. Contract of the tables: `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`.

Every dashboard query is bounded by an index or a time window: live-state counts by `(project_id, state)`, finished work by the update index within 7 days, verdicts by `qa_runs_ended` within 30 days, cost by the rollup key, open requests by the status indexes.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET /v1/queue/work` | 200, 400, 401, 403, 404, 422 |
| HTTP | `GET /v1/dashboard` | 200, 400, 401, 403, 404 |
| Go | `queue.Store`, `dashboard.Store` | one read method each; the GORM stores run in `db.WithTenant` |
| Go | `pkg/lib/queue` | `ParseState`, `ParsePhase`, `EncodeCursor`, `DecodeCursor`, `Live`, `Finished`, `InFlight` |
| Route table | `pkg/lib/auth/routes.go` | both routes: `RolesRead`, project required |

The routes are mounted only when qa-api has a database (`DATABASE_URL`); without one they answer the plain 404 of an unknown route.

## Configuration

No new key. `quotas.budgetMonthUsdMicros` on the project row and the existing `budget.perDayUsd` of the project config feed `budgetMonthUsdMicros`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Database unreachable | the handler returns `500 internal` with a generic message | `handler_error` log with the cause; `/readyz` reports `db` failed |
| Token for another tenant | `404 not_found` before the handler | `auth.denied` log, reason `project_not_found` |
| Token without the project | `403 forbidden`, audited | `auth.denied` log and an audit row |
| `?state=teleporting` | `422 invalid_state` with the valid states; no query is run | none |
| Malformed `cursor` or `limit=0` | `400 bad_request` | none |
| Ledger row inserted before 008 is applied | not counted until the migration backfills it | cost counters read 0 |

## Observability

Request logs carry `service`, `module`, `req_id`, `tenant_id` and `project_id` from the shared request logger; denials log `auth.denied`. The handlers log nothing else and never log a token, a ticket body or a counter value. Request counts and latency come from `forgeqa_http_requests_total` and the OTel HTTP span of the router.

## Run and test locally

```bash
make compose-up && make schema
go test ./pkg/lib/queue/... ./cmd/qa-api/... -run 'Work|Dashboard'    # handlers over fakes and the auth chain
DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable \
  go test -tags integration ./cmd/qa-api/handlers/...                # the SQL, row level security, EXPLAIN
```
