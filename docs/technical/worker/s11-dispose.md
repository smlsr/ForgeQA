---
title: S11 dispose
ticket: W-021
audience: technical
related: [W-001, W-027, C-008, C-011]
updated: 2026-10-07
---
# S11 dispose

Stage S11 is the last stage of a run. It turns the S10 verdict into every output of the run, decides where the run goes next, and leaves the plan for the tracker and source-host writes. It lives in `pkg/lib/stages/s11dispose` and uses the render engine in `pkg/lib/render` (templates in `templates/render`).

Everything rendered comes from the run bundle, so the console, Jira and the pull request tell the same story. The worker never calls the tracker or the source host from this stage: it writes a plan, and `qa-poller` performs it when `run.finished` arrives, so a slow vendor never holds a worker.

## How it works

```mermaid
flowchart TD
  V[S10 verdict + bundle outputs] --> R[render: jira_comment, pr_comment, verdict_json, check_summary, slack]
  R --> DB[(qa_output_renders: jira_comment, pr_comment, verdict_json)]
  V --> D{overall}
  D -->|pass or risk| S{skipWhen: clean pass?}
  S -->|no| Q[ManualQueue.Enqueue]
  S -->|yes| SK[queueState skipped]
  D -->|fail or kicked_back| K[work item kicked-back, no manual row]
  Q --> P[WritePlan in 11-report.json]
  SK --> P
  K --> P
  S08[S08 testsAdded] --> A[library.Register candidate + inventory ac map]
  A --> P
  P --> B[bundle: 11-report.json, bundle.json]
  B --> E[events: queue.enqueued or run.kicked_back]
  E --> RUN[runner: release lock, publish run.finished once]
  RUN --> POLL[qa-poller performs the WritePlan]
```

**Order inside the stage.** Load the verdict and the bundle outputs, render, store the renders, decide the disposition (a manual-queue row is written here), build the plan, register authored tests, write `11-report.json` and `bundle.json`, close the ledger, tell the learner, and last move a FAIL to kicked-back and publish `queue.enqueued` or `run.kicked_back`. Moving the FAIL work item is the only step after the bundle write that can fail the stage, and it is last, so a retry repeats no earlier side effect except the idempotent ones listed under failure modes.

**Lock and `run.finished`.** The pipeline runner already releases the ticket lock and publishes `run.finished` exactly once when the last stage ends (W-001). S11 does not repeat either; it makes sure the state the runner needs is right: the verdict's overall is what `run.finished` carries, with `prRef` when the run has a pull request, and a FAIL's work item is already final so the runner leaves it alone.

## Disposition

| Verdict overall | Work item | `qa_manual_queue` | Events from S11 | Label set |
|---|---|---|---|---|
| `pass` | `done` (runner) | one pending row, unless `manualQueue.skipWhen=pass_and_no_risk` and no AC is `risk` | `queue.enqueued` | `qa:pass` |
| `risk` | `done` (runner) | one pending row | `queue.enqueued` | `qa:risk` |
| `fail` | `kicked-back` (S11) | none (Q6) | `run.kicked_back` | `qa:fail` |
| `kicked_back` | `kicked-back` (S11) | none | `run.kicked_back` | `qa:needs-clarification` |

The label is exact: one of the five exclusive labels is set and the other four are in `remove`, in the order `qa:pass`, `qa:fail`, `qa:risk`, `qa:queued-manual`, `qa:needs-clarification`. A `pass` or `risk` run that enters the manual queue keeps its verdict label; `qa:queued-manual` is only ever removed by S11. An overall of `running` has no label and fails the stage.

`run.kicked_back` carries `reason` `verdict_fail` or `verdict_kicked_back` and `missing`, the ids of the criteria that did not pass. `queue.enqueued` carries `slaDueAt`, now plus `manualQueue.slaHours` (default 24).

## The write plan

`11-report.json` is the stage output. It follows `schemas/stage-S11.json` and adds `overall`, `queueId`, `writePlan`, `assets` and `assetErrors`.

| Part | Content |
|---|---|
| `writePlan.tracker` | `key`, `comment` (marker `forge:qa:<ticketRef>`, render id of `jira_comment`), `fields`, `labels{set, remove}`, `transition`. Absent for a ticketless run. |
| `writePlan.scm.check` | Check `forge-qa` on the run's commit: `success` (pass), `failure` (fail), `neutral` (risk, kicked_back), with the `check_summary` text. Only for a linked run with a commit. |
| `writePlan.scm.comment` | Pull request comment (marker `forge:qa:<ticketRef>:pr`, render id of `pr_comment`). Planned whenever `ref.prUrl` is set. |
| `writePlan.notifications` | One entry per enabled project notification that subscribes to `run.finished`, `run.kicked_back` or `queue.enqueued` for this outcome, with the Slack text. `targetRef` is a secret reference name, never the target. |
| `writePlan.wouldWrite` | `true` for a ticketless run. |

Field names are logical (`qaStatus`, `qaPass`, `qaRunId`, `qaEvidence`, `qaTaskComplexity`, `qaTestingComplexity`, `qaBlastRadius`) and map to tracker field ids through `jira.fields`. Transitions are `qaPassed`, `qaFailed`, `qaRisk` and `needsClarification`, mapped through `jira.transitions`; an unmapped name is passed on as it is and the poller treats an unknown transition as a warning.

