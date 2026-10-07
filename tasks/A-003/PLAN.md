---
ticket: A-003
prompt: Implement A-003
branch: warp/A-003-FQA-325
status: verifying           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:17
---
# A-003 — Work queue API and dashboard counters

## Goal
`GET /v1/queue/work` lists the agent work queue (qa_work_queue joined with qa_runs) and `GET /v1/dashboard` returns every counter of screen 01 from bounded, indexed, read-only queries; the handlers never move a work state.

## Acceptance criteria -> tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestWork_AC1_RunningItemShowsTicketStageAndPass`, `TestWork_AC1_ParkedRunCarriesItsClarificationOrApproval` (handler, fake store), `TestWorkIntegration_AC1_ListJoinsRunsAndAwaitingIds`, `TestWorkIntegration_AC1_HTTPOverPostgres` (Postgres) | `go test ./cmd/qa-api/... -run Work` | pass |
| AC-2 | `TestWork_AC2_OtherTenantIs404AndNothingLeaks`, `TestDashboard_AC2_OtherTenantIs404AndNoCountersLeak`, `TestWorkIntegration_AC2_OtherTenantSeesNothing`, `TestDashboardIntegration_AC2_OtherTenantSeesZeroCounters` | `go test ./cmd/qa-api/... -run AC2` | pass |
| AC-3 | `TestDashboardIntegration_AC3_CostFromTheDailyRollupUsesTheIndex` (Postgres, EXPLAIN), `TestDashboardIntegration_AC3_TriggerKeepsTheRollupInStep`, `TestDashboardIntegration_AC3_HTTPOverPostgres` | `go test -tags integration ./cmd/qa-api/handlers/dashboard -run AC3` | pass |
| AC-4 | `TestWork_AC4_UnknownStateIs422ListingTheValidStates`, `TestWorkState_AC4_UnknownStateListsTheStateMachineValues` | `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run AC4` | pass |
| AC-5 | `TestWork_AC5_*`, `TestWorkState_AC5_*`, `TestDashboard_AC5_*`, `TestDashboardIntegration_AC5_CountersComeFromTheRows`, `TestWorkIntegration_AC5_FiltersAndKeysetPaging` (filters, empty project, counters, state machine) | `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run 'Work\|Dashboard'` | pass |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/queue/` — filter validation, cursor, state grouping (named by AC-5)
- `cmd/qa-api/handlers/queue/` — list handler, store interface, GORM store, tests
- `cmd/qa-api/handlers/dashboard/` — counters handler, store interface, GORM store, tests
- `cmd/qa-api/routes.go` (+ `routes_queue_test.go`) — one mount line per handler, append-only
- `cmd/qa-api/router.go` — passes the database pool to `routeDeps` (forced: handlers need a pool)
- `pkg/lib/auth/routes.go` — two rule lines (append-only)
- `db/migrations/008_rollups.sql` — `qa_ledger_daily`, indexes, row level security
- `pkg/lib/db/models` (`rollups.go`, `all.go` line, test count), `pkg/lib/db/schema_test.go` — forced by the new table
- `packages/contracts/src/generated/{queue,dashboard}.ts` + `manifest.json` (regenerated), `packages/testing/src/fixtures/manual.ts` (mock work items now satisfy the contract), `apps/web/console/src/api/dashboard.test.tsx` (bodies satisfy the contract) — forced by the strict schemas
- `api/openapi/forge-qa-console.yaml`, `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`, `docs/technical/contracts/SCHEMA.md` (allowed function) — contracts
- `docs/technical/api/work-queue-api-dashboard-counters.md`, `tasks/A-003/`

## Steps
- [x] 1. Migration 008 + model + schema tests
- [x] 2. `queue` package: query, cursor, validation, handler, mount
- [x] 3. `dashboard` package: counters, handler, mount
- [x] 4. Route rules, routes.go, router.go wiring
- [x] 5. Unit tests per AC (fake store, full auth chain) + integration tests on Postgres
- [x] 6. OpenAPI, schema docs, technical page
- [ ] Verify: AC commands, `make check`, self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
- **`pkg/lib/queue` is created.** AC-5 runs `go test ./pkg/lib/queue/... ./cmd/qa-api/...`, and Go 1.23 fails the whole command (`lstat ./pkg/lib/queue/`) when that directory is missing, so the package must exist although it is not in the lock units (ticket text conflict: ticket wins). It holds what both handlers share and nothing that writes: state and phase validation against `common.WorkState`/`common.Phase`, the keyset cursor, and the `Live`/`Finished`/`InFlight` grouping of the states. Its tests tie the grouping to `pkg/lib/workqueue` so a new state cannot go uncounted. The state machine itself stays in `pkg/lib/workqueue` (worker-owned).
- **Strict schemas ripple into the console.** `forge-qa-console.yaml` now types `GET /v1/queue/work` and `GET /v1/dashboard` (the ticket asks for full schemas; the generator merges the earlier file first, so the console file wins over the `forge-qa-ext.yaml` stub). The contracts package is regenerated (operation ids unchanged, so `getQueueWorkResponse` and `getDashboardResponse` keep their names). Two tests and a mock fixture that fed those schemas arbitrary bodies were updated to bodies that satisfy the contract (mock work items also used `kicked_back`, which is not a work state).
- **`forge-qa-console.yaml` is tracked for the first time here.** It sat untracked in the seeded checkout; the file is committed with the seeded content plus the two operations and their schemas.
- **Shell counters read other field names.** `apps/web/console/src/app/shell-counts.ts` reads `approvalsPending` and `manualPending`, which the contract names `openApprovals` and `manualQueue.pending`; its schema is all-optional, so nothing breaks. Left for U-002, which unlocks after this ticket.
- **Rollup is maintained by a trigger.** The ticket says the ledger recorder upserts into `qa_ledger_daily`, but no recorder exists on `main` and it is outside the locks. An `AFTER INSERT` trigger on `qa_work_ledger` makes every append count whichever writer produces it. This is the one exception to "no stored procedures in v1" in `SCHEMA.md`; the allowed-functions list gains it. A future recorder must not upsert itself or the day is counted twice.
- **Days are UTC.** `day = (created_at AT TIME ZONE 'UTC')::date`; "today" and "month" are computed from the handler clock in UTC.
- **Monthly budget source.** `budgetMonthUsdMicros` is `qa_projects.quotas.budgetMonthUsdMicros` when set, otherwise `settings.budget.perDayUsd` x days in the month, otherwise 0 (no budget). No new config key.
- **Definitions.** `inFlight` = items in `running` or an `awaiting_*` state. `slaAtRisk` = manual items `pending`/`in_review` whose `sla_due_at` is within 4 hours or past. `passRate30d` = verdicts `pass` / verdicts with a final outcome (`pass|fail|risk|kicked_back`) on runs ended in the last 30 days, `null` when there are none. `integrityFailures7d` = verdicts of runs ended in the last 7 days whose `payload.integrity[]` has an entry with `passed=false`. `lastVerdicts[].at` = run `ended_at`.
- **Awaiting ids.** `clarificationId` = newest open `qa_clarifications` row of the run (state `awaiting_clarification`); `approvalId` = newest pending `qa_approvals` row of the run (state `awaiting_plan_approval` or `awaiting_steps_accept`). `awaitingReason` = the work item's `reason`.
- **Pagination.** Keyset on `(updated_at DESC, id DESC)` with an opaque cursor, through `httpx.ParsePage`/`PageResponse`. Index `qa_work_queue (project_id, updated_at DESC, id DESC)` added in 008.
- **Mount only with a database.** Without `DATABASE_URL` the two routes are not mounted (404), like the other database-backed parts of the router.
- **Cross-tenant 404 comes from `auth.Project`** (P-008); the handler tests run the real Bearer/Project/Require chain so AC-2 is proven end to end, and the store is shown not to be called.

## Blockers
- `docs-check` builds the MkDocs sites in Docker, which this runner lacks; the frontmatter, ownership and Mermaid half (`go run ./cmd/docs-check`) passes. The two sites and the offline link check are left to CI.
- `pnpm turbo run test` fails in `@forge-qa/ui` here only because the Playwright browser is not installed on this runner; every other package passes (console 232, contracts 41, testing 150).

## Re-plans

## Verification
- `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run 'Work|Dashboard' -count=1`: ok for `pkg/lib/queue`, `cmd/qa-api`, `handlers/queue`, `handlers/dashboard` (21 tests).
- `go test -tags integration ./cmd/qa-api/... ./pkg/lib/queue/... ./pkg/lib/db/... ./pkg/lib/auth/... ./pkg/lib/workqueue/... ./pkg/lib/reports/...` on Postgres 16 with 001-006 and 008 applied by `scripts/install-schema.sh`: ok. `install-schema.sh --verify`: ok (55 tables).
- AC-3 EXPLAIN (seqscan disabled, so the planner shows the only path): index scan on `qa_ledger_daily_pkey`, no `qa_work_ledger`, no `Seq Scan`. Today 1250000 and month 6250000 with September and another project's rows excluded.
- Mutation check: flipping the SLA comparison in the dashboard store makes `TestDashboardIntegration_AC5_CountersComeFromTheRows` fail (slaAtRisk 1, want 2); restored.
- Behaviour on `main`: both routes are a 404 (not registered); on this branch they answer through the auth chain.
- `make fmt-check vet forbidden`, `golangci-lint run --build-tags integration ./cmd/qa-api/... ./pkg/lib/queue/...`, `go test` over every package without a database, `gitleaks git`, `go run ./cmd/docs-check`, `node scripts/check-boundaries.mjs`: green.
- `pnpm turbo run lint typecheck`: green. `pnpm --filter` test for console, contracts, testing: green after the fixture updates.

## Review
- Changed: two read endpoints with SQL stores, one migration (rollup table, trigger, indexes, RLS), a small `pkg/lib/queue`, two route-table lines, a `DB` field threaded to `routeDeps`, typed OpenAPI, regenerated contracts, one technical page.
- Risks: the trigger makes a second rollup writer double count (documented in SCHEMA-ADDENDUM-2 and the page); `forge-qa-console.yaml` and `forge-qa-ext.yaml` were untracked, so another ticket adding the console file can conflict on merge (take both sets of paths); `schema_test.go` and the table count in `models_test.go` conflict with any other migration ticket (007, 009+).
- Follow-ups: U-002 should read `openApprovals` and `manualQueue.pending` in the shell counts; the ledger recorder tickets must not upsert `qa_ledger_daily`.
- Lessons: `tasks/lessons/general--A-003--go-test-fails-on-a-missing-package-pattern.md`.
