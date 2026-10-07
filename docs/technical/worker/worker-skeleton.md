---
title: Worker skeleton
ticket: W-001
audience: technical
related: [P-007, P-010, P-018, W-018]
updated: 2026-10-07
---
# Worker skeleton

`qa-worker` is the process that writes every stage result of a run. It listens for `com.forgeqa.run.started` and `com.forgeqa.run.resumed` on the `qa-bus`, runs the stage graph S00 to S11 through `pkg/lib/pipeline`, and keeps the work-queue item of the run in step through `pkg/lib/workqueue`. The 13 stages are stubs until their tickets land; the runner, the state machine, the awaiting and resume flow, cancellation, the budget stop and the schema check are real.

## How it works

```mermaid
sequenceDiagram
  participant API as qa-api
  participant Bus as qa-bus (Redis Streams)
  participant W as qa-worker
  participant DB as Postgres
  API->>DB: insert qa_runs (queued)
  API->>Bus: run.started
  Note over Bus: the event waits in the stream while no worker runs
  Bus->>W: run.started (consumer group)
  W->>DB: work item queued to running
  loop each stage in order
    W->>DB: run cancelled? budget left?
    W->>W: Stage.Run under span pipeline.stage and a timeout
    W->>DB: one qa_stage_results row
    W->>Bus: stage.completed
  end
  W->>DB: run status, work item done, lock released
  W->>Bus: run.finished
```

**Starting.** `Runner.Handle` loads the run (`qa_runs`), makes sure a `qa_work_queue` item exists (the API may have created it as `queued`), moves it to `running`, and builds the `RunContext`: the run, the ticket from `qa_tickets_local` when the project holds it, the merged project config (`ports.ConfigReader`), the MEMORY view within the project's `memory.injectTokens` (default 6000), every port, the ledger, the bus publisher, the previous pass and its stage rows. A project without configuration runs with defaults.

**Which stages run.** `pipeline.Plan` starts from all 13 stages in the order S00, S01, S02, S03, S03b, S04, S05, S06, S07, S08, S09, S10, S11, then cuts the list:

| Input | Effect |
|---|---|
| `phase` A, B or C | S00-S02, S03-S07 or S08-S11. Anything else (empty, `all`) means the whole pipeline. |
| `stages` (options.stages) | Only those stages. |
| `fromStage` | Drops every stage before it. Pass 2 of a ticket that starts at S09 writes S09-S11 only; the S00-S08 rows of pass 1 belong to another run and are never touched. |

A stage that earlier passes produced stays readable: `rc.Output(id)` looks in this run first, then in the previous pass.

**One stage.** For every stage the runner checks that the run is not cancelled, calls `Budget.Check`, records the stage on the work item, then runs the stage with a timeout (20 minutes; 60 for S08 and S09; `Config.StageTimeouts` overrides per stage) under the span `pipeline.stage`. It writes exactly one `qa_stage_results` row for the (run, stage) pair, adds the cost to `qa_runs.cost_usd_micros` and publishes `stage.completed`. An ok output is validated against `schemas/stage-<id>.json`; a violation is not accepted: the stage is stored as `fail` with reason `schema_invalid` and the JSON pointers of the violations, and the run stops.

A stage that already has an `ok` row (or a `skipped` row that was not a budget stop) in this run is skipped, so a redelivered event never repeats work. When a person re-enters a run in mode `retest`, `test_fix`, `replan` or `steps_rework`, `run.resumed` runs its `fromStage` again even if it has an ok row.

```mermaid
stateDiagram-v2
  [*] --> queued
  queued --> running
  running --> awaiting_clarification
  running --> awaiting_plan_approval
  running --> awaiting_steps_accept
  awaiting_clarification --> running: run.resumed
  awaiting_plan_approval --> running: run.resumed
  awaiting_steps_accept --> running: run.resumed
  running --> done
  running --> kicked_back: kicked-back
  running --> waiting_author: waiting-author
  running --> failed
  awaiting_clarification --> done: cancelled
  awaiting_plan_approval --> failed
  done --> [*]
  kicked_back --> [*]
  waiting_author --> [*]
  failed --> [*]
```

`workqueue.Queue.Transition` allows exactly the moves above plus `queued -> failed` and, from any awaiting state, `done | failed`. Anything else returns `ErrIllegalTransition` and changes nothing. Moves are compare-and-set on the previous state, so two workers cannot both win.

**How a run ends.**

| Outcome | Run status | `run.finished` overall | Work item |
|---|---|---|---|
| All stages ok or skipped | the S10 verdict's overall; `risk` without a verdict (the S11 disposition ticket owns the real value) | same | `done` |
| A stage returns `ErrAwaiting{Reason, ApprovalID, ClarificationID}` | `awaiting`; `run.awaiting` is published; no later stage runs; the ticket lock is kept | none yet | `awaiting_plan_approval` (`plan_approval`, `costly_skill`), `awaiting_steps_accept` (`steps_accept`), else `awaiting_clarification` |
| A stage fails, panics, times out, returns a bad status or a schema-invalid output | `failed` | `fail` | `failed` |
| A stage returns `kicked_back` (see `KickBack`) | `kicked_back` | `kicked_back` | `waiting-author` |
| `Budget.Check` reports the budget spent | `risk`; the stage is stored `skipped` with reason `budget` | `risk` | `done` (reason `budget`) |
| `qa_runs.status` is `cancelled` when the runner looks, before every stage | `cancelled` | `cancelled` | `done` (reason `cancelled`) |

