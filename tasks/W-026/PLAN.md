---
ticket: W-026
prompt: IMPLEMENT W-026
branch: cursor/w-026-learning-engine-ce0b
status: pr-open            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:00
---
# W-026 — Learning engine: proposals from gaps, verifiers, patterns, failures, humans

## Goal
`pkg/lib/learn` watches finished runs and drafts improvements (a skill folder, a strategy change, a template patch, a MEMORY entry) with evidence, hands them to human review through `qa_strategy_proposals`, applies the decision, and promotes or demotes experimental skills on their results.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestLearn_AC1_repeatedVerifierDraftsASkillZip` | `go test ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn` | pass |
| AC-2 | `TestLearn_AC2_gapProposalFromARun` | same | pass |
| AC-3 | `TestLearn_AC3_failurePatternDedupedPerSignature` | same | pass |
| AC-4 | `TestLearn_AC4_promotesGreenSkillAndDemotesFlakySkill` | same | pass |
| AC-5 | every detector, draft generation with mocks, dedupe, decide effects, promotion/demotion: `TestLearn_AC5_*` | same | pass |

## Files (all inside my lock units)
- `pkg/lib/learn/` — engine, detectors, skill-zip drafting, decide, promotion, GORM store; `learntest/` has the in-memory doubles.
- `docs/technical/worker/learning-engine.md` — technical page.
- `tasks/W-026/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [x] 2. Types, ports (Store, Source, SkillRegistry, StrategyWriter, RepoWriter), engine core with dedupe/publish/notify.
- [x] 3. Detectors: gap, failure_pattern, repeated_verifier (+ skill zip), pattern, human.
- [x] 4. Decide (approve/reject/request_changes) and promotion/demotion.
- [x] 5. DBStore over qa_strategy_proposals; learntest doubles.
- [x] 6. Tests per AC, plus edge cases.
- [x] 7. Docs page.
- [x] 8. Verify: AC command, gates, self-review. RESULT.json. PR.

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
<!-- none: every AC is built and tested. Wiring is left to the owners below. -->
- `learn.SkillRegistry`, `learn.StrategyWriter` and `learn.RepoWriter` have no production implementation on `main` (skills catalog, config revisions, connector file write); the engine is tested against `learntest` doubles.
- A-016 must call `Decide` and publish `strategy.decided`; the nightly job and the S11 hook must call `Nightly` and `OnRunFinished`.

## Re-plans
<!-- none -->

## Verification
- `go test ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn`: ok (strategies has no `Learn` tests; `*Engine` is compile-checked against `strategies.Learner`).
- `DATABASE_URL=postgres://...localhost... go test -race -count=1 -cover -tags integration ./pkg/lib/learn/...`: ok, 88.7 percent; local Postgres 16 with `scripts/install-schema.sh` (migrations 001-006); `DBStore` round trip and the engine on `DBStore` pass.
- `make fmt-check forbidden`: exit 0. `golangci-lint run ./pkg/lib/learn/...`: no findings. `go run ./cmd/docs-check`: ok. `gitleaks git --log-opts=origin/main..HEAD .`: no leaks. `go build ./...`: ok. `git diff origin/main -- go.mod go.sum`: empty.
- Mutation spot checks (reverted after each): `>` to `>=` on the flake limit, `>=` to `>` on green runs, dropping the approved-blocks-repeat rule, dropping the rejected-and-cited rule, counting members instead of distinct runs (verifiers and failures), a pattern threshold of 3, dropping redaction of the signature, leaving a proposal `proposed` after approve: each fails at least one test.
- `make check` also runs MkDocs through Docker and the pnpm gates; neither is touched by this ticket and this VM runs neither.

## Review
<!-- filled before the PR -->
- Everything is in `pkg/lib/learn`, `docs/technical/worker/learning-engine.md`, `tasks/W-026` and one lesson. No new module, migration, config key or bus type. No TODO and no commented-out code.
- Simplification made: one `submit` path for every detector (dedupe, build only when new, save, announce); one clustering helper for verifiers and patterns.
- Risks: the similarity matrix is O(n squared) over what the `Source` returns, so the `Source` window matters; the per-project lock is per process (a second worker could race a duplicate, there is no unique key on the signature); the selection-time gap evidence has no run id until the run finishes.
- Follow-ups: A-016 (`Decide`, `strategy.decided`), the skills catalog (`SkillRegistry`), config revisions (`StrategyWriter`), connectors (`RepoWriter`), the S11 and nightly callers.
- Lesson: `tasks/lessons/worker--W-026--redact-derived-text-not-only-excerpts.md`.
