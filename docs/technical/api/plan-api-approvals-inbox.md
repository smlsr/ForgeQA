---
title: Plan API and approvals inbox
ticket: A-011
audience: technical
related: [A-006, P-008, P-018, W-012]
updated: 2026-10-07
---
# Plan API and approvals inbox

Screen 05 (plan review) and screen 22 (approvals inbox) need two things: the plan of a run laid out so a person can approve it, and one inbox where every kind of decision a run waits for (plan, steps, accepted risk, costly skill, strategy proposal, memory, route request) is decided the same way. The HTTP layer is `cmd/qa-api/handlers/approvals`; the engine is `pkg/lib/approvals`.

## How it works

```mermaid
sequenceDiagram
  participant C as console
  participant H as handlers/approvals
  participant P as approvals.Plans
  participant S as approvals.Service
  participant K as kind handler (registered)
  participant R as ports.Runs
  participant B as qa-bus
  C->>H: POST /v1/runs/{id}/plan {decision, reason}
  H->>P: Decide(project, run, decision)
  P->>P: check reason, one decision, run awaiting S06
  P->>S: Request(plan) unless one is pending
  P->>S: Decide(approval)
  S->>S: Resolve pending to approved or rejected (once)
  S->>K: handler(Decision)
  K->>P: Handle: store qa_plan_approvals
  K->>R: Resume(run, S07 or S06 or S03)
  K->>B: run.resumed
  S->>B: approval.decided
  H-->>C: 200 {runId, state, actor, decidedAt}
```

A decision of kind `plan` made from the inbox (`POST /v1/approvals/{id}`) takes the same path from the `S->>S` step on, so the two routes cannot disagree.

### Approvals engine

`approvals.Service` implements `ports.Approvals`:

- `Request` stores a pending approval with `expiresAt = now + approvals.ttlHours` (72 hours) and publishes `com.forgeqa.approval.requested`.
- `Decide` moves the approval from pending to approved or rejected exactly once (`Store.Resolve` is a compare-and-set; a second caller gets `ports.ErrAlreadyDecided`), then calls the handler registered for the kind, then publishes `com.forgeqa.approval.decided`.
- A handler that returns an error puts the approval back to pending (`Store.Reopen`) and nothing is published, so the person can decide again. Handlers must therefore be idempotent.
- `Sweep` expires every pending approval past its `expiresAt` and publishes `approval.decided` with `state=expired`, `actor=system`. `Decide` sweeps first when it finds its approval past its time, so a late decision is `already_decided`, never an effect.
- A decision that is stored and applied but whose event could not be published returns the stored approval with an error wrapping `approvals.ErrPublish`; the API answers 200 and logs it.

### Kind handlers

The package that owns a subject registers the effect, so no package imports another: `approvals.Register(kind, fn)` on the default registry, or `Registry.Register` on one a process builds (tests do). A kind without a handler is still recorded.

`approvals.Effects` bundles the built-in handlers over narrow interfaces, and registers the ones whose collaborators are set:

