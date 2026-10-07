---
title: S06 plan generator
ticket: W-013
audience: technical
related: [W-001, W-011, W-012, W-014, W-020]
updated: 2026-10-07
---
# S06 plan generator

Stage S06 turns the analysis of S03 to S05 into the test plan every later stage executes from. This page covers the plan half in `pkg/lib/stages/s06plan`. The English test steps are the second half of S06 (W-014) and plug in through `Options.Steps`.

The plan has one or more cases per acceptance criterion, each with a skill, target, data, environment and priority. It also carries the regression selection, the environments and data it uses, the exit criteria and a requirements traceability matrix (RTM). It is complete when every countable criterion and NFR has a case. The stage explains the test kinds that do not apply, and writes the plan to Jira for people who never open the console.

## How it works

```mermaid
flowchart TD
  S03[S03 impact, areas] --> A
  S03b[S03b code brief] --> A
  S05[S05 coverage, regression, applicability] --> A
  T[ticket: ACs, NFRs, environment] --> A
  A[assemble planner input] --> P[qa-planner: cases, rtm, exit criteria]
  P --> V{valid plan?}
  V -->|problems| R[regenerate once, problems named]
  R --> V2{valid?}
  V -->|ok| F
  V2 -->|only gaps| F[finish]
  V2 -->|other problems| X[stage fails: ErrInvalidPlan]
  F --> SEL[selector per case: skillKey]
  F --> DEC[S05 decisions onto cases]
  F --> RTM[rtm, exit criteria, estimates]
  SEL --> OUT[Output: plan + steps + selections]
  DEC --> OUT
  RTM --> OUT
  OUT --> SAVE[(saved plan)]
  SAVE --> W[bundle 06-plan.json, qa_run_cases, Jira]
  W --> AP{pipeline.planApproval?}
  AP -->|yes, pending| PARK[approval kind plan, ErrAwaiting]
  AP -->|approved or off| DONE[stage ok, S07 runs]
  PARK -.resume after approval.-> SAVE
```

### Input

`Input` is one JSON document with the ticket, the countable criteria (criteria tagged `proposed` or `declined` are ignored), the NFRs with the numeric limits parsed from their text, the S05 coverage and regression, the impact set and area tags, the code brief, the MEMORY view, the applicability decisions, the environments with their capabilities, the test data note and the project thresholds. The prompt is `skills/roles/qa/s06-plan/S06-plan.md`; the model route is `qa-planner`. Prompt and completion bodies are never logged.

NFR limits are parsed by `ParseThresholds`: `p50/p75/p90/p95/p99` latency (`ms` or `s`, stored in `ms`), error rate in percent, and requests per second. They become exit criteria such as `p95 latency <= 50 ms (NFR-1)`.

### Validation and regeneration

A planner answer is valid when:

- it holds at least one case; every case has a unique id, a kind and at least one criterion or NFR id that exists;
- no case has a kind the S05 applicability decisions mark not applicable;
- every case environment is one of the known environments (when any is known);
- no case or dataset names production data (text that says `synthetic` is exempt);
- every countable criterion and NFR has at least one case.

When the answer has problems, S06 asks once more with the same input plus `previousAnswer` and `problemsToFix`, which names each problem, for example `AC-2 has no case: add at least one case whose acIds contains it`. After the second answer:

- a criterion still without a case is recorded in `rtmIncomplete` with a `RISK:` note. The stage still succeeds, so the gap is visible, never a silent pass;
- any other problem fails the stage with `ErrInvalidPlan`.

### Finishing the plan

- **Applicability.** Every kind that does not apply gets a line `<kind>: not applicable — <reason>` in `notApplicable`. A case of such a kind is rejected, so an NFR whose natural kind is `perf` is proved by an applicable kind, for example `observability`.
- **S05 decisions.** The decision of each criterion (`reuse`, `amend`, `new`) and its asset and path are copied onto the case. A case that mixes decisions takes `amend`, then `new`, then `reuse`. A case with no S05 entry is `new`.
- **Selection.** `ports.Selector` (the W-012 strategy engine) picks the skill of every case. A selection gap leaves the case without a skill and adds a `RISK:` note per criterion. The selections are recorded in `selections`.
- **RTM.** `rtm` lists every criterion and NFR with its case ids, in case order, including the empty rows.
- **Exit criteria.** The planner's conditions plus the thresholds: every criterion passes, changed-line coverage, mutation score, and the limits of the applicable kinds (a11y, API lint, security, voice).
- **Estimates.** `Options.History` returns the measured minutes and cost of a skill; a skill without history costs the default of its kind. `plan.estimates` holds cases, execution minutes and cost; `authoringMinutes` holds the authoring estimate.
- **Steps.** `Options.Steps` writes revision 1 of the English steps. Without it, provisional steps are derived from the cases so the stage output always satisfies `schemas/stage-S06.json`.

