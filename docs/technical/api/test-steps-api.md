---
title: Test steps API
ticket: A-012
audience: technical
related: [P-008, P-018, A-004, W-014]
updated: 2026-10-07
---
# Test steps API

The English test steps are what people read, edit and approve before any test is written. The steps API in `cmd/qa-api/handlers/steps` stores every revision of a ticket's steps, lets a person edit them (a new revision), comment on a step or on the whole set, ask the AI to rework them in plain English, and lets an approver accept or reject a revision. Accepting writes the steps to the tracker and unlocks phase C. Every change is stored and audited as a row, never as an overwrite.

The API stores and serves. Diffing and validating a step set belong to the steps engine behind `ports.Steps` (`pkg/lib/steps`, ticket W-014); the handlers call `Diff` and `Validate` and add no rules of their own beyond the JSON Schema.

## How it works

```mermaid
flowchart LR
  c["console / CLI"] -->|"Bearer + X-Forge-Project"| mw["Bearer, Project, Require"]
  mw --> h["handlers/steps"]
  h -->|"List, Get, Create, Accept, Reject, comments"| st[("qa_test_step_sets, qa_step_comments")]
  h -->|"Diff, Validate"| eng["ports.Steps (W-014)"]
  h -->|"PUT: steps.revised"| bus{{"qa-bus"}}
  h -->|"accept: steps.accepted"| bus
  h -->|"rework: Start steps_rework from S06"| runs["run engine"]
  bus -->|"steps.accepted"| poller["qa-poller writes Jira, sets jira_written_at"]
  bus -->|"steps.revised, source ai"| h
  h -->|"accept, unless pipeline.planApproval"| gate["phase C gate"]
```

### Revisions and their states

A ticket has revisions 1, 2, 3 and so on (`UNIQUE (ticket_ref, project_id, revision)`). Only the latest can be in review.

```mermaid
stateDiagram-v2
  [*] --> in_review: revision written (ai, ai_rework or human)
  in_review --> superseded: a newer revision is written, or another revision is accepted
  in_review --> accepted: approver accepts
  in_review --> rejected: approver rejects with a reason
  accepted --> superseded: a later revision is accepted
```

- An accepted revision is immutable. A change to it is `409 {"code":"immutable"}` and the message says to start a replan; new steps start from a replan, not from an edit.
- Step ids are stable across revisions (`st_<ulid>`). A step keeps the id it arrives with; a step with no id gets one. `order` is the position in the array, whatever the client sent. Comments and diffs follow the step, not its position.

## Interfaces

| Method and path | Roles | Purpose |
|---|---|---|
| `GET /v1/steps?ticketRef=` | viewer and above | Every revision of a ticket, oldest first |
| `GET /v1/steps/{id}` | viewer and above | One revision: steps, diff against the previous revision, comments |
| `PUT /v1/steps/{id}` | qa, project_admin and above | Human edit; stores revision N+1, `201` |
| `GET /v1/steps/{id}/comments` | viewer and above | Comments of the revision |
| `POST /v1/steps/{id}/comments` | qa, project_admin and above | Comment on a step or the whole set, `201` |
| `POST /v1/steps/{id}/rework` | qa, project_admin and above | Start a `steps_rework` run, `202` |
| `POST /v1/steps/{id}/accept` | approver, project_admin and above | Accept the revision, `200` |
| `POST /v1/steps/{id}/reject` | approver, project_admin and above | Reject the revision with a reason, `200` |

All routes are project scoped (`Project: true` in `auth.Routes`). A set of another project or tenant is `404 not_found`, so an id never confirms that a set exists elsewhere. A project or tenant in a body is ignored. The contract is in `api/openapi/forge-qa.yaml` (`/v1/steps*`).

### List and detail

`GET /v1/steps?ticketRef=FQA-101` answers `{"items":[...],"nextCursor":null}`. Each item has `id`, `ticketRef`, `runId`, `revision`, `status`, `source` (`ai`, `ai_rework`, `human`), `author` (the token subject of a human revision, `ai` otherwise), `stepCount`, `createdAt`, and when set `instruction`, `acceptedBy`, `acceptedAt`, `jiraWrittenAt`. A missing `ticketRef` is 400; a ticket with no steps lists `[]`.

