---
ticket: W-012
prompt: Implement W-012
branch: warp/W-012-FQA-252
status: pr-open
updated: 2026-10-06T22:40
---
# W-012 — Strategy selection engine: signals, maturity, history, vetoes, gaps → proposals

## Goal
`pkg/lib/strategies` implements `ports.Selector`: per case it scores the skills that prove the case kind, applies the first matching strategy, MEMORY `do_not` vetoes, environment requirements and the cost ceiling, and returns a deterministic `StrategySelection`. No fit becomes a gap with a learner proposal and RISK notes.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestSelect_AC1_redisStreamPicksRedisInject` | `go test ./pkg/lib/strategies/... -run Select` | pass |
| AC-2 | `TestSelect_AC2_strategyWeightZeroExcludesAndMakesAGap`, `TestSelect_AC2_weightZeroLeavesAnotherUISkill` | same | pass |
| AC-3 | `TestSelect_AC3_memoryDoNotVetoesAndProposesAGap` | same | pass |
| AC-4 | `TestSelect_AC4_costlyTopCandidateNeedsApproval` (+2 ceiling tests) | same | pass |
| AC-5 | `TestSelect_AC5_twelveCasesAreDeterministicAndCorrect`, `TestSelect_AC5_sameInputsInAnyOrderGiveTheSameChoice` | same | pass |

## Files (all inside the lock units)
- `pkg/lib/strategies/{strategies,select,score}.go` and tests `fixture_test.go`, `select_test.go`.
- `docs/technical/worker/strategy-selection-engine.md`.
- `tasks/W-012/`.

## Steps
- [x] 1. Plan from ticket, STRATEGIES.md, ports and `pkg/common` types.
- [x] 2. Interfaces and `Engine` (`strategies.go`).
- [x] 3. Scoring helpers (`score.go`).
- [x] 4. Selection, gaps, approvals, `Plan` (`select.go`).
- [x] 5. Tests per AC, 12-case fixture, `portstest.SelectorSuite` against the real engine.
- [x] 6. Technical page.
- [x] 7. Verify: AC command, race, golangci-lint, docs-check, forbidden.

## Decisions
- `common.StrategySelection` has no `needsApproval` field and `pkg/common` is outside the lock. `Engine.Evaluate` returns `Result{Selection, NeedsApproval, ApprovalID}`; `Select` (the port) returns the selection whose last reason starts with `needsApproval`.
- Inputs no port covers (qa_strategies, qa_strategy_selections, per-case facts, history, learner W-026, RISK notes) are small interfaces in the package (`Store`, `Source`, `History`, `Learner`, `RiskSink`); implementing tickets supply them.
- Pins force a skill into the candidate set; they do not force the win. Weight 0, forbidKinds and vetoes still exclude it.
- Ceiling = lower of project `skills.costCeiling` and strategy `costCeiling`; default medium.
- `requireKinds` is checked per case: a gap for a required kind says so. A plan-level check is not part of the ACs.
- Bundle file is a JSON array of `StrategySelection`.
- `Plan` is where persistence happens, because `Select(ctx, case, facts)` carries no run id.

## Blockers
- Registration in `cmd/qa-worker/wire.go` is not done: the engine needs `Store`, `Source`, `History`, `Learner` and `RiskSink` implementations that other tickets own, and `cmd/` is outside the lock units.

## Verification
- `go test ./pkg/lib/strategies/... -run Select -race -cover`: ok, 94.1%.
- `golangci-lint run ./pkg/lib/strategies/...`, `make fmt-check forbidden`, `go run ./cmd/docs-check`: clean.
- `go test -race -count=1 ./pkg/... ./cmd/...`: ok.
- `make check` stops at the MkDocs build (no Docker) and gitleaks was not run beyond `make tools` availability.

## Re-plans
<!-- none -->

## Review
Self-review: all files inside the lock; no secret value is stored or logged; no time or map-order dependence.
