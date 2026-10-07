---
ticket: A-013
prompt: IMPLEMENT A-013
branch: warp/A-013-FQA-293
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T16:00
---
# A-013 — Clarifications API: list, answer, resume run, memory qa_answers

## Goal
HTTP handlers in `cmd/qa-api/handlers/clarifications`: list and read clarifications, answer a numbered question (stored with actor and time, written to MEMORY `qa_answers` at confidence 1.0, `clarification.answered` published, the parked run resumed when the blocking questions are answered), and assume an open request (project_admin) with a risk flag.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestClarifications_AC1_twoAnswersWriteMemoryAndResumeOnce` (+ non-blocking question, whole-request park, run not awaiting, memory failure, bus failure) | `go test ./cmd/qa-api/... -run Clarif` | pass |
| AC-2 | `TestClarifications_AC2_unknownQuestionIs404`, `..._aClosedClarificationIs409`, `..._theSameQuestionAnsweredTwiceIs409`, `..._badBodiesAndUnknownIds` | `go test ./cmd/qa-api/... -run Clarif` | pass |
| AC-3 | `TestClarifications_AC3_assumeAndFlagStoresAssumedWithoutParkingTheRun` (+ ask mode, empty questions) | `go test ./cmd/qa-api/... -run Clarif` | pass |
| AC-4 | `TestClarifications_AC4_aViewerCannotAnswerOrAssume`, `..._anotherTenantGets404`, `..._anotherProjectOfTheTenantGets404`, `..._everyRouteHasARoleRule` | `go test ./cmd/qa-api/... -run Clarif` | pass |
| AC-5 | `TestClarifications_AC5_*`: list/filter/paginate, get, assume, approver answers, concurrency, mount | `go test ./cmd/qa-api/... -run Clarif` | pass |

## Files
- `cmd/qa-api/handlers/clarifications/` — `clarifications.go` (routes), `service.go` (answer, assume, open, resume), `store.go` (`Store`, `MemStore`), `types.go`, tests (lock).
- `docs/technical/api/clarifications-api.md`, `tasks/A-013/` (lock).
- Append-only shared lines: `cmd/qa-api/routes.go` (`routeDeps.Clarifications` + one `Mount` line), `pkg/lib/auth/routes.go` (`RolesAnswer` + four route rules).

## Steps
- [x] 1. Read ticket, ports (`Clarify`, `Memory`, `Runs`), fakes, auth route table, httpx, library handler pattern.
- [x] 2. `Store` and `MemStore`.
- [x] 3. `Service`: Answer, Assume, Open (assume_and_flag), resume rule.
- [x] 4. Handlers, types, mount, auth rules.
- [x] 5. Tests per AC.
- [x] 6. Docs page.
- [x] 7. Verify (`go test -race`, vet, golangci-lint, forbidden, docs-check, gitleaks), RESULT.json, PR.

## Decisions
- `pkg/lib/clarify` (W-015) is not on `main`. The package declares `Service` and `Store` over the existing ports (`ports.Memory`, `ports.Runs`, `bus.Publisher`); C-007 and the CLI call `Service.Answer`. W-015 supplies the SQL `Store`.
- `ports.Clarify.Answer` returns no actor, time or run link and cannot refuse a closed request, so it is not used by the handlers; the `Service` owns the answer.
- The MEMORY write goes through `ports.Memory.AnswerFromClarification`, which sets section `qa_answers`, active, confidence 1.0 and source kind `clarification`. The port takes no run id, so `source.runId` is not set; the answer row carries the run link.
- The check, the MEMORY write and the save run in `Store.Update`, so a refused or failed answer stores nothing and a double answer is a 409.
- Resume rule: all questions with `blocks` answered; with no `blocks` anywhere (run parked on the whole request) the first answer. `run.resumed` is published by the answer that makes the request ready, only when the run is `awaiting`.
- Status becomes `answered` only when every question has an answer; a non-blocking question stays answerable after the run resumed.
- Assume resumes a parked run (an open request would otherwise strand it) and writes no MEMORY entry. Default assumption text says the most conservative reading is used.
- A new role set `RolesAnswer` (qa, approver, project_admin and above) because no existing set matches "qa|approver|project_admin answer".
- `api/openapi` is not touched: `forge-qa-ext.yaml` (which lists the clarification paths) exists only as the frozen copy under `FORGEQA/spec/openapi`, and no live `api/openapi/forge-qa-ext.yaml` is on `main`. Response shapes stay compatible with the generated console contract (`items[]` with `questions`, `answers`, `status`).
- A bus or resume failure after the answer is stored is logged and the call answers 200.

## Blockers
- W-015 `pkg/lib/clarify` and its SQL `Store` are not on `main`; `cmd/qa-api` does not build the service yet (`routeDeps.Clarifications` is nil), so the routes are mounted when that wiring lands.
- Live OpenAPI entries for the four clarification operations wait for a live `api/openapi/forge-qa-ext.yaml` (see Decisions).

## Re-plans
<!-- none -->

## Verification
- `go test -race -count=1 -cover ./cmd/qa-api/handlers/clarifications/` pass, coverage 90.9%.
- `go test ./cmd/qa-api/... -run Clarif` pass; `go test -count=1 ./cmd/... ./pkg/lib/auth/...` pass.
- `golangci-lint run ./cmd/qa-api/... ./pkg/lib/auth/...` clean; `scripts/forbidden.sh` clean; `go run ./cmd/docs-check` ok; gitleaks no leaks.

## Review
Self-review: inside lock units plus the two append-only files; no commented-out code; answer text never logged; errors carry no other tenant's data.