### Side effects

All of them are idempotent, and they run before the approval is requested.

| Effect | Where |
|---|---|
| Bundle file | `06-plan.json` through `ports.BundleWriter` |
| `qa_run_cases` | one row per criterion and skill: skill key, S05 decision and asset. The table has no case id column, so the case ids stay in the bundle and the S06 output. |
| Plan in Jira | `jira.planTarget`: `attachment` (default) writes `qa-test-plan-pass{N}.md`, replaced by name; `description_section` replaces the `## QA Test Plan (pass N)` section in place; `comment` upserts one comment by marker |
| Label | `qa:plan-ready`, set only when the issue does not carry it |
| QA Status | `Plan Ready`, through the field id of `jira.fields.qaStatus`; a field the tracker rejects is logged and skipped |

A ticket without a tracker key writes nothing to the tracker.

### Plan approval

With `pipeline.planApproval` on, S06 requests an approval of kind `plan` once, then returns `pipeline.ErrAwaiting{Reason: plan_approval, ApprovalID}`. The runner stores no output for a parked stage, so the stage keeps the generated plan itself (`PlanStore`). When the run resumes, S06 finds the saved plan, awaits the same approval and, once approved, returns the saved output at no cost and without a model call. S07 then runs on that plan. A rejected or expired approval fails the stage with reason `plan_rejected`. A run in `replan` mode generates a new plan the first time it passes through and reuses it afterwards.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Stage | `s06plan.New(Options) (*Stage, error)` | Implements `pipeline.Stage` for `S06`. `Options.Plans` is required. |
| Options | `Plans`, `Cases`, `Steps`, `Thresholds`, `Environments`, `History`, `Logical`, `Prompt`, `Models`, `Selector` | All but `Plans` optional. `Models` and `Selector` replace the run's ports (used by tests). |
| Store | `PlanStore` | `MemStore` for tests, `ObjectPlanStore` over `ports.ObjectStore` (key `qa/<project>/<run>/s06-plan.json`). |
| Store | `CaseStore` | `MemStore`, `GormCaseStore` over `qa_run_cases`. |
| Go | `Markdown(ticketRef, pass, Output)`, `AttachmentName(pass)`, `ParseThresholds(source, text)` | Rendering and parsing helpers. |
| Output | S06 row | `Output`: `plan`, `steps`, `selections` as in `schemas/stage-S06.json`, plus `notApplicable`, `thresholds`, `rtmIncomplete`, `risks`, `authoringMinutes`. Written as `06-plan.json`. |

The composition root (`cmd/qa-worker`) registers the stage; that wiring is not part of this ticket.

## Data

No migration. Table written: `qa_run_cases` (`skill_key`, `asset_id`, `decision`). The row S05 left without a skill takes the first skill of its criterion, other skills get their own rows, and rows of an earlier plan that no longer apply and have no result yet are removed. Rows with a `status` are never removed. Every call runs inside `db.WithSystem` for the run's project.

## Configuration

| Key | Used for |
|---|---|
| `pipeline.planApproval` | park the run after S06 until the plan is approved |
| `jira.planTarget` | `attachment` (default), `description_section` or `comment` |
| `jira.fields.qaStatus` | field id of QA Status |
| `thresholds.*` | exit criteria |

The keys exist in `CONFIG-KEYS.md`; this ticket adds none.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| S05 has no ok output | The stage fails before any model call | `s06plan: no S05 output to plan from` |
| Planner answers badly twice | The stage fails | `the planner returned an invalid plan: ...` with each problem |
| Criterion still without a case | Plan is kept, criterion in `rtmIncomplete` | `RISK:` note in the plan, the attachment and the output |
| No skill fits a case | The case has no skill | `RISK:` note and `gap` in `selections` |
| Tracker write fails | The stage fails; the saved plan stays and the next try repeats the writes | stage row `fail` |
| Approval rejected | The stage fails with `plan_rejected` | stage row `fail`, run failed |
| `pipeline.planApproval` on and no approvals port | The stage fails | `approvals port is missing` |

## Observability

The stage logs one line per run: case count, `rtm_incomplete` and `selection_gaps`; a regeneration logs the number of problems. It never logs prompts, completions or test data. Planner spend is the stage cost (both attempts, plus the steps generator); a resumed stage costs 0. The model router records the ledger entries.

## Run and test locally

```bash
go test ./pkg/lib/stages/s06plan/... -run Plan
go test -tags integration ./pkg/lib/stages/s06plan/...   # needs the compose Postgres (make schema)
```

The tests run the stage through `pipelinetest` with a scripted planner and selector over the hos-77 logger ticket (three criteria and one NFR, perf not applicable).
