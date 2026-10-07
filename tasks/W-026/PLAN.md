---
ticket: W-026
prompt: IMPLEMENT W-026
branch: cursor/w-026-learning-engine-ce0b
status: planning            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:00
---
# W-026 — Learning engine: proposals from gaps, verifiers, patterns, failures, humans

## Goal
`pkg/lib/learn` watches finished runs and drafts improvements (a skill folder, a strategy change, a template patch, a MEMORY entry) with evidence, hands them to human review through `qa_strategy_proposals`, applies the decision, and promotes or demotes experimental skills on their results.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestLearn_AC1_repeatedVerifierDraftsASkillZip` | `go test ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn` | todo |
| AC-2 | `TestLearn_AC2_gapProposalFromARun` | same | todo |
| AC-3 | `TestLearn_AC3_failurePatternDedupedPerSignature` | same | todo |
| AC-4 | `TestLearn_AC4_promotesGreenSkillAndDemotesFlakySkill` | same | todo |
| AC-5 | every detector, draft generation with mocks, dedupe, decide effects, promotion/demotion: `TestLearn_AC5_*` | same | todo |

## Files (all inside my lock units)
- `pkg/lib/learn/` — engine, detectors, skill-zip drafting, decide, promotion, GORM store; `learntest/` has the in-memory doubles.
- `docs/technical/worker/learning-engine.md` — technical page.
- `tasks/W-026/` — this plan and RESULT.json.

## Steps
- [ ] 1. Plan committed.
- [ ] 2. Types, ports (Store, Source, SkillRegistry, StrategyWriter, RepoWriter), engine core with dedupe/publish/notify.
- [ ] 3. Detectors: gap, failure_pattern, repeated_verifier (+ skill zip), pattern, human.
- [ ] 4. Decide (approve/reject/request_changes) and promotion/demotion.
- [ ] 5. DBStore over qa_strategy_proposals; learntest doubles.
- [ ] 6. Tests per AC, plus edge cases.
- [ ] 7. Docs page.
- [ ] 8. Verify: AC command, gates, self-review. RESULT.json. PR.

## Decisions
- `skills.Registry` (named by the ticket) is not on `main` and `ports.Skills` cannot install or change maturity. The learner owns a small `SkillRegistry` interface (InstallExperimental, Enable, Experimental, SetMaturity) and a `StrategyWriter` (config revision kind strategy); the owning tickets implement them. Same for `RepoWriter` (file write on a branch), as in `pkg/lib/memory`.
- `pkg/lib/strategies` is not edited. `*learn.Engine` implements `strategies.Learner` (`ProposeGap`), so S06 hands gaps straight over; `OnRunFinished` reads the run's gaps again from the `Source` and adopts the evidence the selection-time call left without a run id.
- Run history comes through a read-only `Source` (verifier uses, authoring diffs, failures, skill outcomes, catalog, gaps). No new table, no migration.
- Dedupe: every draft carries a `signature`; one open proposal (proposed, in_review, changes_requested) per kind and signature, new evidence is merged into it and nothing is published twice. An approved proposal blocks a repeat; a rejected one blocks it until a run that it did not cite appears.
- Failure patterns only for `environment`, `infra` (-> MEMORY `environments`) and `flaky` (-> `known_flakes`). A repeated product failure is a real defect, a test defect is the author's to fix; neither is hidden by a memory entry.
- Similarity: `qa-embed` through `ports.Models`, cosine >= 0.85, single-linkage clusters, at least 3 distinct runs (verifiers) or 5 (patterns). When the model fails the detector falls back to trigram similarity.
- Promotion: skill `learning` block, else project `learning`, else 5 green runs and 0.25. Demotion needs at least 3 runs in the sample so one flaky first run does not disable a skill.
- Promotion and demotion are recorded as proposed `strategies` entries (source run_learning); human decisions are proposed then confirmed with the actor.
- `strategy.decided` is published by the API (A-016), which calls `Decide`; the learner publishes only `strategy.proposed`.

## Blockers
<!-- none yet -->

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
