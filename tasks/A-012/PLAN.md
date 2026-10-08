---
ticket: A-012
status: review
branch: warp/A-012-FQA-276
---
# A-012 Test steps API: revisions, comments, English rework, accept/reject, Jira write

## Goal
`/v1/steps/*` handlers in `cmd/qa-api/handlers/steps` over `ports.Steps` (Diff, Validate), a revision store
(`qa_test_step_sets`, `qa_step_comments`), the bus and the run engine.

## AC to test
| AC | Test |
|---|---|
| AC-1 | `TestSteps_AC1_humanEditIsRevision2WithOneModifiedStep`, `..._listShowsEveryRevisionWithStatusSourceAuthor`, `..._stepIdsStayAndNewStepsGetOne`, `..._invalidBodiesAreRefused`, `..._aSupersededRevisionCannotBeEdited` |
| AC-2 | `TestSteps_AC2_anAcceptedRevisionIsImmutable` |
| AC-3 | `TestSteps_AC3_reworkStartsAStepsReworkRunFromS06`, `..._theStarterReceivesTheInstructionScopeAndPreviousSet`, `..._reworkIsRefusedWhenARunHoldsTheTicketOrTheBodyIsBad`, `..._reworkHonoursTheIdempotencyKey`, `..._reworkWithoutARunEngineIs501` |
| AC-4 | `TestSteps_AC4_approverAcceptsPublishesAndUnlocksPhaseC` and five more (roles, supersede and idempotency, plan approval, validation, ticketless, lost event) |
| AC-5 | `TestSteps_AC5_wholeSetAndStepCommentsAreResolvedByTheNextAIRevision`, `..._aHumanRevisionResolvesNothingAndOpenCommentsCarryForward`, `..._theRevisedHandlerSkipsEventsItCannotUse` |
| AC-6 | `go test ./cmd/qa-api/... -run Steps` plus `TestSteps_AC6_*` (reject, isolation, not ready, route rules) |

## Files (all inside the lock)
- `cmd/qa-api/handlers/steps/` handlers, MemStore, GORM DBStore, tests
- `docs/technical/api/test-steps-api.md`
- shared append-only: `cmd/qa-api/routes.go`, `pkg/lib/auth/routes.go`, `api/openapi/forge-qa.yaml` (the `/v1/steps*` paths and schemas)

## Steps
- [x] read ticket, ports, fakes, schemas, voice and library handlers on main
- [x] store interface, MemStore, DBStore
- [x] list, get with diff and comments, put, comments, rework, accept, reject
- [x] bus handler that resolves comments on an AI revision
- [x] route table lines, route mount, openapi entries
- [x] tests per AC, integration tests against Postgres
- [x] docs page, RESULT.json

## Decisions
See RESULT.json `assumptions`.

## Blockers
- `pkg/lib/steps` (W-014) is not on main; the API calls `ports.Steps` and the tests use `fakes.Steps`.
- `POST /v1/phases/run` belongs to another ticket; the API unlocks phase C through a `PhaseGate` and the test stands in for the route.
- `routeDeps.Steps` is the hook; `router.go` and the composition root are outside the lock.

## Verification
- `go test ./cmd/qa-api/... -run Steps`: ok
- `go test -race -cover ./cmd/qa-api/handlers/steps/`: ok
- `go test -tags integration -run DBStore ./cmd/qa-api/handlers/steps/` against a scratch Postgres with db/migrations 001-009: ok
- `go test ./cmd/qa-api/... ./pkg/lib/auth/...`, gofmt, `go vet`, `scripts/forbidden.sh`, `go run ./cmd/docs-check`: ok

## Review
Self-review: edits and accepts check the revision state before any write and again inside the store transaction;
a lost publish is retried by a repeated accept; comment, instruction and reason sizes are bounded; a set of another
project is 404; no step text or comment text is logged.
