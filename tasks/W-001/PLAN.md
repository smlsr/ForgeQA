---
ticket: W-001
prompt: Implement W-001
branch: warp/W-001-FQA-250
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:55
---
# W-001 — Worker skeleton: bus subscriber, pipeline runner, awaiting/resume, stub stages

## Goal
`cmd/qa-worker` becomes the real worker process (health :8081, Dapr subscription server on the same port) and `pkg/lib/pipeline` + `pkg/lib/workqueue` give it a runner that executes S00-S11 stub stages, parks on awaiting, resumes, cancels, respects the budget and fails closed on schema violations.

## Acceptance criteria → tests
| AC | Test names | Command | Status |
|---|---|---|---|
| AC-1 | `TestPipeline_AC1_StubRunWritesThirteenRowsAndFinishesOnce`, `TestPipeline_AC1_RedeliveryOfAFinishedRunDoesNothing`, `TestPipelineIntegration_AC1_StubRunPersistsThirteenRowsInPostgres` (tag `integration`) | `go test ./pkg/lib/pipeline/... -run AC1` | pending |
| AC-2 | `TestPipeline_AC2_FromStageWritesOnlyLaterRowsAndLeavesPassOneAlone`, `TestPipeline_AC2_LaterStagesReadThePreviousPassOutput` | `go test ./pkg/lib/pipeline/... -run AC2` | pending |
| AC-3 | `TestPipeline_AC3_*` | `go test ./pkg/lib/pipeline/... -run AC3` | pending |
| AC-4 | `TestPipeline_AC4_*` | `go test ./pkg/lib/pipeline/... -run AC4` | pending |
| AC-5 | `TestWorker_AC5_*` (cmd/qa-worker), `TestWorkerIntegration_AC5_*` (tag `workerintegration`, real daprd + Redis Streams) | `go test ./cmd/qa-worker -run AC5` | pending |
| AC-6 | `TestPipeline_AC6_*`, `TestPipelineIntegration_AC6_*` | `go test ./pkg/lib/pipeline/... -run AC6` | pending |
| AC-7 | `TestPipeline_AC7_*`, `TestWorkqueue_AC1_*`, `TestWorker_AC7_*` | `go test ./pkg/lib/pipeline/... ./cmd/qa-worker/...` | pending |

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
- [ ] 5. `cmd/qa-worker` process: health, subscriber, shutdown — proves AC-5, AC-7
- [ ] 6. Real-bus proof of AC-5 (daprd + Redis Streams)
- [ ] 7. Technical page
- [ ] 8. `make check`, self-review, RESULT.json, PR

## Decisions
- (filled in at the end)

## Blockers
- (filled in at the end)
