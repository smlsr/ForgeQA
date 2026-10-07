---
ticket: W-020
prompt: IMPLEMENT W-020
branch: cursor/w-020-s10-analyze-c159
status: building
updated: 2026-10-07T01:50
---
# W-020 — S10 analyze: classification, per-AC verdict, gates, pass diff, analyst notes

## Goal
`pkg/lib/verdict` computes classification, per-AC status, gates, accepted risks, the pass diff and validates analyst notes, all without a model. `pkg/lib/stages/s10analyze` is the `pipeline.Stage` that feeds it from S06/S09, asks `qa-analyst` only for the failures the rules cannot place, and persists `qa_verdicts`, `qa_run_cases.status` and bundle `10-verdict.json`.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestClassify_AC1_twentyFailureFixtures` (verdict), `TestStage_AC1_*` (s10analyze, analyst for the ambiguous ones) | `go test ./pkg/lib/verdict/... ./pkg/lib/stages/s10analyze/...` | todo |
| AC-2 | `TestCompute_AC2_flakyIsRiskProductIsFail` | same | todo |
| AC-3 | `TestCompute_AC3_coverageGateBlocksEvenWhenEveryAcPasses` | same | todo |
| AC-4 | `TestDiff_AC4_newlyFailingAndNewlyPassing` | same | todo |
| AC-5 | `TestCompute_AC5_acceptedRiskIsRecordedAndNotHidden` | same | todo |
| AC-6 | `TestCompute_AC6_noExecutedTestsIsRisk` | same | todo |
| AC-7 | whole package set: rules, per-AC, every gate, accepted risks, diff, note validation, persistence | same | todo |

## Files (all inside the lock units)
- `pkg/lib/verdict/` — pure, model-free: `classify.go`, `compute.go`, `gates.go`, `diff.go`, `notes.go`, `types.go`.
- `pkg/lib/stages/s10analyze/` — `stage.go`, `analyst.go`, `store.go` (+ `store_gorm.go`, `store_mem.go`).
- `skills/roles/qa/s10/` — `S10-analyze.md` prompt + `embed.go`.
- `docs/technical/worker/s10-analyze.md`, `tasks/W-020/`.

## Steps
- [x] 1. Plan from ticket, PIPELINE.md S10, `pkg/common` Verdict types, fixtures/data/failures.
- [ ] 2. `verdict`: types, deterministic classifier, per-AC rules, gates, accepted risks, overall.
- [ ] 3. `verdict`: pass diff, note validation.
- [ ] 4. Prompt + embed.
- [ ] 5. `s10analyze`: analyst call, stage, persistence (memory + gorm), bundle, metrics.
- [ ] 6. Tests per AC (+ 20-fixture golden), pipelinetest end-to-end run.
- [ ] 7. Technical page.
- [ ] 8. Verify: AC command, race, golangci-lint, fmt-check, forbidden, docs-check.

## Decisions
- No beam, Jira key or lock list was handed to this Shuttle (`.warp/` absent in the clone), so Jira/beam bookkeeping is skipped. Locks are the ticket's `technicalDetails.services`.
- Branch is `cursor/w-020-s10-analyze-c159` (cloud-agent branch rule), from `main`.
- The ticket's prompt path `skills/roles/qa/S10-analyze.md` lives in the lock folder `skills/roles/qa/s10/` (same layout as `voice-scenario/`), embedded by `embed.go`.
- `common.GateSeverity` is `fail|risk`; the ticket's "block" is `fail`.
- `common.VerdictDeltas` has no still-failing or cases-added/removed fields and `pkg/common` is outside the lock. `verdict.Diff` carries them; `Diff.Deltas()` maps to the common type; the full diff is written to the bundle as `10-verdict-diff.json`. `10-verdict.json` stays exactly `verdict.json`.
- Thresholds, measurements (coverage, mutation, axe, spectral, oasdiff, ZAP, k6, voice, assertion density), ticket labels, previous-pass snapshot and approved risk approvals are not in any port: `s10analyze.Source`, `RiskSource` are package interfaces that the S09/S08/approvals tickets supply (same approach as W-012).
- A gate is evaluated only when its measurement exists. Missing evidence is handled per AC (skill `evidenceRules`).
- Default severities: coverageChangedPct, a11ySerious, spectralErrors, zapHigh, securityHigh, k6 and voice gates `fail`; mutationScore and assertionDensity `risk` (PIPELINE: mutation below threshold is RISK); apiBreaking follows `thresholds.apiBreaking`. `Input.Severity` overrides per gate.
- A failed integrity check makes the overall RISK (PIPELINE "RISK/FAIL"; revert already happened).
- Analyst unavailable or invalid for an ambiguous failure: class `product` with reason `analyst_unavailable` (a red test is never silently downgraded). A `test_defect` answer that does not cite the AC id and the assertion is rejected the same way.
- Notes: the single `Verdict.Notes` string holds one line per AC; an analyst note that fails validation is replaced by a deterministic note that always cites an artifact.

## Blockers
- Not registered in `cmd/qa-worker/wire.go` (outside the lock units; the stage needs `Source`, `Store`, `RiskSource` implementations owned by S08/S09/approvals tickets).

## Verification
<!-- filled at the end -->

## Review
<!-- filled before the PR -->
