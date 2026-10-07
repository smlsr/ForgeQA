---
title: Clarification engine
ticket: W-015
audience: technical
related: [W-001, W-024, P-018, C-008]
updated: 2026-10-07
---
# Clarification engine

`pkg/lib/clarify` is the engine behind `ports.Clarify`. When a stage cannot infer how to run, seed or reach something it asks numbered questions instead of guessing, and it never asks the same thing twice. The three asking points are S03b (unknowns), S06 (missing facts) and S09 (environment unreachable: ask for a URL or a credentials reference).

The engine stores one `qa_clarifications` row per request, delivers it to the console, the tracker and the notifier, tells the runner to park the run, turns answers into MEMORY, resumes the run when the last answer arrives, and expires requests nobody answered. Answers arrive through A-013 (API) and C-007 (tracker comments); both call `Answer`.

## How it works

```mermaid
flowchart TD
  stage["S03b / S06 / S09"] -->|"Ask(run, stage, questions)"| mem{"MEMORY has an answer? similarity ≥ 0.85"}
  mem -->|"every question"| hit["no row; answered; memoryHit per question"]
  mem -->|"some or none"| mode{"clarification.mode"}
  mode -->|assume_and_flag| assume["row status assumed; best guess per question; RISK notes; run continues"]
  mode -->|ask| open["row status open; expires_at = now + ttlHours"]
  open --> jira["tracker: numbered comment (marker per request)"]
  open --> slack["notifier: clarification.requested"]
  open --> bus["bus: clarification.requested"]
  open --> park["return ErrAwaiting: the runner parks the run (awaiting_clarification)"]
  ans["/forge-qa answer n text"] -->|"Answer(id, n, text, actor)"| store["store answer; MEMORY qa_answers, confidence 1.0; bus clarification.answered"]
  store --> all{"every question answered?"}
  all -->|yes| resume["status answered; Runs.Resume at the asking stage, once"]
  all -->|no| wait["stay open"]
  sweep["Expire(ctx), scheduled by C-007"] --> due{"open and expires_at passed?"}
  due -->|yes| expired["status expired; tracker comment lists unanswered questions; run kicked_back; bus run.kicked_back"]
```

### Ask

`Ask(ctx, run, stage, questions)` returns an `Outcome`; `Port().Request` is the same call narrowed to `ports.Clarify`. Question numbers default to their position and must be unique.

1. **MEMORY dedupe.** The engine reads every active MEMORY entry of the project (all sections) and embeds the questions and the entries with `qa-embed`. For `qa_answers` entries (`Q: … A: …`) the question part is compared; for any other section the whole body is. A similarity of at least 0.85 answers the question: it is returned in `Outcome.MemoryHits` (`n`, question, answer, entry id, section, similarity) and the stage writes it as `memoryHit` in its output. When no model is configured, or embedding fails, questions match by their normalized text instead.
2. If MEMORY answered every question, no row is created, nothing is delivered, and the error is nil.
   A repeated `Ask` for a run and stage that already has an open row reuses it when every remaining question is on that row (a MEMORY hit may have shrunk the list); a different question set closes the old row as `expired` and opens a new one, so only one row is open per run and stage.
3. **Mode `assume_and_flag`.** Each remaining question gets an assumption from the model's best guess (`qa-plan`; "unknown" without a model). The row is stored with status `assumed`, no expiry, and nothing is sent to a person and no `clarification.requested` event is published (the poller and notifier consume it). The error is nil, so the run is not parked. `RiskNotes` (`RISK: assumed "…" for "…"`) are returned, and `Engine.Assumptions(runID)` / `RiskNotes(runID)` give the stored ones to the verdict engine, whose `Input.Assumptions` turns the overall result into RISK.
4. **Mode `ask`** (the default). The row is stored with status `open` and `expires_at = now + clarification.ttlHours` (default 72). Delivery:
   - tracker: `UpsertComment` on the ticket with marker `forge-qa:clarification:<id>`, rendered from `templates/comments/clarification/clarification.md` (numbered questions, why each is needed, `Answer with /forge-qa answer <n> "…"`);
   - notifier: event `clarification.requested` with `clarificationId`, `runId`, `ticketRef`, `questionCount`;
   - bus: `com.forgeqa.clarification.requested`.
   `channel` records `console` plus each of `jira` and `slack` that succeeded. A channel that fails is listed in `Outcome.DeliveryErrors` and logged; it never stops the run from parking, because the row is already stored and the console reads it.
   The call returns `ports.ErrAwaiting` and the runner parks the run, publishing `run.awaiting` with the clarification id. A stage that retries while the request is still open with the same questions gets the same row back, not a second one.

