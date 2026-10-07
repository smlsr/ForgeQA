---
ticket: A-003
prompt: Implement A-003
branch: warp/A-003-FQA-325
status: verifying           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:20
---
# A-003 — Work queue API and dashboard counters

## Goal
`GET /v1/queue/work` (screen 02, agent queue) and `GET /v1/dashboard` (screen 01 counters): read-only, project scoped, every query bounded by an index.

## Acceptance criteria -> tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestWork_AC1_RunningAndClarificationParkedItems`, `TestWork_AC1_ApprovalParkedItemCarriesTheApprovalID`, `TestWork_AC1_PostgresJoinsRunsAndTheAwaitedClarificationOrApproval` | `go test ./cmd/qa-api/... -run Work` (+ `-tags integration`) | pass |
| AC-2 | `TestWork_AC2_OtherTenantGets404AndNothingLeaks`, `TestDashboard_AC2_OtherTenantGets404AndNoCountersLeak`, `TestWork_AC2_PostgresHidesOtherTenantsRows`, `TestRouter_WorkAndDashboardOverPostgres` | `go test ./cmd/qa-api/... -run 'Work|Dashboard'` | pass |
| AC-3 | `TestDashboard_AC3_WindowsSplitTodayFromTheMonth`, `TestDashboard_AC3_CostTodayAndMonthFromTheIndexedLedgerRange`, `TestDashboard_AC3_ExplainShowsIndexUseForEveryCounterQuery`, `TestWork_ExplainShowsTheListUsesTheQueueIndexes` | `go test -tags integration ./cmd/qa-api/handlers/... -run 'Work|Dashboard'` | pass |
| AC-4 | `TestWork_AC4_UnknownStateIs422ListingTheValidStates`, `TestWork_AC4_ParseStateRejectsAnUnknownStateAndListsTheValidOnes`, `TestWork_AC4_PostgresRoundTripThroughTheHandler` | `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run Work` | pass |
| AC-5 | the command itself plus `TestWork_AC5_*` (state filter and groupings follow the shared state machine) | `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run 'Work|Dashboard'` | pass |

## Files
- Lock units: `cmd/qa-api/handlers/queue`, `cmd/qa-api/handlers/dashboard`, `tasks/A-003`, `docs/technical/api/work-queue-api-dashboard-counters.md`
- Shared, append-only: `cmd/qa-api/routes.go`, `pkg/lib/auth/routes.go`, `api/openapi/forge-qa.yaml`, `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`, `db/migrations/008_rollups.sql` (+ README row)
- Outside the locks, forced (see Decisions): `pkg/lib/queue`, `cmd/qa-api/router.go`, `pkg/lib/db/schema_test.go`, `packages/contracts/src/generated/{queue,dashboard}.ts` + `manifest.json`, `packages/testing/src/fixtures/manual.ts`, `apps/web/console/src/api/dashboard.test.tsx`

## Steps
- [x] 1. Read ticket, schema 001-006, workqueue state machine, auth chain, OpenAPI merge
- [x] 2. `008_rollups.sql`: indexes and `qa_ledger_daily`
- [x] 3. `handlers/queue`: handler, keyset cursor, Postgres store
- [x] 4. `handlers/dashboard`: handler, windows, Postgres store
- [x] 5. Wire in `routes.go`, route rules, `router.go` DB option
- [x] 6. `pkg/lib/queue` (state parsing and groupings) for the AC-5 command
- [x] 7. Tests: unit (fake store behind the real auth chain) and integration (Postgres, RLS, EXPLAIN)
- [x] 8. OpenAPI schemas, regenerate `packages/contracts`, fix the two consumers the stricter contract broke
- [x] 9. Technical page, schema addendum, README row
- [x] 10. `make check`, RESULT.json, PR

## Decisions
- **Cost without a rollup table.** The ticket asks for a table `qa_ledger_daily` kept by the ledger recorder. The recorder is another ticket's code and a new table needs a model, policies and test changes outside the locks. Built instead: the composite index `qa_work_ledger_project_day (project_id, created_at)` that makes today's and the month's cost one range scan (what AC-3 tests with EXPLAIN), plus the view `qa_ledger_daily` with the ticket's columns for per-day reads (`security_invoker`, so RLS applies). If the ledger recorder later maintains a real table, only the view definition changes.
- **Migration number 008.** The ticket names `008_rollups.sql`; `007` is not on main. `install-schema.sh` applies by file order, so the gap is harmless; `pkg/lib/db/schema_test.go` now expects `001..006,008`. Whoever adds `007` adds it to that list.
- **OpenAPI file.** `api/openapi/forge-qa-console.yaml` is not live on main (only the frozen copy in `FORGEQA/spec/openapi`), and a live file replaces the frozen one in the contracts generator, so creating a partial console file would drop every other console path. The two operations and their schemas are in the live `forge-qa.yaml`, which the generator merges first.
- **DB reaches handlers through `routeDeps.DB`.** `routeDeps` had no database. `routerOptions.DB` (set by `loadRouterOptions` from the pool it already opens) feeds it; without `DATABASE_URL` the two routes are not mounted (404), the same degraded mode as the other project routes.
- **`pkg/lib/queue`.** AC-5 runs `./pkg/lib/queue/...`, which does not exist (the state machine is `pkg/lib/workqueue`). It now exists as the read side: `ParseState`, `Awaiting`, `InFlight`, tested against `workqueue`.
- **In flight** = `running` plus `awaiting_*`. **SLA at risk** = open manual item due within 4 hours or overdue (config key `manualQueue.slaHours` is the SLA length, not the warning window). **Budget** = `budget.perDayUsd` times the days of the month: no monthly key exists in `project-config.json`. **Verdict time** = `ended_at`, else `started_at`. **Integrity failure** = a verdict whose `payload.integrity[]` has `passed: false`. **Pass rate** = passes over `pass|fail|risk|kicked_back` verdicts of 30 days.
- **Stricter contract broke two consumers**, fixed minimally: `packages/testing` fixture `seedWorkItems` (rows now carry `ticketRef`, `updatedAt` and the real state `kicked-back`) and `apps/web/console/src/api/dashboard.test.tsx` (bodies that satisfy the dashboard contract).

## Blockers
- None for the ACs. `deploy/compose` and the console dashboard screen (U-002) still need to point at the real endpoints; out of scope.

## Verification
- `go test -race ./pkg/lib/queue/... ./cmd/qa-api/... -run 'Work|Dashboard'`: ok.
- `go test -tags integration -count=1 ./cmd/qa-api/... ./pkg/lib/queue/... ./pkg/lib/db/... ./pkg/lib/auth/...` on a scratch database with 001-006 and 008: ok. `scripts/install-schema.sh --verify`: ok.
- EXPLAIN with sequential scans disabled: every counter query and the list query use an index; the cost query uses `qa_work_ledger_project_day`.
- `pnpm turbo run lint typecheck test --filter=@forge-qa/console --filter=@forge-qa/testing --filter=@forge-qa/contracts --filter=@forge-qa/platform` (Node 22.22.2): 15 of 15 tasks ok.
- `golangci-lint run`, `scripts/forbidden.sh`, `go run ./cmd/docs-check`, `gitleaks detect --no-git`: clean.

## Review
Self-review: handlers read only, project from the verified context, no query takes a tenant or project from the request, errors return no store detail, no commented code. Re-read the diff of the out-of-lock files: each is the smallest change the contract or migration forced.