`GET /v1/steps/{id}` adds `steps[]`, `notes`, `comments[]` and `diff`:

```json
{"diff": {"previousRevision": 1, "previousId": "01J...", "changes": [{"stepId": "st_B", "change": "changed"}]}}
```

`change` is `added`, `removed` or `changed`, as `ports.Steps.Diff` returns it. Revision 1 has no previous revision: `previousRevision` and `previousId` are null and `changes` is `[]`. A rejected revision also carries `rejectionReason`.

### Edit

`PUT /v1/steps/{id}` with `{"steps":[...],"notes":"..."}`. `notes` is optional and keeps the previous value when omitted. The body is checked in this order:

1. The revision must be `in_review`. Accepted is `409 immutable`; superseded or rejected is `409 conflict`.
2. The JSON decodes strictly (an unknown field or a bad `kind` is 400).
3. Steps are normalized (ids, order); no steps or a repeated id is 422.
4. The new set is validated against `schemas/test-step-set.json` (422 with the pointer), then by `Steps.Validate` (422 with its problems).

The new revision has `source: human`, status `in_review`, the same `runId` and `ticketRef`, and `author` set to the token subject. The previous revision becomes `superseded` in the same transaction; two editors racing for the same revision get one `201` and one `409`. The API publishes `com.forgeqa.steps.revised`.

### Comments

`POST /v1/steps/{id}/comments` with `{"stepId": "st_B", "body": "..."}`; `stepId` null or absent comments on the whole set. The step must be in this revision (422 otherwise); the body is at most 8000 characters. Any status accepts comments, so feedback on an accepted revision is kept.

A comment shows `stepId` (null for the whole set), `author`, `resolvedByRevision` (null while open) and `stepSetId`, the revision it was written on. `GET` of a revision lists its own comments and the still-open comments of older revisions, so a reviewer sees what is unanswered after a human edit. When the AI writes a later revision (`com.forgeqa.steps.revised` with source `ai` or `ai_rework`), `HandleStepsRevised` marks every open comment of the older revisions with that revision number in `resolvedByRevision`. A human revision resolves nothing.

### Rework

`POST /v1/steps/{id}/rework` with `{"instruction": "split AC-2 into positive and negative steps", "scope": {"acIds": ["AC-2"], "stepIds": []}}`.

- `instruction` is required and at most 4000 characters. `scope` is optional; an id that the revision does not have is 422, so a typo does not start a run that reworks nothing.
- The run is started with `mode: steps_rework`, `fromStage: S06`, the ticket, and the `Idempotency-Key` of the request. The same key and body return the same run.
- The answer is `202 {"runId", "mode", "fromStage", "status", "options": {"instruction", "scope", "previousStepSetId"}}`.
- `409 locked` when another run holds the ticket, `409 idempotency_conflict` for a key used with another request, `409 immutable` for an accepted revision (the message directs the caller to replan), `501 not_implemented` when no run engine is wired.

`common.RunOptions` has no field for the instruction, scope or previous step set. The API therefore hands them to a `ReworkStarter` next to the `RunRequest`; `StartWithRuns(ports.Runs)` is the default adapter, and the process that wires the run engine stores the options with the run.

### Accept and reject

`POST /v1/steps/{id}/accept` (approver):

1. The revision must be `in_review` (or already `accepted`); the set is validated again.
2. In one transaction it becomes `accepted` with `acceptedBy` and `acceptedAt`, and every other revision of the ticket that is `in_review` or `accepted` becomes `superseded`.
3. Unless the project has `pipeline.planApproval` on, the phase gate unlocks phase C, so `POST /v1/phases/run` for phase C now returns 202. With plan approval on, accepting the plan unlocks it.
4. The API publishes `com.forgeqa.steps.accepted {stepSetId, runId, ticketRef, revision, actor}` plus `projectId` and `ticketless`. The poller writes the steps to Jira per `jira.stepsTarget` and sets `jira_written_at`.
5. For a ticketless ticket (pasted or file), there is no tracker write: the API appends a `would_write` entry (`what`, `target`, `stepSetId`, `revision`, `stepCount`) to the run's `events.jsonl` in the bundle.

