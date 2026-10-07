---
title: Work queue API and dashboard counters
ticket: A-003
audience: technical
related: [P-003, P-007, P-008, A-002, W-001]
updated: 2026-10-07
---
# Work queue API and dashboard counters

Two read-only endpoints feed the first screens a user opens: `GET /v1/queue/work` (screen 02, the agent work queue) and `GET /v1/dashboard` (screen 01, project counters). Neither changes state. The worker owns every work item transition in `pkg/lib/workqueue`; the handlers only read. This page is for a developer changing a counter and for whoever is on call when the dashboard is slow or wrong.

The work queue is the agent's queue: running runs, runs parked for an answer, runs waiting for the author and runs kicked back. It is never the manual QA inbox (`GET /v1/queue/manual`, table `qa_manual_queue`).

Code: `pkg/lib/queue` (state parsing and groupings), `cmd/qa-api/handlers/queue`, `cmd/qa-api/handlers/dashboard` (handler, `Store` interface, Postgres store), mounted in `cmd/qa-api/routes.go`. Rules: `pkg/lib/auth/routes.go`. Contract: `api/openapi/forge-qa.yaml`. Schema: `db/migrations/008_rollups.sql`.

## How it works

```mermaid
flowchart LR
  req[GET with X-Forge-Project] --> chain[Bearer, Project, Require: viewer or above]
  chain -->|other tenant or unknown project| nf[404 not_found, nothing read]
  chain --> h[Handler]
  h -->|?state or ?phase unknown| e422[422 invalid_state or invalid_phase]
  h --> st[Store]
  st --> tx[WithTenant transaction: row level security]
  tx --> q[Bounded queries on indexes of 004 and 008]
  q --> body[JSON]
```

The middleware chain of P-008 answers first. A project of another tenant, or one that does not exist, is the same `404 not_found` with a body that names nothing, and the store is never called, so no counter and no ticket reference leaks. The handlers then read the verified project from the request context (`X-Forge-Project`); a body or query parameter never names a tenant or project. The Postgres store runs inside `db.WithTenant`, so row level security applies on top of the explicit `project_id` predicate.

## GET /v1/queue/work

Roles: `viewer` and above. Query: `state`, `phase`, `limit` (default 50, at most 500), `cursor`.

One item per run, newest update first (`updated_at DESC, id DESC`). The page is keyset paginated: `nextCursor` is an opaque token of the last item's `(updated_at, id)`, so a page never skips or repeats an item when two share a timestamp. An empty project answers `{"items":[],"nextCursor":null}`.

| Field | Source |
|---|---|
| `id`, `ticketRef`, `state`, `reason`, `stage`, `updatedAt` | `qa_work_queue` |
| `runId` | `qa_work_queue.run_id` |
| `pass`, `mode` | `qa_runs` (left join on `run_id`) |
| `phase` | `qa_work_queue.phase`, else `qa_runs.phase` |
| `clarificationId` | newest `open` row of `qa_clarifications` of the run, only when the state is `awaiting_clarification` |
| `approvalId` | newest `pending` row of `qa_approvals` of the run, only when the state is `awaiting_plan_approval` (kinds `plan`, `costly_skill`) or `awaiting_steps_accept` (kind `steps`) |

`state` is validated against `common.WorkState.Values()`, the same list the state machine in `pkg/lib/workqueue` uses. An unknown value is `422 {"code":"invalid_state","message":"state must be one of: queued, running, ..."}`; an unknown `phase` is `422 invalid_phase` (valid: `A`, `B`, `C`). A malformed `cursor` or `limit` is `400 bad_request`.

## GET /v1/dashboard

Roles: `viewer` and above. One JSON object; every key is always present.

