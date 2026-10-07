---
title: S11 dispose
ticket: W-021
audience: technical
related: [W-001, W-027, W-026, C-007, A-007]
updated: 2026-10-07
---
# S11 dispose

S11 is the last stage of a run. It turns the S10 verdict into one consistent story: a living Jira comment, tracker fields, the single exclusive `qa:*` label, a pull request check and comment, notifications, and the right queue. Everything people read is a rendering of the verdict and the bundle, so the console, Jira and the pull request never disagree.

S11 never calls the tracker or the SCM. It builds a **write plan** and stores it in `11-report.json`; `qa-poller` (C-007) applies the plan when `run.finished` arrives. The worker therefore never waits on vendor latency.

Code: `pkg/lib/stages/s11dispose` (the stage), `pkg/lib/render` (the renderings), `templates/render` (the embedded templates).

## How it works

```mermaid
flowchart TD
  v[S10 verdict + stage outputs] --> bundle[RunBundle in memory]
  hist[earlier verdicts] --> render
  bundle --> render["render: jira_comment, pr_comment, check_summary, slack, verdict_json"]
  render --> save["qa_output_renders: jira_comment, pr_comment, verdict_json"]
  render --> plan["WritePlan in 11-report.json"]
  v --> assets["S08 tests → library candidates + inventory AC map"]
  v --> disp{"overall"}
  disp -->|"fail / kicked_back"| eng["work item kicked-back + run.kicked_back, no manual queue row"]
  disp -->|"pass / risk"| skip{"manualQueue.skipWhen?"}
  skip -->|"pass_and_no_risk and clean pass"| done[work item done, queueState skipped]
  skip -->|otherwise| mq["ManualQueue.Enqueue + work item done"]
  eng --> fin[ledger.json, bundle.json, learner hook]
  done --> fin
  mq --> fin
  fin --> runner["runner: run.finished once, lock released"]
  runner --> poller["qa-poller applies the plan"]
```

### Renderings (`pkg/lib/render`)

`render.Engine` implements `ports.Renderer`. The same bundle and kind always give the same text; nothing depends on the clock or on map order. Inputs are bundle files only: the verdict (`10-verdict.json`), the ticket, the S04 scores and S06 plan, `run.json` (commit), and the verdicts of earlier passes.

| Kind | Template | Stored in `qa_output_renders` |
|---|---|---|
| `jira_comment` | `jira_comment.md.tmpl` | yes |
| `pr_comment` | `pr_comment.md.tmpl` | yes |
| `verdict_json` | the verdict, indented JSON | yes |
| `check_summary` | `check_summary.tmpl` | no, it is the check description in the plan |
| `slack` | `slack.tmpl` | no, it is the notification text in the plan |

The Jira comment has the marker `<!-- forge:qa:{ticketRef} -->` (the pull request comment `…:pr -->`), a header (pass, commit, overall, duration, cost), the AC matrix (status, steps revision, skills, evidence links), the gates table, scores, the classification summary, notes (deltas, accepted risks, failed integrity checks), the pass history table, open clarifications, replay and console links, and a "would write" notice for ticketless runs. The header duration runs from the earliest `startedAt` to the latest `endedAt` of this run's persisted stage rows, which S11 reads through `Deps.Stages` (`pipeline.Store` satisfies it); without it, or when the read fails, the duration is left out. Evidence links are signed object-store URLs when `Deps.EvidenceTTL` is set and an object store is wired, else console deep links (`{baseUrl}/runs/{runId}?evidence={key}`), else the file name. The text is passed through `redact.String`.

### Labels

`render.Labels(overall)` returns the one label to add and the four to remove. Exactly one of the five exclusive labels is on the ticket.

| Overall | Add | Transition (logical) | QA Status | Check state |
|---|---|---|---|---|
| `pass` | `qa:pass` | `qaPassed` | Pass | `success` |
| `risk` | `qa:risk` | `qaRisk` | Risk | `pending` |
| `fail` | `qa:fail` | `qaFailed` | Fail | `failure` |
| `kicked_back` | `qa:needs-clarification` | `needsClarification` | Needs Clarification | `failure` |
| `running` | refused (`ports.ErrInvalid`), the stage fails | | | |

`ports.Scm.SetStatus` has no neutral state, so a RISK run, which waits for a person, is `pending`. The `remove` list is the other four labels in the order `qa:pass`, `qa:fail`, `qa:risk`, `qa:queued-manual`, `qa:needs-clarification`. S11 never sets `qa:queued-manual`; it only removes it.

### Write plan (`11-report.json`)

`11-report.json` is `schemas/stage-S11.json` (`renderIds`, `labels`, `transitions`, `wouldWrite`, `queueState`) plus `writePlan` and `warnings`.