Accept is idempotent: a second call on an accepted revision answers 200 with the same state and writes no second would-write entry. If the Jira write has not been recorded (`jiraWrittenAt` null), a repeated accept publishes the event again, so an accept whose publish failed can be repeated; consumers dedupe by event id. Accepting a superseded or rejected revision is 409.

`POST /v1/steps/{id}/reject` with `{"reason": "..."}` (required, at most 4000 characters): the revision becomes `rejected` and the reason is stored as a whole-set comment prefixed `Rejected: `. The detail shows it as `rejectionReason`. An accepted revision is `409 immutable`; a superseded or already rejected one is `409 conflict`.

## Data

`qa_test_step_sets` holds one row per revision: `body` is `schemas/test-step-set.json` plus an `author` key (the table has no author column, and the schema allows extra keys); `diff` holds the change list stored with a human revision; `accepted_by`, `accepted_at` and `jira_written_at` are columns. `qa_step_comments` holds comments with `step_id` null for the whole set and `resolved_by_revision`. No migration. Row level security scopes both tables to the tenant; the bus handler, which has no claims, runs in `db.WithSystem` for the project in the event.

## Config keys

None added. It reads `pipeline.planApproval` and `jira.stepsTarget` through `ports.ConfigReader`.

## Failure modes

| Failure | Response |
|---|---|
| No token, bad token | 401 `unauthorized` |
| Role too low (qa accepting, approver editing, viewer commenting) | 403 `forbidden`, audited by the middleware |
| Unknown set, set of another project or tenant | 404 `not_found` |
| No `X-Forge-Project`, missing `ticketRef`, malformed or unknown-field body | 400 `bad_request` |
| Empty steps, schema or engine problems, empty or too long instruction, comment or reason, unknown scope id | 422 `unprocessable` |
| Edit, rework or reject of an accepted revision | 409 `immutable` |
| Edit, rework, accept or reject of a superseded or rejected revision; edit that lost a race | 409 `conflict` |
| Rework while another run holds the ticket | 409 `locked` |
| Rework with no run engine wired | 501 `not_implemented` |
| Store or engine failure | 500 `internal`, logged, body generic |

A bus failure after a stored change is logged as `steps_event_publish_failed` and does not fail the request: the state is stored, and the repeated accept republishes.

## Observability

Requests are logged with `req_id`, `tenant_id` and `project_id`. Event publish failures log `steps_event_publish_failed` with the event type; a would-write failure logs `steps_would_write_failed`. Revisions, comments and decisions are rows; steps text, comment text and tokens are not logged.

## Wiring

`routeDeps.Steps` in `cmd/qa-api/routes.go` takes the `Config`; without a `Store`, a `Steps` engine and a `Publisher` the routes are not mounted. `NewDBStore(db)` is the Postgres store, `NewMemStore()` the in-memory one. The process that builds the router subscribes `API.HandleStepsRevised` to `com.forgeqa.steps.revised` and supplies the run engine (`Runs`), the phase gate (`Phases`), the ticket lookup (`Tickets`) and the bundle writer (`Bundle`). Route rules live in `pkg/lib/auth/routes.go`.

## How to run the tests

```bash
go test ./cmd/qa-api/... -run Steps
DATABASE_URL=postgres://... go test -tags integration -run DBStore ./cmd/qa-api/handlers/steps/
```

Tests are named `TestSteps_AC<n>_*`. They mount the real handlers behind the real auth chain and the live route table, with the stub tokens of `fixtures/data/tokens.json`, `fakes.Steps`, `fakes.Runs`, `bus.FakeBus` and an in-memory store. The integration tests need the compose Postgres with `db/migrations` applied.