| Key | Meaning | Query |
|---|---|---|
| `inFlight` | work items `running` or `awaiting_*` | one `GROUP BY state` over `qa_work_queue_state` |
| `workQueue.byState` | count per work state, every state present, 0 when empty | same query |
| `manualQueue.pending`, `.inReview` | open `qa_manual_queue` items by state | `qa_manual_queue_project_state` |
| `manualQueue.slaAtRisk` | open manual items due within 4 hours, or already overdue | same query |
| `lastVerdicts` | up to 10 newest verdicts: `ticketRef`, `pass`, `overall`, `at` (`ended_at`, else `started_at`) | `qa_runs_project_started`, `LIMIT 10` |
| `costTodayUsdMicros` | ledger cost since UTC midnight | range scan, below |
| `costMonthUsdMicros` | ledger cost of the current UTC month | range scan, below |
| `budgetMonthUsdMicros` | `budget.perDayUsd` of the project settings times the days of the month, in micros; 0 when unset | `qa_projects.settings` by primary key |
| `integrityFailures7d` | verdicts of the last 7 days whose `payload.integrity` has a check with `passed: false` | `qa_runs_project_started`, 30 day window |
| `openClarifications` | `qa_clarifications` with status `open` | `qa_clarifications_project_status` |
| `openApprovals` | `qa_approvals` with state `pending` | `qa_approvals_project_state` |
| `kickedBack7d` | work items `kicked-back` and updated in the last 7 days | `qa_work_queue_state_updated` |
| `passRate30d` | passes over decided verdicts (`pass`, `fail`, `risk`, `kicked_back`) of the last 30 days, 0 to 1; 0 when none | `qa_runs_project_started` |

### Cost without scanning the ledger

`qa_work_ledger` is the largest table. No counter reads it whole: the cost query is

```sql
SELECT COALESCE(SUM(cost_usd_micros) FILTER (WHERE created_at >= @day_start), 0) AS today,
       COALESCE(SUM(cost_usd_micros), 0) AS month
  FROM qa_work_ledger
 WHERE project_id = @project AND created_at >= @month_start AND created_at < @month_end
```

It is one range scan on `qa_work_ledger_project_day (project_id, created_at)`, so its cost follows the rows of one month of one project. Day and month bounds are UTC (`WindowsAt` in the dashboard package); yesterday is in the month but not in today. `TestDashboard_AC3_ExplainShowsIndexUseForEveryCounterQuery` runs `EXPLAIN` on every counter query with sequential scans disabled and fails when a plan needs one.

The view `qa_ledger_daily (project_id, day, cost_usd_micros, tokens_in, tokens_out)` groups the same ledger by UTC day for reports. It is a view (`security_invoker`, so the caller's row level security applies), not a table: a table would need a writer in the ledger recorder, which is another ticket's code, and the indexed month range is already bounded.

## Interfaces and data

- Rules (`pkg/lib/auth/routes.go`): `GET /v1/queue/work` and `GET /v1/dashboard`, `RolesRead`, project required.
- OpenAPI: both operations and the schemas `WorkState`, `WorkItem`, `WorkItemPage`, `DashboardVerdict`, `Dashboard`. `packages/contracts` is regenerated from them (`pnpm --filter @forge-qa/contracts gen`).
- Schema: `008_rollups.sql` adds indexes and `qa_ledger_daily`; see `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`.
- Config keys: none. The 4 hour SLA window and the 7 and 30 day windows are constants in the dashboard package. `budget.perDayUsd` is the existing project setting.

## Failure modes

| Symptom | Cause | What to do |
|---|---|---|
| both routes answer 404 `route not found` | qa-api started without `DATABASE_URL`, so the routes are not mounted | set `DATABASE_URL`; `/readyz` lists the `db` check |
| 500 `internal` | a query failed; the cause is in the `handler_error` log line with `req_id` | read the log, never the response body |
| dashboard slow | an index of 008 is missing (the migration was not applied) | `scripts/install-schema.sh`; run the EXPLAIN test |
| `byState` shows a state the console does not know | `common.WorkState` gained a value | the contract enum and the console need the same value |

## Observability

Every request logs through the shared request logger (`service`, `module`, `req_id`, `tenant_id`, `project_id`); handlers log only failures, with no body and no counter value. A denied request is logged as `auth.denied` by the middleware.

## How to run

```bash
make compose-up && make schema                      # Postgres with migrations through 008
go test ./pkg/lib/queue/... ./cmd/qa-api/... -run 'Work|Dashboard'
go test -tags integration ./cmd/qa-api/... -run 'Work|Dashboard' -count=1   # SQL, RLS and EXPLAIN checks
curl -H "Authorization: Bearer tok-t1-viewer" -H "X-Forge-Project: p-hos" localhost:8080/v1/dashboard
```

`pkg/lib/queue` is the read side of the state machine: `ParseState` (the `state` filter, with the list of valid states in its error), `Awaiting` and `InFlight`. Its tests pin those groupings to the transitions in `pkg/lib/workqueue`, so a new work state cannot be counted wrongly without a test failing.
