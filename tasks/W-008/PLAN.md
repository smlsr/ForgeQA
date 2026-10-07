---
ticket: W-008
prompt: Implement W-008
branch: warp/W-008-FQA-296
status: pr-open
updated: 2026-10-07T15:30
---
# W-008 — S04 complexity scores and blast radius: deterministic factors, Jira fields

## Goal
`pkg/lib/stages/s04scores` is pipeline stage S04. It computes task complexity, testing complexity and blast radius as `round(sum(weight x value) x 100)` clamped to 0..100, with a factor table (name, weight, value, evidence) per score. `qa-planner` writes a rationale that must name three factors; otherwise a template is used. The three integers go to the tracker and the bundle.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestS04_AC1_leafChangeHasSmallBlastRadiusAndEveryDefaultWeight` | `go test ./pkg/lib/stages/s04scores/...` | pass |
| AC-2 | `TestS04_AC2_sharedSchemaBreakingChangeScoresHighAndWritesIntegerFields`, `..._projectFieldIdsAreUsedForTheWrite`, `..._ticketlessRunWritesNoTrackerField` | same | pass |
| AC-3 | `TestS04_AC3_rationaleNamingOneFactorIsRetriedThenTemplated`, `..._templateListsTheTopThreeFactorsByContribution`, `..._rationaleAcceptedAfterOneRetryAndErrorsUseTheTemplate` | same | pass |
| AC-4 | `TestS04_AC4_sameImpactSetGivesIdenticalIntegers` | same | pass |
| AC-5 | `TestS04_AC5_factorNormalization` (46 table rows), `..._defaultWeightsMatchThePublishedTable`, `..._weightsConfig`, `..._scoresAreRoundedAndClamped`, `..._rationaleValidation`, `..._templateBreaksTiesByWeightThenName`, `..._noveltyUsesEmbeddingsOfPreviousTickets`, `..._scoreWeightsComeFromThresholds`, `..._badWeightsFailTheStage`, `..._trackerFailureDoesNotChangeTheScores`, `..._stageCostIsTheRationaleSpend` | same | pass |

## Files (all inside the lock units)
- `pkg/lib/stages/s04scores/{doc,weights,factors,score,rationale,stage}.go` and tests `fixtures_test.go`, `s04scores_test.go`, `factors_test.go`.
- `docs/technical/worker/s04-complexity-scores-blast-radius.md`.
- `tasks/W-008/`.

## Steps
- [x] 1. Plan from ticket, PIPELINE.md S04, `pkg/common` score types, ports and the pipeline stage contract.
- [x] 2. Weights: defaults, overrides, validation.
- [x] 3. Factor definitions and normalization.
- [x] 4. `Compute`, clamping, rationale validation, retry and template.
- [x] 5. Stage: read S03/S03b, callers via CodeIndex, novelty via qa-embed, bundle, tracker fields.
- [x] 6. Tests per AC through the in-memory worker harness, plus table tests per factor.
- [x] 7. Technical page.
- [x] 8. Verify: AC command with `-race -cover`, `make fmt-check forbidden`, docs-check.

## Decisions
- One qa-planner call per score (three calls), each with its own single retry, because each `ComplexityScore` carries its own rationale and is validated against its own factors.
- Factors that need data S04 does not have yet (S05 inventory, S05a applicability) use what is already in the run: implied test kinds come from the impact set; existing coverage is the brief's `existingTests` count (0.5 when there is no brief).
- Factor names are the keys of `thresholds.scoreWeights`; the rationale validator also accepts the human label ("fan-in" for `fanIn`).
- A tracker write failure is logged and does not fail the stage: the numbers are in the bundle and the poller rewrites the fields on `run.finished`.
- Bad `scoreWeights` fail the stage so a typo cannot silently shift scores.
- `init` registers the stage in `pipeline.Default`, as the pipeline docs describe for stage tickets.

## Blockers
- `common.Thresholds` (outside the lock) has no `scoreWeights` field and `ports.ConfigReader` returns only `ProjectConfig`, so the stage reads the weights through the `Options.Weights` interface. The composition root must supply an implementation that reads `thresholds.scoreWeights`; `CONFIG-KEYS.md` should list the key. `cmd/qa-worker/wire.go` registration of `Options.Weights` and `Options.History` is not done: `cmd/` is outside the lock units.

## Verification
- `go test ./pkg/lib/stages/s04scores/... -race -cover`: ok, 91%.
- `make fmt-check forbidden`, `go run ./cmd/docs-check`: clean.
- `golangci-lint` is not installed in this environment; `go vet` is clean.

## Re-plans
<!-- none -->

## Review
Self-review: all files inside the lock; no prompt or completion bodies are logged; no time, map-order or randomness in the numbers; rationale request carries the factor table only.
