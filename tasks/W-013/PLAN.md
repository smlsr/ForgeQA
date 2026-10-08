---
ticket: W-013
prompt: IMPLEMENT W-013
branch: warp/W-013-FQA-287
status: ready-for-review   # planning | building | verifying | ready-for-review | partial (see Blockers)
updated: 2026-10-07T18:20
---
# W-013 — S06 plan generator: cases, RTM, environments, data needs, gates, Jira attachment

## Goal
`pkg/lib/stages/s06plan` is the plan half of stage S06: it assembles the planner input, asks `qa-planner` for the plan, validates it (applicability, RTM), selects every case's skill, copies the S05 decisions, writes the plan to the tracker and parks the run for plan approval.

## Acceptance criteria → tests
| AC | Test names | Command | Status |
|---|---|---|---|
| AC-1 | `TestS06Plan_AC1_loggerTicketPlanHasFiveCasesFullRTMAndNoPerfSkill`, `..._assemblyPutsEveryInputBlockInTheRequest`, `..._s05DecisionsAreCopiedAndStageCostIsTheModelSpend`, `..._runCasesRecordSkillsAndDecisions`, `..._selectionGapIsARiskNoteNotASilentCase`, `..._parseThresholds`, `..._applyCoveragePrecedence` | `go test ./pkg/lib/stages/s06plan/... -run AC1` | pass |
| AC-2 | `TestS06Plan_AC2_missingCaseRegeneratesOnceWithTheGapNamed`, `..._stillMissingIsRTMIncompleteAndARiskNeverASilentPass`, `..._unrepairableProblemsFailTheStage`, `..._validationRejects...` | `go test ./pkg/lib/stages/s06plan/... -run AC2` | pass |
| AC-3 | `TestS06Plan_AC3_attachmentIsIdempotentByNameAndLabelIsSetOnce`, `..._descriptionSectionIsReplacedInPlace`, `..._commentTargetUpsertsOneComment`, `..._qaStatusIsPlanReady...`, `..._attachmentHoldsTheRenderedPlan` | `go test ./pkg/lib/stages/s06plan/... -run AC3` | pass |
| AC-4 | `TestS06Plan_AC4_approvalParksTheRunAndResumeDoesNotPlanAgain`, `..._stillPendingParksAgain...`, `..._rejectedPlanFailsTheStageWithReason`, `..._noApprovalWhenTheProjectDoesNotAskForOne` | `go test ./pkg/lib/stages/s06plan/... -run AC4` | pass |
| AC-5 | every `TestS06Plan_*` | `go test ./pkg/lib/stages/s06plan/... -run Plan` | pass |

## Files (all inside my lock units)
- `pkg/lib/stages/s06plan/` — `stage.go`, `input.go`, `planner.go`, `validate.go`, `finish.go`, `jira.go`, `render.go`, `nfr.go`, `steps.go`, `store.go`, `types.go`, tests, `integration_test.go` (tag `integration`).
- `skills/roles/qa/s06-plan/` — `S06-plan.md` prompt and `embed.go`.
- `docs/technical/worker/s06-plan-generator.md`, `tasks/W-013/`.

## Steps
- [x] 1. Read ticket, PIPELINE.md, JIRA.md, schemas, ports, W-001 runner and the S10 stage as the model
- [x] 2. Input assembly, NFR threshold parsing, prompt
- [x] 3. Planner call, validation, one regeneration with the gap named, `rtmIncomplete` + RISK
- [x] 4. Finish: S05 decisions, selection, RTM, exit criteria, estimates, provisional steps
- [x] 5. Side effects: bundle, `qa_run_cases`, Jira target / label / QA Status, idempotent
- [x] 6. Plan approval parking and resume without regeneration
- [x] 7. Tests per AC, mutation checks, integration test against the compose Postgres
- [x] 8. Technical page, `make fmt-check vet forbidden`, `docs-check`

## Decisions
- The prompt lives at `skills/roles/qa/s06-plan/S06-plan.md` (not `skills/roles/qa/S06-plan.md` as the ticket text says): the lock unit is `skills/roles/qa/s06-plan`.
- The plan has no field for "not applicable" lines, so they are an extra top-level `notApplicable` list of the stage output (schema S06 allows extra keys). The stage writes them from the S05 decisions, not from the model; a case of a not-applicable kind is rejected, so the NFR of the logger ticket is proved by an `observability` case.
- NFR ids (`NFR-1`) may appear in `case.acIds` and in the RTM, so an NFR is traceable like a criterion. `qa_run_cases` only gets rows for real criteria.
- `qa_run_cases` has no case-id column and the ticket's "no migration" holds, so case ids are only in the S06 output and `06-plan.json`; the rows carry skill key, decision and asset.
- The runner stores no output for a parked stage, so the stage keeps the generated plan itself (`PlanStore`, object-store backed in production). Resume after the approval finds it and does not call the model; a retried stage repeats only the idempotent writes. `replan` mode regenerates once per run.
- Regeneration is one extra attempt with `problemsToFix` and `previousAnswer`. Gaps that remain are `rtmIncomplete` + `RISK:` (stage ok); every other problem fails the stage (fail closed).
- `RunOptions.PlanApproval` is not visible to a stage (`common.Run` has no options), so only `pipeline.planApproval` is honoured.
- The steps half is W-014. `Options.Steps` is its seam; without it provisional revision 1 steps are derived from the cases so the S06 output satisfies `schemas/stage-S06.json` (`steps` is required).
- `Options.Models` and `Options.Selector` replace the run's ports; they exist so tests can script the planner, because `pipelinetest` builds the fakes inside the runner.
- No new metric: the OTEL catalog is outside this ticket's locks.
- The clarification half of S06 (questions for missing facts) belongs to the steps half and is not built here.

## Verification
- `go test -race -count=1 ./pkg/lib/stages/...`: ok.
- `go test -count=1 -run Plan ./pkg/lib/stages/s06plan/...`: 35 tests ok; coverage 79.8% of the package (the remaining gap is `GormCaseStore`, covered by the integration test).
- `go test -tags integration ./pkg/lib/stages/s06plan/...` against the compose Postgres: ok (write, replace, keep rows with a result, idempotent, unknown run).
- Mutation checks: dropping the label-exists check fails `AC3_attachmentIsIdempotent...` (2 SetLabels calls); always regenerating fails every `AC4` test.
- `make fmt-check vet forbidden` clean; `go run ./cmd/docs-check` ok.
- `make check` was not run in full: the frontend gate needs the pnpm workspace and this ticket touches no TypeScript; `golangci-lint` is not installed on this runner.

## Review
- Inside lock units: `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-plan`, `tasks/W-013`, `docs/technical/worker/s06-plan-generator.md`. No shared append-only file touched.
- Fail closed: invalid plan after one retry fails the stage, a missing criterion is a visible RISK, a tracker failure fails the stage and leaves the saved plan for the retry.
- Blocker: registering the stage in `cmd/qa-worker` is outside the locks (RESULT.json blockers).
