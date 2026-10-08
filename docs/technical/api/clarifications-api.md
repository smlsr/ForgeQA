---
title: Clarifications API
ticket: A-013
audience: technical
related: [W-015, P-008, P-018, C-007, W-024]
updated: 2026-10-07
---
# Clarifications API

When the agent cannot infer how to run, seed or reach something, it asks numbered questions. The clarifications API is how people see every open question of a project, answer it from the console, the CLI or Jira, and let the parked run carry on. Every answer also lands in project MEMORY, so the same question is never asked twice.

It is a thin HTTP layer in `cmd/qa-api/handlers/clarifications`. All behaviour that changes a request lives in its `Service`, the one place an answer is applied; the Jira comment surface (C-007) and the CLI call the same `Service.Answer`. `Service` stands in for `pkg/lib/clarify` (W-015) until that package is on `main`: it needs a request `Store`, `ports.Memory`, `ports.Runs` and a `bus.Publisher`, nothing else.

## How it works

```mermaid
sequenceDiagram
  participant P as Person (console, CLI, Jira)
  participant A as handlers/clarifications
  participant S as Store (qa_clarifications)
  participant M as ports.Memory
  participant R as ports.Runs
  participant B as qa-bus
  P->>A: POST /v1/clarifications/{id}/answers {n, text}
  A->>S: Update: check project, status open, question n, not answered
  A->>M: AnswerFromClarification (qa_answers, confidence 1.0, active)
  A->>S: save answer {n, text, actor, at}; status answered when all answered
  A->>B: com.forgeqa.clarification.answered
  alt every question that blocks steps is answered
    A->>R: Resume(runId, stage that asked)
    A->>B: com.forgeqa.run.resumed
  end
  A-->>P: 200 clarification
```

The answer, its MEMORY entry and its status change are one step: the check, the MEMORY write and the save run inside `Store.Update`, so a refused answer writes nothing and two simultaneous answers to one question store exactly one (the other gets 409). The bus events and the resume come after the answer is stored; if one of them fails the answer stays, the failure is logged (`clarification_answered_publish_failed`, `clarification_resume_failed`, `run_resumed_publish_failed`) and the call still answers 200. The response carries `run.status` and `resumed`, so a caller sees whether the run moved.

### When the run resumes

A run resumes at the stage that asked (`stage`) once the request is ready, and only if the run is still `awaiting`:

- Some questions name steps in `blocks`: ready when every such question is answered. A question without `blocks` does not hold the run; it can still be answered later.
- No question names a step (the run is parked on the whole request): ready after the first answer.

`run.resumed` is published once, by the answer that makes the request ready. A run that is already running, finished or unknown to `ports.Runs` is left alone.

### Assumed requests

`clarification.mode` is `ask` (the default) or `assume_and_flag`. `Service.Open` is what an engine calls to record questions:

- `ask`: the request is stored `open` and the engine parks the run.
- `assume_and_flag`: the request is stored `assumed` with one assumption per question, `risk: true`, and the run is not parked. The assumption of a question is the text the engine scripts for it, or a default that says the most conservative reading is used.

`POST /v1/clarifications/{id}/assume` lets a project admin close an open request the same way: status `assumed`, the given `assumptions` (or one default per unanswered question), `risk: true`, then the run resumes if it is parked. An assumption writes no MEMORY entry; only a person's answer does.

## Interfaces

| Method and path | Roles | Purpose |
|---|---|---|
| `GET /v1/clarifications` | viewer and above | List requests, filtered and paginated |
| `GET /v1/clarifications/{id}` | viewer and above | One request |
| `POST /v1/clarifications/{id}/answers` | qa, approver, project_admin, tenant_admin, platform_admin | Answer one question |
| `POST /v1/clarifications/{id}/assume` | project_admin, tenant_admin, platform_admin | Close an open request as assumed |

Every route is project scoped (`Project: true` in `auth.Routes`): the middleware resolves `X-Forge-Project`, answers 404 for a project of another tenant and 403 for a project or role the token does not grant. A handler also compares the request's project with the clarification's and answers the same 404 for another project's request, so an id never reveals that a request exists elsewhere. A project in a body is ignored.