`run.finished` is published once per run: a redelivered `run.started` for a run whose work item is already final is acknowledged and ignored. Every terminal path also releases the ticket lock (`qa_locks`).

**Awaiting and resume.** The parked stage is stored with status `awaiting`. `run.resumed` carries `runId`, `fromStage` and `actor`; the worker also needs the project, so the publisher adds `projectId` to the data (a worker that handled the run earlier remembers it as well). The runner moves the work item back to `running` and goes through the same stage list: finished stages are skipped, the awaiting stage runs again and its row is replaced, so a stage never has two rows.

**KickBack.** `pipeline.KickBack(ctx, rc, reason, commentBody, missing...)` is what S01 and S02 return when the author must act. It writes the already rendered comment through `ports.Tracker.UpsertComment` (marker `forge:qa:<ticketRef>:kickback`), adds the exclusive label `qa:needs-clarification` and removes the other exclusive `qa:*` labels, runs the `needsClarification` transition (name from `jira.transitions`) and sets `QA Status`, moves the work item to `waiting-author`, and publishes `run.kicked_back`. A transition or field the tracker does not know is logged and skipped; a failed comment or label write fails the stage.

**Concurrency and shutdown.** `QA_WORKER_CONCURRENCY` runs may execute at once. Free slots go to the project that was served least recently among those waiting, so one project that queues many runs cannot starve another. On SIGTERM the HTTP server cancels every delivery context. The runner finishes the stage it is in, stores it, starts no further stage and returns the context error; the subscriber then releases the dedupe claim and answers `RETRY`, so Dapr redelivers the event and the next worker continues after the last stored stage. The server waits up to 2 minutes for this; a stage that needs longer is cut by the runtime and recovered the same way.

