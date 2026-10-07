---
ticket: W-001
prompt: Implement W-001
branch: warp/W-001-FQA-250
status: pr-open            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:55
---
# W-001 — Worker skeleton: bus subscriber, pipeline runner, awaiting/resume, stub stages

## Goal
`cmd/qa-worker` becomes the real worker process (health :8081, Dapr subscription server on the same port) and `pkg/lib/pipeline` + `pkg/lib/workqueue` give it a runner that executes S00-S11 stub stages, parks on awaiting, resumes, cancels, respects the budget and fails closed on schema violations.

## Acceptance criteria → tests
| AC | Test names | Command | Status |
|---|---|---|---|
| AC-1 | `TestPipeline_AC1_StubRunWritesThirteenRowsAndFinishesOnce`, `TestPipeline_AC1_RedeliveryOfAFinishedRunDoesNothing`, `TestPipelineIntegration_AC1_StubRunPersistsThirteenRowsInPostgres` (tag `integration`) | `go test ./pkg/lib/pipeline/... -run AC1` | pass |
| AC-2 | `TestPipeline_AC2_FromStageWritesOnlyLaterRowsAndLeavesPassOneAlone`, `TestPipeline_AC2_LaterStagesReadThePreviousPassOutput` | `go test ./pkg/lib/pipeline/... -run AC2` | pass |
| AC-3 | `TestPipeline_AC3_*` | `go test ./pkg/lib/pipeline/... -run AC3` | pass |
| AC-4 | `TestPipeline_AC4_*` | `go test ./pkg/lib/pipeline/... -run AC4` | pass |
| AC-5 | `TestWorker_AC5_*` (cmd/qa-worker), `TestWorkerIntegration_AC5_*` (tag `workerintegration`, real daprd + Redis Streams) | `go test ./cmd/qa-worker -run AC5` | pass |
| AC-6 | `TestPipeline_AC6_*`, `TestPipelineIntegration_AC6_*` | `go test ./pkg/lib/pipeline/... -run AC6` | pass |
| AC-7 | `TestPipeline_AC7_*`, `TestWorkqueue_AC1_*`, `TestWorker_AC7_*` | `go test ./pkg/lib/pipeline/... ./cmd/qa-worker/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/workqueue/` — state machine, `Queue`, `MemStore`, `GormStore`
- `pkg/lib/pipeline/` — `Stage`, `RunContext`, `Runner`, `Plan`, registry, 13 stubs, `KickBack`, `Limiter`, stores (`MemStore`, `GormStore`), event decoding
- `pkg/lib/pipeline/pipelinetest/` — `pipelinetest.Run(t, ticket, stages...)`
- `cmd/qa-worker/` — `main.go`, health server, wiring (`wire.go` stays the composition root)
- `docs/technical/worker/worker-skeleton.md`

## Steps
- [x] 1. Read ticket, PIPELINE.md, BUS_EVENTS.md, ports, db models
- [x] 2. `pkg/lib/workqueue` — proves AC-1 (queue state), AC-7
- [x] 3. `pkg/lib/pipeline` runner, stubs, awaiting/resume, cancel, budget, schema check — proves AC-1..AC-4, AC-6, AC-7
- [x] 4. `KickBack`, `pipelinetest`
- [x] 5. `cmd/qa-worker` process: health, subscriber, shutdown — proves AC-5, AC-7
- [x] 6. Real-bus proof of AC-5 (daprd + Redis Streams)
- [x] 7. Technical page
- [x] 8. `make check`, self-review, RESULT.json, PR

## Decisions
- The runner talks to Postgres through a small `pipeline.Store` and `workqueue.Store`, each with a `MemStore` (unit tests, `pipelinetest`) and a `GormStore` (the process, `-tags integration` tests). Source: ticket "FakeBus and Fake stages" and the P-007 `WithSystem` rule.
- The stage list is `Plan(phase, options.stages, fromStage)` over the canonical order; `options.stages` is read from an optional `stages` key of `run.started` because `qa_runs` has no options column.
- A stage with an ok row (or a skipped row that was not a budget stop) in the same run is skipped; that is what makes redelivery and resume idempotent. `run.resumed` re-runs its `fromStage` in modes retest, test_fix, replan and steps_rework (ticket: "unless mode requires re-run").
- Only ok outputs are validated against `schemas/stage-<id>.json` (AC-6). Rows of other statuses hold `{reason,...}` and skip the model's schema hook.
- Cancellation is read from `qa_runs.status` before every stage, including the first. A cancelled run ends with work state `done` (reason `cancelled`) and `run.finished` overall `cancelled`.
- Final-state guard for "run.finished fires once": the work item must not already be final when a delivery starts; the runner then moves it final once and publishes.
- Concurrency: own `Limiter` (no `x/sync` in go.mod) that hands freed slots to the least recently served project. Handlers block while holding a slot, so the Dapr delivery stays open until the run parks or ends.
- Shutdown: the HTTP server's `BaseContext` is the process context; the runner runs a stage under `WithoutCancel` plus its timeout, so the stage finishes, and returns `ctx.Err()` before the next one; the subscriber answers RETRY.
- `qa-worker` requires `DATABASE_URL`; `QA_ENV=dev` still fills missing ports with fakes through the existing `wire.go`, which stays unchanged.
- AC-5 is proven twice: a simulated sidecar in `cmd/qa-worker` (always runs) and a real daprd 1.14.4 + Redis Streams test behind `-tags workerintegration` (Redis logical DB 14 so other suites are untouched).

## Verification
- `go test -race ./pkg/lib/pipeline/... ./pkg/lib/workqueue/... ./cmd/qa-worker/...`: ok.
- `DATABASE_URL=postgres://.../forgeqa_w001 go test -tags integration ./pkg/lib/pipeline/... ./pkg/lib/workqueue/...`: ok (migrations 001-005 applied with `scripts/install-schema.sh`).
- `go test -tags workerintegration -run WorkerIntegration ./cmd/qa-worker`: ok against compose Redis and `daprio/daprd:1.14.4`.
- `golangci-lint run` over the three trees (also with the integration tags): clean. `go run ./cmd/docs-check`: ok.
- `make check` with Node v22.22.2: exit 0.

## Review
Self-review of the diff: everything is inside `cmd/qa-worker`, `pkg/lib/pipeline`, `pkg/lib/workqueue`, `tasks/W-001`, `tasks/lessons` (new file) and `docs/technical/worker/worker-skeleton.md`. Found and fixed during review: an unfiltered `run_id` query that let another project of the tenant read a run; a cancel before the first stage that tried `queued -> done`; the stub S06 output that broke its own schema; the delivery context that never ended, which would have dropped instead of retried.

## Blockers
- `deploy/compose` still starts the bus probe as `qa-worker`; swapping in this process needs a Dockerfile and a compose edit outside the W-001 locks.
- A SIGKILLed worker leaves its bus dedupe claim, so the redelivery does not rerun the event (bus/recovery tickets).
- `run.resumed` needs `projectId` in its data and `run.started` may carry `stages`; neither key is in `BUS_EVENTS.md`, which a test keeps equal to the catalog (bus ticket).
- `common.PipelineConfig` has no `stageTimeouts`; timeouts come from `pipeline.Config`.