**Ticketless runs.** A run is ticketless when its stored ticket has no tracker key, or no ticket is stored and the reference is not shaped like a tracker key. The plan has no tracker part and no check; `wouldWrite` in the report lists what a linked run would have written (`tracker.comment`, `tracker.labels`, `tracker.fields`, `tracker.transition`, `scm.check`), and the Jira comment carries the "Would write" notice. The pull request comment is planned only when `ref.prUrl` exists.

`commentIds` and `checkIds` stay empty: the poller owns the real writes and records their ids.

## Authored tests

For each path in S08 `testsAdded`, S11 reads the file (`ContentSource`; by default `ports.Scm.GetFile` at the run's branch, else commit), finds the S06 plan case whose `path` equals it for the skill and the criteria, and registers it with `library.Register` as a candidate with provenance `{runId, ticketRef, stepsRev, acIds}` and a fingerprint. The library publishes `asset.registered`. The tests are then linked to their criteria in `qa_inventory_ac_map` through `Inventory.MapTests`. A test with no matching plan case gets the skill `unclassified` and no criteria.

A test that cannot be read or registered is listed in `assetErrors` and logged; it never fails the run.

## Render engine

`render.Engine` implements `ports.Renderer` and renders five kinds. Inputs are the bundle (verdict, ticket, stage outputs), the run row (commit, pull request link) and, from `render.Input`, the earlier passes, the open clarifications and the ticketless flag. The same input gives the same text.

| Kind | Stored | Template |
|---|---|---|
| `jira_comment` | `qa_output_renders` | `jira_comment.md.tmpl`: marker, header (pass, commit, overall, duration, cost), AC matrix (status, steps revision, skills, evidence links), gates, scores, failure classification, integrity failures, accepted risks, pass history, open clarifications, notes, links |
| `pr_comment` | `qa_output_renders` | `pr_comment.md.tmpl`: AC matrix, gates, accepted steps revision, ledger line |
| `verdict_json` | `qa_output_renders` | The verdict as indented JSON |
| `check_summary` | in the plan | `check_summary.tmpl` |
| `slack` | in the plan | `slack.tmpl` |

Evidence links are signed URLs when a `Linker` is configured and answers, else console deep links to `/qa/runs/<id>/outputs/bundle?file=<key>`. Free text from the bundle is redacted (`pkg/util/redact`), flattened for table cells, and stripped of `-->` and angle brackets, so a note cannot close the marker comment or inject markup.

## Interfaces

| Interface | Purpose | Implementation |
|---|---|---|
| `RenderStore` | `Put(project, run, kind, body)` replaces the row of (run, kind) | `MemRenderStore`; the Postgres store over `qa_output_renders` is wired with qa-worker |
| `AssetRegistrar` | `Register(run, asset)` | `*library.Library` |
| `ContentSource` | Reads an authored test file | `ports.Scm` by default |
| `Inventory` | Maps tests to criteria | `MemInventory`; Postgres store wired with qa-worker |
| `History` | Earlier passes for the history table | none yet; without it the table lists this pass only |
| `Learner` | `RunFinished(run, verdict)` (W-026) | none yet; a failure is logged, never fatal |
| `ports.ManualQueue` | `Enqueue(verdict)` | the A-007 queue; `fakes.ManualQueue` in tests |

Register the stage in the worker with `pipeline.Register(stage)` after `s11dispose.New(cfg)`.

## Data and config

No migration. S11 writes `qa_output_renders` (one row per run and kind), `qa_manual_queue` through the port, `qa_test_assets` and `qa_test_asset_versions` through the library, `qa_inventory_files` and `qa_inventory_ac_map` through `Inventory`, and one `qa_work_ledger` row (kind `tool`, stage S11, zero cost, wall time, ticket and pull request references).

Project keys it reads: `manualQueue.skipWhen`, `manualQueue.slaHours`, `jira.fields`, `jira.transitions`, `notifications[]`. No key is added.

## Failure modes

| Failure | Behaviour |
|---|---|
| No S10 verdict | Stage fails with `ErrNoVerdict`; nothing is stored, queued or published |
| Overall `running` or an unknown value | Stage fails; no label exists for it |
| Render or render-store error | Stage fails before any queue row is written |
| Manual queue port missing or `Enqueue` fails | Stage fails; the run is not left half-disposed |
| Test file unreadable, library error | Reported in `assetErrors`, run continues |
| Ledger, learner or bus publish fails | Logged, run continues. The runner still publishes `run.finished` |
| Stage retried after a crash | Renders are replaced by (run, kind); `library.Register` of the same fingerprint changes nothing; the manual queue port must be idempotent per run |

## Observability

Logs carry the run's `service`, `module`, `run_id` and `project_id`; they never carry rendered bodies. A FAIL increments `forgeqa_kicked_back_total{reason=verdict_fail}`. `run.finished` and its counter come from the runner.

## How to run

```bash
go test ./pkg/lib/render/... ./pkg/lib/stages/s11dispose/...
go test ./pkg/lib/render/ -update   # rewrite the goldens after a deliberate template change
```

The stage tests run S11 through `pipelinetest`, so the lock, `run.finished` and the work-queue state are the real runner's.