**Worker down.** The API only writes the run row and publishes `run.started`; it does not need a worker. With the Redis Streams component of `deploy/dapr/components/qa-bus.yaml` the event stays in the stream until the consumer group of `qa-worker` reads it, so a run created while the worker was down stays `queued` and starts when the worker does.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET /healthz` on `QA_HEALTH_ADDR` | `{"status":"ok"}` |
| HTTP | `GET /readyz` | `{"status":"ok","checks":{"bus":"ok","db":"ok"}}`; 503 when a check fails. `db` pings Postgres; `bus` asks the sidecar `/v1.0/healthz/outbound`. |
| HTTP | `GET /dapr/subscribe`, `POST /bus/events/<type>` | The Dapr programmatic subscription for `run.started` and `run.resumed` (`bus.Subscriber.Routes`). |
| CLI | `qa-worker --version`, `--healthcheck` | `--healthcheck` probes `/healthz` and exits 0 or 1, for the container HEALTHCHECK. |
| Bus in | `com.forgeqa.run.started` | `runId`, `projectId`, `ticketRef`, `phase` as in `BUS_EVENTS.md`; optional `fromStage` and `stages`. |
| Bus in | `com.forgeqa.run.resumed` | `runId`, `fromStage`, `actor`, plus `projectId`. |
| Bus out | `stage.completed`, `run.awaiting`, `run.finished`, `run.kicked_back` | One `stage.completed` per stored row, awaiting rows included. |
| Go | `pipeline.Stage`, `pipeline.StageOutput`, `pipeline.ErrAwaiting`, `pipeline.RunContext` | A stage ticket implements `Stage` and calls `pipeline.Register(stage)` from an `init`; that replaces the stub of the same id. |
| Go | `pipeline.Runner`, `pipeline.NewRunner`, `Runner.Handle`, `Runner.Resume`, `Runner.Handlers` | |
| Go | `pipeline.Plan`, `pipeline.KickBack`, `pipeline.Limiter` | |
| Go | `pipeline.Store` (`MemStore`, `GormStore`), `workqueue.Store` (`MemStore`, `GormStore`) | |
| Go | `workqueue.Queue` (`Ensure`, `Transition`, `Touch`, `Get`), `workqueue.Allowed` | |
| Test | `pipelinetest.Run(t, ticket, stages...)` | See below. |

**Testing a stage.** `pipelinetest.Run(t, ticket, myStage{})` builds an in-memory worker (stub stages, `MemStore`, a `FakeBus` the worker subscribes to, the dev fakes of every port), seeds a queued run, publishes `run.started` and returns the harness: `h.Rows()`, `h.Row(id)`, `h.Events(type)`, `h.WorkState(t)`, `h.CurrentRun()`, `h.Deps` to script a fake, and `h.Resume(t, stage)` to continue a parked run. `pipelinetest.RunWith` takes `Options` (`Phase`, `Stages`, `FromStage`, `Mode`, `Pass`, `Prepare`).

## Data

No migration. The worker writes `qa_runs` (`status`, `cost_usd_micros`, `ended_at`), `qa_stage_results` (one row per run and stage, replaced on a rerun), `qa_work_queue` (`state`, `reason`, `stage`) and deletes the `qa_locks` row of the ticket. Every query runs inside `db.WithSystem` for the run's project, so row level security applies. `qa_bus_dedupe` holds the delivery claims.

The document of a row that did not end `ok` is not the stage output. It is `{"reason": "...", ...}`: `schema_invalid` with `violations[]`, `stage_error` with a redacted `error`, `timeout`, `budget`, `invalid_status`, `stage_not_registered`; an awaiting row holds `reason`, `approvalId` and `clarificationId`. Those rows skip the schema hook of the `StageResult` model.

## Configuration

| Key | Default | Notes |
|---|---|---|
| `QA_HEALTH_ADDR` | `:8081` | Health and Dapr subscription server. |
| `QA_WORKER_CONCURRENCY` | `2` | Runs at once. A value that is not a positive integer stops the start. |
| `QA_BUS_COMPONENT` | `qa-bus` | Dapr pub/sub component. |
| `DATABASE_URL`, `QA_DB_MAX_CONNS` | | Required; see `CONFIG-KEYS.md`. |
| `DAPR_HTTP_PORT` | `3500` | Used by the `bus` readiness check. |
| `QA_ENV` | `prod` | `dev` fills ports without an implementation with their fakes. |
| `LOG_LEVEL` | `info` | |

The three keys of the ticket already exist in `CONFIG-KEYS.md`; this ticket adds none. `pipeline.stageTimeouts` is `pipeline.Config.StageTimeouts` in code: `common.PipelineConfig` has no such field yet, so the project cannot set it.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Postgres down while a stage ends | `Handle` returns the error; the subscriber retries 5 times, then drops the delivery | `bus handler failed, delivery dropped`; the run stays `running`; start it again with `run.resumed` |
| Event publish fails | Retried 3 times, then logged; the row is the record, the run goes on | `event not published` |
| Worker stopped with SIGTERM mid-run | The stage in progress is stored, the delivery is released and answered `RETRY`; Dapr redelivers and the next worker skips the finished stages | `run already finished` is never logged for it; no duplicate rows |
| Worker killed (SIGKILL, OOM) mid-run | The subscriber keeps the dedupe claim, so Dapr's redelivery is acknowledged without running. The run stays `running` with the rows written so far. `run.started` published again with a new event id continues it after the last stored stage | A run `running` with no progress; a stale-run sweeper is not part of this ticket |
| Stage panics | Recovered; stage `fail`, reason `stage_error` | Error log with `error_code=stage_error` |
| Stage exceeds its timeout | Context cancelled; stage `fail`, reason `timeout` | `error_code=timeout` |
| A stage is not registered | Stage `fail`, reason `stage_not_registered` | Row and `run.finished` overall `fail` |
| `fromStage` or `stages` names an unknown stage, or leaves nothing to run | The run is finished as `failed` | `run.finished` overall `fail`, work item reason holds the cause |
| `run.resumed` without `projectId` for a run this worker has not handled | Error, retried, then dropped | `run.resumed ... carries no projectId` |
| `run.started` without `runId` or `projectId`, or with an unknown `fromStage` | Logged and acknowledged; nothing to retry | `event dropped` |
| Run id unknown | Error, retried, then dropped | `pipeline: run not found` |

## Observability

Logs are JSON with `service`, `module`, `run_id`, `project_id` and `stage`; they never carry ticket bodies, prompts or tokens (error text is passed through the redactor). Span `pipeline.stage` (attribute `stage`) per stage. Metrics: `forgeqa_stage_duration_ms{stage,status}`, `forgeqa_runs_finished_total{project_id,mode,overall}`, `forgeqa_kicked_back_total{project_id,reason}`, `forgeqa_budget_stops_total{project_id}`. The bus counters are those of `pkg/lib/bus`.

## Run and test locally

```bash
go test ./pkg/lib/pipeline/... ./pkg/lib/workqueue/... ./cmd/qa-worker/...

# Postgres stores (make compose-up, make schema)
go test -tags integration ./pkg/lib/pipeline/... ./pkg/lib/workqueue/...

# Real daprd and Redis Streams: publish with no worker, start the worker, see the run finish
go test -tags workerintegration -run WorkerIntegration ./cmd/qa-worker
```

To run the process: `QA_ENV=dev DATABASE_URL=... dapr run --app-id qa-worker --app-port 8081 --resources-path deploy/dapr/components -- go run ./cmd/qa-worker`. Until the real image replaces the `qa-worker` placeholder in `deploy/compose/dapr/docker-compose.dapr.yml`, the compose service is still the bus probe.
