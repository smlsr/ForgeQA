---
ticket: W-020
prompt: Implement W-020
branch: warp/W-020-FQA-305
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:20
---
# W-020 — S10 analyze: classification, per-AC verdict, gates, pass diff, analyst notes

## Goal
`pkg/lib/stages/s10analyze` is the real S10 stage: it classifies every failed or flipped test (deterministic rules first, `qa-analyst` only for the rest), and `pkg/lib/verdict` turns the classified results into the `Verdict` (per-AC status, gates, overall, accepted risks, pass diff, validated notes) and persists it (`qa_verdicts`, `qa_run_cases.status`, bundle `10-verdict.json`).

## Acceptance criteria → tests
| AC | Test names | Command | Status |
|---|---|---|---|
| AC-1 | `TestS10Analyze_AC1_twentyFailureFixturesMatchGolden`, `TestS10Analyze_AC1_deterministicRulesNeverCallTheModel` | `go test ./pkg/lib/stages/s10analyze/... -run AC1` | pass |
| AC-2 | `TestVerdict_AC2_flakyOnlyFailureIsRiskAndProductIsFail` (+ stage-level `TestS10Analyze_AC2_*`) | `go test ./pkg/lib/verdict/... -run AC2` | pass |
| AC-3 | `TestVerdict_AC3_coverageGateBlocksEvenWhenEveryAcPasses` | `go test ./pkg/lib/verdict/... -run AC3` | pass |
| AC-4 | `TestVerdict_AC4_passDiffNewlyFailingAndPassing` | `go test ./pkg/lib/verdict/... -run AC4` | pass |
| AC-5 | `TestVerdict_AC5_acceptedRiskStaysRiskButOverallIsAccepted` | `go test ./pkg/lib/verdict/... -run AC5` | pass |
| AC-6 | `TestVerdict_AC6_noExecutedTestsIsRisk` | `go test ./pkg/lib/verdict/... -run AC6` | pass |
| AC-7 | all of the above plus every gate, note validation, schema persistence | `go test ./pkg/lib/verdict/... ./pkg/lib/stages/s10analyze/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/verdict/` — `Compute` (per-AC, gates, overall, accepted risks, diff, notes), `Store` (`MemStore`, `GormStore`).
- `pkg/lib/stages/s10analyze/` — `Stage`, `Classifier`, `Analyst` (model-backed), measurements loader, fixtures.
- `skills/roles/qa/s10/` — `S10-analyze.md` prompt and its `embed.go`.
- `docs/technical/worker/s10-analyze.md`, `tasks/W-020/`.

## Steps
- [x] 1. Read ticket, PIPELINE.md, schemas, ports, W-001 stage contract
- [x] 2. `pkg/lib/verdict` compute + tests (AC-2..AC-6)
- [x] 3. `verdict.Store` mem + gorm, integration test
- [x] 4. Classifier rules, analyst, 20 fixtures (AC-1)
- [x] 5. Stage wiring, pipelinetest run, metrics
- [x] 6. Technical page
- [x] 7. `make check`, self-review, RESULT.json, PR

## Decisions
- The prompt lives at `skills/roles/qa/s10/S10-analyze.md` (not `skills/roles/qa/S10-analyze.md` as the ticket text says): the lock unit is `skills/roles/qa/s10`.
- Gate severity values are the schema's `fail|risk` (`common.GateSeverity`); the ticket's "block" is `fail`. Defaults: every gate `fail` except `mutationScore` (`risk`, as integrity treats it) and `apiBreaking` (from `thresholds.apiBreaking`). `Input.Severity` overrides per gate.
- A gate row exists only when its value was measured (the same rule as the voice gates). Measurements come from a normalized `measurements` JSON artifact the skills write; the stage merges one per suite.
- A test that failed and then passed on retry is a "flip": classified `flaky`, its AC is RISK, never PASS.
- A failed test with no classification is an error (fail closed); an analyst call that errors or answers invalidly classifies the test `infra` (RISK) with the reason, except budget and context errors, which propagate.
- The schema (`common.Verdict`) has no `perTest` or "still failing / cases added / removed"; the diff exposes them in Go (`verdict.Diff`) and writes `newlyFailing`, `newlyPassing`, `flakes`, `coverageDeltaPct`, `costDeltaUsdMicros` to the verdict.
- Per-AC analyst notes (≤ 60 words, must name an artifact) are appended to `perAc[].reasons` as `note: ...`; an invalid or missing analyst note is replaced by a deterministic one. `Verdict.notes` is a ≤ 60-word summary.
- A failed integrity check makes the overall at least RISK (the ticket's overall rules do not mention integrity; hiding it would be worse).
- Previous pass for the diff is read by `verdict.Store.Previous` (previous run's verdict and S09 output), because `RunContext` exposes no previous-pass stage rows other than the fallback of `Output`.
- Risk approvals come from an injected `ApprovedRisks` func: `ports.Approvals` has no list call. An approval counts when `kind=risk`, `state=approved` and `subject` is the AC id (or ends with `:<AC id>`).

## Verification
- `go test -race -count=1 ./pkg/lib/verdict/... ./pkg/lib/stages/...`: ok.
- `DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable go test -tags integration ./pkg/lib/verdict/...`: ok (qa_verdicts replace, qa_run_cases update and create, schema rejection, previous pass).
- `make fmt-check vet lint forbidden`: clean. `go run ./cmd/docs-check`: ok. gitleaks on the new trees: no leaks.
- `make check` was not run in full: the frontend gate needs the pnpm workspace, and this ticket touches no TypeScript.

## Review
- Inside lock units: pkg/lib/stages/s10analyze, pkg/lib/verdict, skills/roles/qa/s10, tasks/W-020, docs/technical/worker/s10-analyze.md. No shared append-only file touched.
- Fail closed: unclassified failure is an error, unreadable measurements fail the stage, analyst trouble is RISK, never PASS.
- Blocker: registering the stage in cmd/qa-worker is outside the locks (RESULT.json blockers).

### Fix 1 (Bugbot)

- `checkAnswer` matched the criterion id with `strings.Contains`, so `AC-1` was accepted inside `AC-10`. It now needs a whole-token citation (`citesID`); `TestS10Analyze_AC1_analystCitationNeedsTheWholeCriterionID` covers AC-10, AC-11, AC-1-2 and prefixed ids as rejected, and real citations as accepted. The test fails on the previous code (6 subtests) and passes now.