| Kind | Roles | Approve | Reject |
|---|---|---|---|
| `plan` | approver | store `qa_plan_approvals`, `Runs.Resume` from S07, `run.resumed` | rework (needs a reason), see below |
| `steps` | approver | `ports.Steps.Accept(subject, actor)` | nothing |
| `risk` | approver | `RiskRecorder.AcceptRisk` (verdict `acceptedRisks[]`), then a Jira comment on `payload.ticketRef` through `ports.Tracker.UpsertComment`; a reason is required | nothing |
| `costly_skill` | approver | `SkillAllower.AllowSkill` (note on the run's selection, so the permission ends with the run), then resume from `payload.fromStage` (S06) | nothing |
| `strategy_proposal` | project_admin | `StrategyDecider.Decide(approve=true)` | `Decide(approve=false)` |
| `memory` | project_admin | `ports.Memory.Confirm` | `ports.Memory.MarkStale` |
| `route_request` | project_admin | `RouteRequestMarker.MarkSent` | nothing |

Every role set includes the roles above it: platform_admin, tenant_admin and project_admin pass wherever approver passes. `approvals.MayDecide(kind, roles)` is the rule; the route table lets approver and above reach `POST /v1/approvals/{id}`, and the handler then checks the kind and answers 403 for a caller whose role is too low for it (an approver on a `strategy_proposal`).

### Plan assembly

`GET /v1/runs/{id}/plan` reads the stage rows of the run: S05 (coverage, applicability) and S06 (plan, selections). Only the keys the view needs are decoded, so a change to the step set does not break the page.

| Field | Source |
|---|---|
| `cases[]` | S06 `plan.cases`: `id, acIds, kind, target, steps, expected, priority`. `skillKey` is the case's, else the selection's, else S05's. `strategyKey` is the selection's. `decision` is the case's, else S05's coverage entry for one of its criteria. `assetId` is the case's `reuseOf`, else S05's `assetId` |
| `rtm[]` | S06 `plan.rtm`, plus every criterion a case proves that the matrix does not name, so each criterion maps to at least one case |
| `applicability[]` | S05 `applicability` |
| `selections[]` | S06 `selections` |
| `gates[]` | S06 `plan.exitCriteria`, one `{name}` each |
| `estimates` | S06 `plan.estimates`; `cases` defaults to the number of cases |
| `approval` | `qa_plan_approvals`: `{state, actor, decidedAt}`, all `null` until a decision is made |

Before S06 has an output every array is `[]` and `approval.state` is `null` (200, not 404). Arrays are never `null`.

### Plan decision

`POST /v1/runs/{id}/plan` with `{"decision": "approve" | "rework", "reason": "..."}`. Checks, in this order:

1. 404 `not_found`: unknown run, or a run of another project.
2. 422 `reason_required`: rework without a reason.
3. 409 `already_decided`: the plan of the run is already approved. A rework is not final: once the reworked plan awaits approval again, it can be approved or sent back again.
4. 409 `conflict`: the run is not `awaiting`, S06 has no `ok` row, or S07 already ran (the run is not waiting for its plan).

On approve the run resumes from S07. On rework it resumes in `pipeline.reworkMode`: `steps_rework` (default) from S06, or `replan` from S03; the reason travels in `run.resumed` as `instruction` with `mode`. If `Runs.Resume` fails, the plan decision is deleted and the approval is back to pending, so the call can be repeated. The `qa_plan_approvals.state` is `approved` or `rework`; the inbox approval is `approved` or `rejected`.

## Interfaces

| Method and path | Roles | Purpose |
|---|---|---|
| `GET /v1/runs/{id}/plan` | viewer and above | The plan of a run |
| `POST /v1/runs/{id}/plan` | approver and above | Approve or send back the plan |
| `GET /v1/approvals` | viewer and above | The inbox: `kind`, `state`, `limit`, `cursor` |
| `GET /v1/approvals/{id}` | viewer and above | One approval |
| `POST /v1/approvals/{id}` | approver and above, then per kind | `{"decision": "approve" | "reject", "reason": "..."}` |

An approval item: `id, kind, state, runId, subject, summary, link, requestedBy, decidedBy, reason, createdAt, decidedAt, expiresAt`. `summary` is one sentence rendered from `pkg/lib/approvals/templates/<kind>.md`; `link` is the console page of the subject: `/qa/runs/{runId}/plan` (plan, costly skill), `/qa/runs/{runId}` (risk), `/qa/steps?stepSet={id}`, `/qa/strategies/proposals/{id}`, `/qa/memory?entry={id}`, `/qa/voice?routeRequest={id}`. The list is newest first; the cursor is an opaque offset; a state or kind it does not know is 400.

Errors: 401 no token; 403 role too low (route or kind); 404 unknown approval or one of another project (the same body for both); 409 `already_decided` (a second decision, or an approval that expired); 409 `conflict` (run not waiting); 422 `reason_required`, 422 `unprocessable` (bad `decision`, a reason over 2000 characters, an effect the approval cannot take); 400 for a missing project header, unknown body fields or a bad cursor.

## Data

`qa_approvals` and `qa_plan_approvals` (migrations 002 and 004; no new migration). `approvals.Store` and `approvals.PlanStore` are the interfaces; `MemStore` and `MemPlanStore` serve tests and a process without a database. The payload given to `Request` is kept with the approval for its handler and is not returned by the API.

## Config keys

`approvals.ttlHours` (default 72) and `pipeline.reworkMode` (`steps_rework` default, or `replan`) reach the engine through `approvals.SettingsFunc`. `pkg/common` and `CONFIG-KEYS.md` do not declare them yet; until a ticket that owns them does, a process passes the defaults.

## Failure modes

| Failure | Result |
|---|---|
| Handler error | Approval back to pending, error returned (500 for an unexpected one), no event |
| Two callers decide at once | One wins; the other gets 409 `already_decided`; the handler ran once |
| Bus down after the decision | Decision kept, 200, `*_event_publish_failed` logged |
| `Runs.Resume` fails | Plan decision deleted, approval pending, error returned |
| Approval past its TTL | `expired` by the sweep or by the next decision; handler not called |

## Observability

Requests are logged with `req_id`, `tenant_id` and `project_id`; denials are `auth.denied`. The bus carries `approval.requested`, `approval.decided` and `run.resumed`. Reasons are stored in `qa_approvals.reason` and are not logged. Payloads, tokens and ticket bodies are never logged.

## Wiring

`routeDeps.Approvals` in `cmd/qa-api/routes.go` takes `Inbox` (`*approvals.Service`) and `Plans` (`*approvals.Plans`); a nil one leaves its routes unmounted. Build the registry first, then `plans.Register(reg)` and `Effects.Register(reg)`. Route rules are in `pkg/lib/auth/routes.go`. The database-backed stores, the sweeper timer in the poller and the registration of the effects that need the strategies, verdict and selection stores belong to the tickets that own those stores.

## How to run the tests

```bash
go test ./pkg/lib/approvals/... ./cmd/qa-api/... -run 'Plan|Approvals'
```

Tests are named `TestPlan_AC<n>_*` and `TestApprovals_AC<n>_*`. The handler tests mount the real routes behind the real auth chain and route table with the stub tokens of `fixtures/data/tokens.json`; the engine tests use `pkg/lib/ports/fakes`, a `FakeBus` and a fake clock.
