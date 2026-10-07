---
ticket: A-002
prompt: IMPLEMENT A-002
branch: warp/A-002-FQA-273
status: verifying           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:00
---
# A-002 — Runs API: start (lock, pass, idempotency), list, detail, SSE, cancel, resume

## Goal
`pkg/lib/runs` (service, SSE fan-out hub) and `cmd/qa-api/handlers/runs` (HTTP): start a run under the per-ticket lock with pass numbering and idempotency, start a phase, list, detail, stage outputs, SSE events, cancel and resume.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestRuns_AC1_startCreatesQueuedRunLockAndEvent` | `go test -tags integration ./pkg/lib/runs/... ./cmd/qa-api/... -run Runs_AC1` | pass |
| AC-2 | `TestRuns_AC2_lockedIs409AndMissingProjectIs422` | `-run Runs_AC2` | pass |
| AC-3 | `TestRuns_AC3_otherProjectRunIs404WithoutLeak` | `-run Runs_AC3` | pass |
| AC-4 | `TestRuns_AC4_detailMatchesRunPassFixture` | `-run Runs_AC4` | pass |
| AC-5 | `TestRuns_AC5_sseReplaysHeartbeatsAndEndsOnFinished` | `-run Runs_AC5` | pass |
| AC-6 | `TestRuns_AC6_phaseCNeedsAcceptedSteps` | `-run Runs_AC6` | pass |
| AC-7 | every `TestRuns_*` case | `go test -tags integration ./pkg/lib/runs/... ./cmd/qa-api/... -run Runs` | pass |

## Files (inside the lock units or the append-only list)
- `pkg/lib/runs/` — service, hub, errors, types, tests.
- `cmd/qa-api/handlers/runs/` — handlers, SSE, tests.
- `cmd/qa-api/routes.go`, `pkg/lib/auth/routes.go` — one mount line, one rule per route (append-only).
- `api/openapi/forge-qa.yaml` — runs paths and schemas (my entries).
- `docs/technical/api/runs-api.md`, `tasks/A-002/`.

## Steps
- [x] 1. Read ticket, spec, ports, auth, httpx, db, bus.
- [x] 2. `pkg/lib/runs` service: start, phase, get, list, stages, cancel, resume.
- [x] 3. Hub (bus fan-out) and stage replay.
- [x] 4. Handlers, SSE, error mapping.
- [x] 5. Route mount, auth rules, OpenAPI.
- [x] 6. Tests per AC (dbtest + FakeBus).
- [x] 7. Docs page.
- [x] 8. Verify, RESULT.json, push.

## Decisions
- Persistence is GORM over `qa_runs`, `qa_locks`, `qa_work_queue`, `qa_audit` inside `db.WithTenant`, so row level security scopes every query. There is no separate store port; tests use `dbtest`.
- The lock row is the serialization point: insert with `ON CONFLICT DO NOTHING` inside the start transaction; pass numbering reads the ticket's runs after the lock is held, so two starts cannot take the same pass. An expired lock row is taken over.
- `run.started` is published after the commit. A publish failure marks the run `failed`, releases the lock and returns 500, so a ticket is never locked by a run the worker never heard of.
- `fromStage` defaults to the first stage of the run (`S00`, or the first stage of the phase) so the event always carries it. The run.started data also carries `stages`, `dryRun` and `planApproval` when set (extra keys are allowed by the catalog; the worker reads `stages`).
- Run reads (detail, stages, events, cancel, resume) are not `Project: true` routes: the IDOR fixture calls them with a token and no `X-Forge-Project`. Access is decided per run: the header project must equal the run's project, or without a header the caller must be tenant/platform admin, list the run's project in the token, or be a project member. Anything else is the same 404 `run not found`.
- `POST /v1/runs` and `/v1/phases/run` are not `Project: true` either, so a missing `X-Forge-Project` reaches the handler and is 422 `project_required` as the ticket says.
- `trigger` accepts `console` and `ci` (the ticket lists them; `common.Trigger` does not), validated in `pkg/lib/runs`.
- SSE event ids are the 1-based position of a stage result by `started_at, id`; `Last-Event-ID` replays the ones after it. Live `stage.completed` events continue the numbering. A client that connects to a finished run gets the replay and a synthesized `run.finished`, then the stream closes.
- Cancel of a finished-but-not-cancelled run is 409 `not_cancellable`; cancel of a cancelled run is 200 without a second event. Resume of a run that is already running from the same `fromStage` returns it unchanged; any other non-awaiting state is 409 `not_awaiting`.

## Blockers
- `packages/contracts` (generated from `api/openapi`) is regenerated with `pnpm gen`: the checked-in `runs.ts`, `phases.ts` and `manifest.json` change because the OpenAPI runs entries are mine. That directory is outside this ticket's lock list; the drift test (U-016) requires the regeneration in the same change.
- `from` and `to` of `GET /v1/runs` are described in the operation text and not declared as query parameters: a generated query key named `from` fails `packages/contracts/test/imports.test.ts` (lesson `api--A-002--openapi-query-key-from-trips-contracts-scan`).
- `cmd/qa-api/router.go` builds `routeDeps` without `Runs`; constructing `runs.Service` from the pool, bus publisher and subscriber is composition-root work outside this ticket's locks. The routes mount as soon as `routeDeps.Runs` is set.

## Re-plans
<!-- none yet -->

## Verification
- AC-1..AC-7: `go test -tags integration -count=1 ./pkg/lib/runs/... ./cmd/qa-api/... -run Runs` pass (36 service and hub tests, 15 handler tests, one real-connection concurrency test); `go test -race -count=1 ./cmd/... ./pkg/lib/auth/... ./pkg/lib/runs/... ./pkg/lib/httpx/...` pass; coverage 89.8 % (`pkg/lib/runs`) and 83.9 % (`handlers/runs`).
- Mutation check: removing the membership check in `Service.visible` makes `TestRuns_AC3_otherProjectRunIs404WithoutLeak` fail with a 200 that leaks the run.
- `make fmt-check vet forbidden` equivalents exit 0; `golangci-lint run ./pkg/lib/runs/... ./cmd/qa-api/... ./pkg/lib/auth/...` no findings; `go run ./cmd/docs-check` ok.
- Contracts: `pnpm gen` then `pnpm test` (41 tests), `pnpm typecheck` and `pnpm turbo run lint --filter=@forge-qa/contracts` pass.
- Database: scratch Postgres 16 `forgeqa_a002` with `scripts/install-schema.sh` (001-006, 009); `DATABASE_URL` points at it for the tests.
- Behaviour diff vs `origin/main`: `/v1/runs*` and `/v1/phases/run` routes did not exist in the Go router; they were OpenAPI only. Nothing else changes.
- `make check` as a whole was not run: the MkDocs build needs a Docker socket this VM lacks; each other gate was run on its own.
