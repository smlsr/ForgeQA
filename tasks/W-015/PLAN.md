---
ticket: W-015
prompt: Implement W-015
branch: warp/W-015-FQA-288
status: verifying            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:00
---
# W-015 — Clarification engine: questions, delivery, parking, answers, assume mode

## Goal
`pkg/lib/clarify` requests, delivers, parks, answers, resumes, dedupes against MEMORY, assumes and expires clarifications, all against fakes.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestClarify_AC1_requestDeliversAndParks` (+ `_repeatedRequestReusesTheOpenRow`, `_deliveryFailureStillParks`, `_ttlComesFromConfig`) | `go test ./pkg/lib/clarify/... -run AC1` | pass |
| AC-2 | `TestClarify_AC2_answersWriteMemoryAndResumeOnce` (+ validation, resume retry) | `go test ./pkg/lib/clarify/... -run AC2` | pass |
| AC-3 | `TestClarify_AC3_memoryAnswerReplacesTheQuestion` (+ similar question, no models, embed failure) | `go test ./pkg/lib/clarify/... -run AC3` | pass |
| AC-4 | `TestClarify_AC4_assumeModeRecordsAndDoesNotPark` (+ rejects answers, no model, memory) | `go test ./pkg/lib/clarify/... -run AC4` | pass |
| AC-5 | `TestClarify_AC5_expireKicksBackWithUnansweredQuestions` (+ sweep continues) | `go test ./pkg/lib/clarify/... -run AC5` | pass |
| AC-6 | all `TestClarify_AC6_*` plus the whole package | `go test ./pkg/lib/clarify/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/clarify/` — engine, store interface and MemStore, dedupe, assume mode, port adapter, tests
- `templates/comments/clarification/` — `clarification.md` (requested, expired) and `embed.go`
- `docs/technical/worker/clarification-engine.md` — technical page
- `tasks/W-015/` — this plan and RESULT.json

## Steps
- [x] 1. Types, Store, MemStore — proves: package builds
- [x] 2. Ask: validation, MEMORY dedupe, open request, delivery, ErrAwaiting — proves: AC-1, AC-3
- [x] 3. Assume mode and RISK notes — proves: AC-4
- [x] 4. Answer and resume — proves: AC-2
- [x] 5. Expire — proves: AC-5
- [x] 6. Port adapter passes `portstest.ClarifySuite` — proves: AC-6
- [x] Docs: technical page `docs/technical/worker/clarification-engine.md` (`go run ./cmd/docs-check` ok)
- [x] Verify: `go test -race ./pkg/lib/clarify/...`, `go vet`, `gofmt`, `scripts/forbidden.sh`
- [x] RESULT.json filled

## Decisions
- The comment template lives in the directory `templates/comments/clarification/` (file `clarification.md` plus `embed.go`) because `go:embed` cannot reach a file outside its package directory and the lock is that path. Source: ticket lock list.
- `Ask` returns an `Outcome` (memory hits, assumptions, RISK notes); `Port().Request` is the narrow `ports.Clarify` view. Source: AC-3 and AC-4 need data the port cannot carry.
- Assumptions are not a column of `qa_clarifications`; they are stored in `answers` with actor `assumed` by a DB store, and in `Record.Assumptions` by MemStore. No migration (ticket: dataMigration none).
- "All blocking questions answered" means every question of the request; the ticket defines no non-blocking question.
- The engine does not publish `run.resumed`: `Runs.Resume` (qa-api) does, so the event is not duplicated. The test double publishes it like the real Runs and AC-2 counts exactly one.
- `RunKicker` is a new small interface because `ports.Runs` has no kick-back call and the work-queue state machine does not allow `kicked_back` from `awaiting_clarification`.
- Questions answered from MEMORY are not stored in the row; the row holds only what is still open.

## Blockers
- A database `Store` over `qa_clarifications` and the runner-side `RunKicker` are not built here (outside the lock, DB integration is wired by the composition roots); `MemStore` and test doubles cover the engine.
- `ports.Memory.AnswerFromClarification` takes no run id, so the qa_answers entry carries source `clarification` without `runId`. Filling it needs a port change outside this ticket.

## Re-plans

## Verification
- `go test -race -count=1 -cover ./pkg/lib/clarify/...` → ok, 91.1% coverage, 22 tests.
- `go vet ./pkg/lib/clarify/ ./templates/...`, `gofmt -l` clean, `scripts/forbidden.sh` clean, `go run ./cmd/docs-check` ok.

## Review
Engine is a single package behind ports; delivery failures never block parking; resume is idempotent and retried by the next Answer. Follow-ups: DB Store, runner RunKicker wiring, A-013/C-007 callers.