### Item

| Field | Meaning |
|---|---|
| `id`, `ticketRef`, `stage` | Identity: the request, the ticket under test, the stage that asked |
| `status` | `open`, `answered`, `assumed` or `expired` |
| `questions[]` | `{n, text, why, blocks[]}`; `blocks` are step ids that cannot be written without the answer |
| `answers[]` | `{n, text, actor, at}`; `actor` is the token's `subject` |
| `assumptions[]` | What the run goes on when nobody answered; empty unless `assumed` |
| `risk`, `riskNote` | `true` with a note when the request closed as assumed |
| `blocks[]` | Every step id some question blocks, without repeats |
| `run` | `{id, status, href}`: the run that waits, its status now, and `/v1/runs/{id}` |
| `channels[]`, `createdAt`, `expiresAt` | Where it was delivered, when it was created and when it lapses |

### List

`GET /v1/clarifications` takes `status` (`open`, `answered`, `assumed`, `expired`), `ticketRef`, `limit` (default 50, at most 500) and `cursor`. Order is oldest first. The cursor is opaque; an unknown `status`, a bad cursor or `limit` is 400 `bad_request`.

### Answer

`POST /v1/clarifications/{id}/answers` with `{"n": 1, "text": "make run"}`. The text is trimmed and at most 8000 bytes. The response is the item plus `resumed` (true when this call moved the run on).

| Case | Response |
|---|---|
| Stored | 200 |
| `n` is not a question of the request | 404 `unknown_question` |
| Unknown id or another project's request | 404 `not_found` |
| Status is not `open` (answered, assumed, expired) | 409 `conflict` |
| Question `n` already has an answer (the same `n` twice) | 409 `conflict` |
| `n` below 1, blank or too long `text` | 422 `unprocessable` |
| Unknown field, malformed JSON | 400 `bad_request` |

The MEMORY entry is written by `ports.Memory.AnswerFromClarification`: section `qa_answers`, status `active`, confidence 1.0, source kind `clarification`. The text of the question and the answer is its body.

### Assume

`POST /v1/clarifications/{id}/assume` with an optional body `{"assumptions": ["..."]}`. Blank lines are dropped. Answers 200 with the item and `resumed`; 409 when the request is not `open`; 404 as above.

## Data

Reads and writes `qa_clarifications` through `Store` (an in-memory store ships for tests and the dev profile; the SQL store lands with W-015). No migration and no new config key: `clarification.mode` and `clarification.ttlHours` are in [CONFIG-KEYS](../contracts/CONFIG-KEYS.md). Answers write `qa_memory_entries` through `ports.Memory`.

## Failure modes

| Failure | Response |
|---|---|
| No token, bad token | 401 `unauthorized` |
| Token of another tenant, unknown project | 404 `not_found` |
| Role too low (a viewer answering, a qa user assuming) | 403 `forbidden`, audited by the middleware |
| No `X-Forge-Project` | 400 `bad_request` |
| MEMORY write fails | 500 `internal`; nothing is stored, the person may retry |
| Bus publish or run resume fails after the answer is stored | 200, logged; `run.status` shows whether the run moved |

## Observability

Structured log lines carry the request fields (`req_id`, `tenant_id`, `project_id`) and never the text of an answer. Events: `com.forgeqa.clarification.answered` (`clarificationId`, `runId`, `n`, `actor`, plus `projectId` and `ticketRef`) and `com.forgeqa.run.resumed` (`runId`, `fromStage`, `actor`, plus `projectId`); see [BUS_EVENTS](../contracts/BUS_EVENTS.md). The middleware audits every 403.

## How to run it

```bash
go test ./cmd/qa-api/... -run Clarif
```

The tests mount the routes behind the real `Bearer`, `Project` and `Require` middleware and the live `auth.Routes` table, over `fakes.Memory`, `fakes.Runs` and `bus.FakeBus`. The routes are mounted in `cmd/qa-api/routes.go` when `routeDeps.Clarifications` is set; the process builds that service when W-015's store is wired.