### Answer

`Answer(ctx, id, n, text, actor)` is serialized per engine:

- unknown id: `ErrNotFound`; unknown `n` or empty text: `ErrInvalid`; request already `expired` or `assumed`: `ErrInvalidState`;
- stores the answer (a repeated answer to the same `n` replaces it), writes a `qa_answers` MEMORY entry through `Memory.AnswerFromClarification` (confidence 1.0, status active, source `clarification`), and publishes `com.forgeqa.clarification.answered`;
- when every question has an answer the status becomes `answered` and the engine calls `Runs.Resume(runId, stage)` once. If Resume fails the error is returned, the request stays `answered` and not resumed, and the next `Answer` call retries it. A run that is no longer awaiting (`ErrConflict`) counts as resumed.

The qa-api implementation of `Runs.Resume` publishes `run.resumed` for the runner; the engine does not publish it itself, so the event is never sent twice.

### Expire

`Expire(ctx)` is the sweep that the C-007 schedule calls. For every `open` row whose `expires_at` has passed it sets status `expired`, upserts the tracker comment (same marker) so it lists only the unanswered questions, calls `RunKicker.KickBack(project, run, "clarification_expired")` and publishes `com.forgeqa.run.kicked_back` (`missing` holds the unanswered question texts; the notifier subscribes). One failing row does not stop the sweep; errors come back joined.

## Interfaces

| Surface | Contract |
|---|---|
| `New(Deps, Options)` | Requires `Store`, `Bus`, `Runs`, `Memory`, `Kicker`. `Tracker`, `Notifier`, `Models`, `Config` are optional. `Options`: `Clock`, `NewID`, `Logger` |
| `Ask`, `Answer`, `Expire`, `Assumptions`, `RiskNotes` | The engine API |
| `Port()` | `ports.Clarify`: `Request` and `Answer`. It passes `portstest.ClarifySuite` |
| `Store` | `Get`, `Save`, `FindOpen`, `ListExpired`, `ListByRun`. `MemStore` is the in-memory implementation |
| `RunKicker` | `KickBack(ctx, projectID, runID, reason)`. The runner side sets the run to `kicked_back` |

Bus events: publishes `clarification.requested`, `clarification.answered` and `run.kicked_back`, all in `docs/technical/contracts/BUS_EVENTS.md`. No contract changes.

## Data

One row per request in `qa_clarifications` (`questions`, `answers`, `status`, `channel`, `expires_at`; migration 004). No migration is needed. The engine also keeps the ticket reference, the resume flag, the tracker comment id and the assumptions (stored in `answers` with actor `assumed`) beside the row; a database `Store` must persist them. `MemStore` keeps them as `Record`.

## Config keys

`clarification.mode` (`ask` or `assume_and_flag`, default `ask`) and `clarification.ttlHours` (default 72), read per project through `ports.ConfigReader`. No new keys.

## Failure modes

| Failure | Behaviour |
|---|---|
| MEMORY unreadable | Warn, ask every question |
| Embedding fails or no model | Match by normalized question text |
| Tracker, notifier or bus delivery fails | Row stays, run still parks, channel listed in `DeliveryErrors` |
| Model fails in assume mode | Assumption is "unknown: no best guess was available"; the RISK note still names the question |
| `Runs.Resume` fails | `Answer` returns the error; the next `Answer` retries the resume |
| Kick-back fails on expiry | Row is already `expired`; the error is returned and the sweep goes on |
| Answer to an expired or assumed request | `ErrInvalidState` |

## Observability

Delivery and fallback decisions are logged through `pkg/util/log` (service `qa-worker`, module `clarify`) with redaction; question and answer text is never logged. Events on the bus are the audit trail: `clarification.requested`, `clarification.answered`, `run.kicked_back`.

## How to run the tests

```bash
go test ./pkg/lib/clarify/...
```

The tests use the fakes for tracker, notifier, memory, runs and config, the in-memory store, the fake bus and a bag-of-words embedder. `TestClarify_AC<n>_*` cover each acceptance criterion.
