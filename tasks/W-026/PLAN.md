---
ticket: W-026
prompt: Implement W-026
branch: warp/W-026-FQA-267
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:00
---
# W-026 — Learning engine: proposals from gaps, verifiers, patterns, failures, humans

## Goal
`pkg/lib/learn` watches selection gaps, repeated custom verifiers, recurring authoring patterns and failure signatures, drafts a proposal with evidence (a skill folder zip, a strategy body, a template patch or a MEMORY suggestion), stores it in `qa_strategy_proposals`, publishes `com.forgeqa.strategy.proposed` and notifies. `Decide` applies a human decision. Promotion and demotion move experimental skills on their green runs and flake rate.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestLearn_AC1_repeatedVerifierDraftsSkillZip` | `go test ./pkg/lib/learn/... -run AC1` | pending |
| AC-2 | `TestLearn_AC2_gapProposalAndEvent` | `go test ./pkg/lib/learn/... -run AC2` | pending |
| AC-3 | `TestLearn_AC3_failurePatternDedupedPerSignature` | `go test ./pkg/lib/learn/... -run AC3` | pending |
| AC-4 | `TestLearn_AC4_promotionAndDemotion` | `go test ./pkg/lib/learn/... -run AC4` | pending |
| AC-5 | every detector, draft, dedupe, decide, promotion test | `go test ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn` | pending |

## Files (all inside my lock units)
- `pkg/lib/learn/` — engine, detectors, draft zip, decide, promote, memstore, tests, testdata.
- `docs/technical/worker/learning-engine.md`
- `tasks/W-026/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [ ] 2. Types, Store, MemStore, Engine skeleton, events.
- [ ] 3. Detectors: gap, repeated_verifier (+ skill zip), pattern, failure_pattern, human.
- [ ] 4. Decide and promotion/demotion.
- [ ] 5. Tests per AC, fixtures.
- [ ] 6. Docs page.
- [ ] 7. Verify: AC commands, `make check` gates, self-review.
- [ ] 8. RESULT.json, PR.

## Decisions
- Narrow interfaces for what no port covers yet (`Registry` for experimental install and maturity, `Catalog` for skills that prove a kind, `Strategies` for config revisions, `TemplatePatcher` for the skills/ patch PR); each has a fake in the tests. Models, Memory, ConfigReader, Skills, ObjectStore and Notifier are the `pkg/lib/ports` ports.
- `qa_strategy_proposals` has no signature column; the dedupe signature lives inside the `draft` JSON.

## Verification
(filled in at the end)

## Review
(filled in at the end)

## Blockers
None yet.
