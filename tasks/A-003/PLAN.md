---
ticket: A-003
prompt: Implement A-003
branch: warp/A-003-FQA-325
status: planning            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:10
---
# A-003 — Work queue API and dashboard counters

## Goal
`GET /v1/queue/work` lists the agent work queue (qa_work_queue joined with qa_runs) and `GET /v1/dashboard` returns every counter of screen 01 from bounded, indexed, read-only queries; the handlers never move a work state.

## Acceptance criteria -> tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestWork_AC1_RunningItemAndParkedClarification` (handler, fake store), `TestWorkIntegration_AC1_ListJoinsRunsAndAwaitingIds` (Postgres) | `go test ./cmd/qa-api/... -run Work` | todo |
| AC-2 | `TestWork_AC2_OtherTenantIs404AndNothingLeaks`, `TestDashboard_AC2_OtherTenantIs404AndNothingLeaks` | `go test ./cmd/qa-api/... -run AC2` | todo |
| AC-3 | `TestDashboardIntegration_AC3_CostFromTheDailyRollupUsesTheIndex` (Postgres, EXPLAIN) | `go test -tags integration ./cmd/qa-api/handlers/dashboard -run AC3` | todo |
| AC-4 | `TestWork_AC4_UnknownStateIs422WithTheValidStates` | `go test ./cmd/qa-api/... -run AC4` | todo |
| AC-5 | the tests above plus `TestWork_AC5_*`, `TestDashboard_AC5_*` (filters, empty project, counters, state machine) | `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run Work\|Dashboard` | todo |

## Files (all inside my lock units or the append-only list)
- `cmd/qa-api/handlers/queue/` — list handler, store interface, GORM store, tests
- `cmd/qa-api/handlers/dashboard/` — counters handler, store interface, GORM store, tests
- `cmd/qa-api/routes.go` (+ `routes_queue_test.go`) — one mount line per handler, append-only
- `cmd/qa-api/router.go` — passes the database pool to `routeDeps` (forced: handlers need a pool)
- `pkg/lib/auth/routes.go` — two rule lines (append-only)
- `db/migrations/008_rollups.sql` — `qa_ledger_daily`, indexes, row level security
- `pkg/lib/db/models` (`rollups.go`, `all.go` line, test count), `pkg/lib/db/schema_test.go` — forced by the new table
- `api/openapi/forge-qa-console.yaml`, `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`, `docs/technical/contracts/SCHEMA.md` (allowed function) — contracts
- `docs/technical/api/work-queue-api-dashboard-counters.md`, `tasks/A-003/`

## Steps
- [ ] 1. Migration 008 + model + schema tests
- [ ] 2. `queue` package: query, cursor, validation, handler, mount
- [ ] 3. `dashboard` package: counters, handler, mount
- [ ] 4. Route rules, routes.go, router.go wiring
- [ ] 5. Unit tests per AC (fake store, full auth chain) + integration tests on Postgres
- [ ] 6. OpenAPI, schema docs, technical page
- [ ] Verify: AC commands, `make check`, self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
- **`pkg/lib/queue` is not created.** AC-5 names `./pkg/lib/queue/...`, but the lock units are the two handler packages. The state machine lives in `pkg/lib/workqueue` (worker-owned) and the handlers only read; the state filter is validated against `common.WorkState.Values()`. `go test` prints "matched no packages" for the missing pattern and runs the rest.
- **Rollup is maintained by a trigger.** The ticket says the ledger recorder upserts into `qa_ledger_daily`, but no recorder exists on `main` and it is outside the locks. An `AFTER INSERT` trigger on `qa_work_ledger` makes every append count whichever writer produces it. This is the one exception to "no stored procedures in v1" in `SCHEMA.md`; the allowed-functions list gains it. A future recorder must not upsert itself or the day is counted twice.
- **Days are UTC.** `day = (created_at AT TIME ZONE 'UTC')::date`; "today" and "month" are computed from the handler clock in UTC.
- **Monthly budget source.** `budgetMonthUsdMicros` is `qa_projects.quotas.budgetMonthUsdMicros` when set, otherwise `settings.budget.perDayUsd` x days in the month, otherwise 0 (no budget). No new config key.
- **Definitions.** `inFlight` = items in `running` or an `awaiting_*` state. `slaAtRisk` = manual items `pending`/`in_review` whose `sla_due_at` is within 4 hours or past. `passRate30d` = verdicts `pass` / verdicts with a final outcome (`pass|fail|risk|kicked_back`) on runs ended in the last 30 days, `null` when there are none. `integrityFailures7d` = verdicts of runs ended in the last 7 days whose `payload.integrity[]` has an entry with `passed=false`. `lastVerdicts[].at` = run `ended_at`.
- **Awaiting ids.** `clarificationId` = newest open `qa_clarifications` row of the run (state `awaiting_clarification`); `approvalId` = newest pending `qa_approvals` row of the run (state `awaiting_plan_approval` or `awaiting_steps_accept`). `awaitingReason` = the work item's `reason`.
- **Pagination.** Keyset on `(updated_at DESC, id DESC)` with an opaque cursor, through `httpx.ParsePage`/`PageResponse`. Index `qa_work_queue (project_id, updated_at DESC, id DESC)` added in 008.
- **Mount only with a database.** Without `DATABASE_URL` the two routes are not mounted (404), like the other database-backed parts of the router.
- **Cross-tenant 404 comes from `auth.Project`** (P-008); the handler tests run the real Bearer/Project/Require chain so AC-2 is proven end to end, and the store is shown not to be called.

## Blockers
<!-- none yet -->

## Re-plans

## Verification

## Review
