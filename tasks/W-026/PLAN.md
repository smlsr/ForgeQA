---
ticket: W-026
prompt: Implement W-026
branch: warp/W-026-FQA-267
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:00
---
# W-026 — Learning engine: proposals from gaps, verifiers, patterns, failures, humans

## Goal
`pkg/lib/learn` watches selection gaps, repeated custom verifiers, recurring authoring patterns and failure signatures, drafts a proposal with evidence (a skill folder zip, a strategy body, a template patch or a MEMORY suggestion), stores it in `qa_strategy_proposals`, publishes `com.forgeqa.strategy.proposed` and notifies. `Decide` applies a human decision. Promotion and demotion move experimental skills on their green runs and flake rate.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestLearn_AC1_repeatedVerifierDraftsSkillZip` | `go test ./pkg/lib/learn/... -run AC1` | pass |
| AC-2 | `TestLearn_AC2_gapProposalAndEvent` | `go test ./pkg/lib/learn/... -run AC2` | pass |
| AC-3 | `TestLearn_AC3_failurePatternDedupedPerSignature` | `go test ./pkg/lib/learn/... -run AC3` | pass |
| AC-4 | `TestLearn_AC4_promotionAndDemotion` | `go test ./pkg/lib/learn/... -run AC4` | pass |
| AC-5 | every detector, draft, dedupe, decide, promotion test | `go test ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn` | pass |

## Files (all inside my lock units)
- `pkg/lib/learn/` — engine, detectors, draft zip, decide, promote, memstore, tests, testdata.
- `docs/technical/worker/learning-engine.md`
- `tasks/W-026/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [x] 2. Types, Store, MemStore, Engine skeleton, events.
- [x] 3. Detectors: gap, repeated_verifier (+ skill zip), pattern, failure_pattern, human.
- [x] 4. Decide and promotion/demotion.
- [x] 5. Tests per AC, fixtures.
- [x] 6. Docs page.
- [x] 7. Verify: AC commands, `make check` gates, self-review.
- [x] 8. RESULT.json, PR.

## Decisions
- Narrow interfaces for what no port covers yet (`Registry` for experimental install and maturity, `Catalog` for skills that prove a kind, `Strategies` for config revisions, `TemplatePatcher` for the skills/ patch PR); each has a fake in the tests. Models, Memory, ConfigReader, Skills, ObjectStore and Notifier are the `pkg/lib/ports` ports.
- `qa_strategy_proposals` has no signature column; the dedupe signature lives inside the `draft` JSON.
- Bugbot 1 (attempt 1): `Decide` checkpoints each approval effect in `draft.applied` (same JSONB, no migration), writes the MEMORY audit entry before saving the decided status, and skips completed steps on repeat. Bugbot 2: `applyChange` disables a demoted skill before setting its maturity.

## Verification
- `go test -count=1 ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn`: ok (strategies has no Learn tests: "no tests to run").
- `-run AC1` ... `-run AC4`: ok. `go test -race -cover ./pkg/lib/learn/...`: ok, 89.5 % of statements (after the Bugbot fixes; three new tests fail on the old order).
- `go test -count=1 ./pkg/... ./cmd/... ./ci/...`: ok. `golangci-lint run ./pkg/lib/learn/...`: clean. `make fmt-check vet forbidden`: ok. `go run ./cmd/docs-check`: ok.
- `gitleaks detect --log-opts=origin/main..HEAD`: no leaks. `git diff origin/main -- go.mod go.sum`: empty.
- `make check` as a whole was not run: the pnpm half (`turbo lint typecheck test`) is outside this ticket, which touches no TypeScript.

## Review
Self-review of the full diff: everything is inside the lock units (`pkg/lib/learn`, `tasks/W-026`, `docs/technical/worker/learning-engine.md`); no proposal changes a project until `Decide` approves it; drafts are validated against `schemas/skill.json` and `schemas/strategy.json` before they are stored; evidence is redacted and clipped; observations are idempotent so replayed hooks never double count; a failed model call or approval effect leaves nothing half-stored; no dead code.

## Blockers
None. Registry, catalog, strategy revisions and template patch pull requests have no port yet; `learn` declares narrow interfaces and the tests use fakes (see Decisions and RESULT.json assumptions).