| Part | Content |
|---|---|
| `tracker.comment` | marker and body; the poller upserts by marker |
| `tracker.fields` | `qaStatus`, `qaPass`, `qaRunId`, `qaEvidence` (console run URL), and the three complexity scores when S04 ran; names go through `jira.fields` |
| `tracker.labels` | `{add: [one], remove: [four]}` |
| `tracker.transition` | the name from `jira.transitions`, or the logical name |
| `pr.check` | `forge-qa` on `ref.commit`: state, description, console link |
| `pr.comment` | marker, body and the pull request id (`ref.prId`, else the number at the end of `ref.prUrl`); present only when `ref.prUrl` is set |
| `notifications` | `run.finished` and, for fail and kicked-back, `run.kicked_back`, with the Slack text |

A **ticketless** run (the local ticket has no tracker key; with no local ticket, S00 did not read it from Jira) has `wouldWrite: true` in the plan, no `tracker` part and no `pr.check`. The tracker writes it would have made are listed in the stage's `wouldWrite` array. The pull request comment is planned only when `ref.prUrl` exists. The rendered comment carries the "would write" notice.

### Disposition (Q6)

| Verdict | Work item | Manual queue | Events |
|---|---|---|---|
| fail, kicked_back | `kicked-back` | no row, never | `run.kicked_back` (engineering notification) |
| pass, risk | `done` | `ports.ManualQueue.Enqueue`, which publishes `queue.enqueued` (A-007) | none from S11 |
| pass with `manualQueue.skipWhen=pass_and_no_risk` and no RISK criterion | `done` | skipped | none from S11 |

`queueState` is `enqueued`, `kicked-back` or `skipped`. An enqueue that returns `ports.ErrNotQueueable` is a normal outcome. S11 does not publish `run.finished` and does not release the lock: the runner does both once the stage returns, because `pipeline.Runner.finish` is the single place that guarantees "run.finished fires once". A work item already in the target state, as after a retried stage, is left alone.

### Assets

For every test S08 added or amended, S11 finds the plan case with the same `path` (skill and criteria; else the skill and criteria of the cases the plan marked `new` or `amend`), reads the file at `ref.commit` (else `ref.branch`) through `ports.Scm.GetFile` or `Deps.Assets`, fingerprints it with `library.Fingerprint`, and registers it through `ports.Library` as a candidate with provenance `{runId, ticketRef, stepsRev, acIds}`. The library publishes `asset.registered`. The criteria go into `qa_inventory_files` and `qa_inventory_ac_map`. A file that cannot be read or registered is a warning in `11-report.json`; it never fails the run.

### Bundle and learner

With a `ports.BundleWriter`, S11 writes `ledger.json` (final spend: the verdict total and the S08 and S09 spend) and then `bundle.json` (the index with `runId`, `ticketRef`, `pass`, `overall`, `files[]`). `Deps.Learner.OnRunFinished(ctx, run)` is the W-026 hook; its failure is logged and reported as a warning.

## Interfaces

| Item | Where |
|---|---|
| `s11dispose.New(Deps)`, `s11dispose.Register(Deps)` | build the stage; `Register` replaces the S11 stub in `pipeline.Default` |
| `s11dispose.Store` | `SaveRender`, `PreviousVerdicts`, `LinkACs`; `MemStore` for tests, `GormStore` over `qa_output_renders`, `qa_verdicts`, `qa_inventory_files`, `qa_inventory_ac_map` |
| `s11dispose.Learner`, `AssetSource` | W-026 hook; reads authored files |
| `render.New()`, `Engine.Render`, `Engine.RenderInput` | the `ports.Renderer` and the richer entry point with history and links |
| `render.Labels`, `render.LabelFor`, `render.ExclusiveLabels` | the exclusive label rule |

## Data

Tables written: `qa_output_renders` (one row per run and kind; a rerun updates it), `qa_test_assets` and its versions (through the library), `qa_inventory_files`, `qa_inventory_ac_map`. No migration.

## Config keys

None added. Read: `manualQueue.skipWhen`, `jira.transitions`, `jira.fields`.

## Failure modes

| Failure | Result |
|---|---|
| no S10 verdict, or overall `running` | the stage fails (`stage_error`); the runner ends the run failed |
| render or `qa_output_renders` write fails | the stage fails before any disposition |
| enqueue fails other than `ErrNotQueueable` | the stage fails; the renders are already saved and are replaced on a retry |
| work-queue move fails | the stage fails |
| asset unreadable, library or inventory error, bundle write error, learner error | warning in `11-report.json`, the run still finishes |

## Observability

Stage spans and `stage.completed` come from the runner. The warnings of a run are in `11-report.json`.

## How to run it

```sh
go test ./pkg/lib/render/... ./pkg/lib/stages/s11dispose/... -race
go test ./pkg/lib/render/... -update          # rewrites the goldens in pkg/lib/render/testdata
DATABASE_URL=postgres://… go test -tags integration ./pkg/lib/stages/s11dispose/ -run Integration
```

Wiring the stage into `cmd/qa-worker` needs a `Store` built over the process database (`s11dispose.NewGormStore(db)`) and one `s11dispose.Register(...)` call; `cmd/qa-worker` is outside the W-021 lock units.
