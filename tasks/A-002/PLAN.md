---
ticket: A-002
prompt: IMPLEMENT A-002
branch: warp/A-002-FQA-273
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:00
---
# A-002 — Runs API: start (lock, pass, idempotency), list, detail, SSE, cancel, resume

## Goal
`pkg/lib/runs` (service, SSE fan-out hub) and `cmd/qa-api/handlers/runs` (HTTP): start a run under the per-ticket lock with pass numbering and idempotency, start a phase, list, detail, stage outputs, SSE events, cancel and resume.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestRuns_AC1_startCreatesQueuedRunLockAndEvent` | `go test ./pkg/lib/runs/... ./cmd/qa-api/... -run Runs_AC1` | pending |
| AC-2 | `TestRuns_AC2_lockedIs409AndMissingProjectIs422` | `-run Runs_AC2` | pending |
| AC-3 | `TestRuns_AC3_otherProjectRunIs404WithoutLeak` | `-run Runs_AC3` | pending |
| AC-4 | `TestRuns_AC4_detailMatchesRunPassFixture` | `-run Runs_AC4` | pending |
| AC-5 | `TestRuns_AC5_sseReplaysHeartbeatsAndEndsOnFinished` | `-run Runs_AC5` | pending |
| AC-6 | `TestRuns_AC6_phaseCNeedsAcceptedSteps` | `-run Runs_AC6` | pending |
| AC-7 | every `TestRuns_*` case | `go test ./pkg/lib/runs/... ./cmd/qa-api/... -run Runs` | pending |

## Files (inside the lock units or the append-only list)
- `pkg/lib/runs/` — service, hub, errors, types, tests.
- `cmd/qa-api/handlers/runs/` — handlers, SSE, tests.
- `cmd/qa-api/routes.go`, `pkg/lib/auth/routes.go` — one mount line, one rule per route (append-only).
- `api/openapi/forge-qa.yaml` — runs paths and schemas (my entries).
- `docs/technical/api/runs-api.md`, `tasks/A-002/`.

## Steps
- [x] 1. Read ticket, spec, ports, auth, httpx, db, bus.
- [ ] 2. `pkg/lib/runs` service: start, phase, get, list, stages, cancel, resume.
- [ ] 3. Hub (bus fan-out) and stage replay.
- [ ] 4. Handlers, SSE, error mapping.
- [ ] 5. Route mount, auth rules, OpenAPI.
- [ ] 6. Tests per AC (dbtest + FakeBus).
- [ ] 7. Docs page.
- [ ] 8. Verify, RESULT.json, push.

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
- `cmd/qa-api/router.go` builds `routeDeps` without `Runs`; constructing `runs.Service` from the pool, bus publisher and subscriber is composition-root work outside this ticket's locks. The routes mount as soon as `routeDeps.Runs` is set.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled at the end -->
