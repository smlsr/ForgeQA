---
ticket: W-019
prompt: Implement W-019
branch: warp/W-019-FQA-300
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T16:20
---
# W-019 — S09 execute and capture: skill runners, evidence rules, probes, retries, budget

## Goal
`pkg/lib/stages/s09execute` is the real S09 stage. It groups the plan's cases (and a regression selection) by skill and environment, probes the environment before and after each suite, runs the skill's command in a sandbox with per-runner parameters, keeps the evidence the skill's `evidenceRules` name, turns junit into per-case `TestResult`s, re-runs failing tests in isolation, measures coverage of changed lines, stops on budget and never lets a result count as proof without its evidence. `pkg/lib/runners` holds what is pure: the runner table (argv, isolation, evidence globs), junit and `go test -json` parsing, coverage and diff parsing.

## Acceptance criteria → tests
| AC | Test names | Command | Status |
|---|---|---|---|
| AC-1 | `TestS09Execute_AC1_hos77PlanRunsBothSuitesWithEvidence`, `TestS09Execute_AC1_runnerCommandAndEnvironment`, `TestS09Execute_AC1_s10ReadsTheStageOutput`, `TestS09Integration_AC1_*` (tag integration) | `go test ./pkg/lib/stages/s09execute/... -run AC1` | pass |
| AC-2 | `TestS09Execute_AC2_missingRequiredJUnitIsEvidenceMissing`, `..._aPassingTestWithoutItsOtherRequiredEvidenceIsNotProof`, `..._aBrokenBuildIsNeverAGreenRun` | `go test ./pkg/lib/stages/s09execute/... -run AC2` | pass |
| AC-3 | `TestS09Execute_AC3_flakyTestPassesOnRetryAndIsMarkedRetried`, `..._aTestThatKeepsFailingStopsAtTheRetryLimit`, `TestS09Integration_AC3_*` | `go test ./pkg/lib/stages/s09execute/... -run AC3` | pass |
| AC-4 | `TestS09Execute_AC4_unhealthyEnvironmentIsAnErrorNotAFailure`, `..._commandHealthcheckFailureAlsoSkipsTheRun`, `..._failedSeedIsAnEnvironmentError` | `go test ./pkg/lib/stages/s09execute/... -run AC4` | pass |
| AC-5 | `TestS09Execute_AC5_perfCaseOnAnEnvironmentThatForbidsLoadIsSkippedWithARisk`, `..._perfCaseRunsWhenTheEnvironmentAllowsLoad` | `go test ./pkg/lib/stages/s09execute/... -run AC5` | pass |
| AC-6 | `TestS09Execute_AC6_budgetStopSkipsTheRemainingSuites`, `..._noBudgetLimitRunsEverything` | `go test ./pkg/lib/stages/s09execute/... -run AC6` | pass |
| AC-7 | every test above plus the runner table, mapping, grouping, regression, secret and concurrency tests, and `pkg/lib/runners` unit tests | `go test -tags integration ./pkg/lib/stages/s09execute/... ./pkg/lib/runners/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/runners/` — runner table, command split, junit, `go test -json`, coverage, diff, evidence matching, report counters.
- `pkg/lib/stages/s09execute/` — `Stage`, matrix, suite execution, probes, mapping, retries, measurements.
- `docs/technical/worker/s09-execute-capture.md`, `tasks/W-019/`.

## Steps
- [x] 1. Read ticket, PIPELINE.md, SKILLS.md, stage-S09 schema, ports, W-020 (consumer of S09)
- [x] 2. `pkg/lib/runners`: table for every runner, parsers, tests
- [x] 3. Matrix, suite execution, probes, evidence enforcement, junit mapping
- [x] 4. Retries in isolation, measurements, budget, concurrency, ledger, bundle
- [x] 5. AC tests with a scripted sandbox, S09 → S10 contract test
- [x] 6. Integration test with the host sandbox on `fixtures/qa/go-service`
- [x] 7. Technical page, `make check`, RESULT.json, push

## Decisions
- The S09 schema has no place for a suite reason, a classification hint, `retried` or `budgetStopped`. The stage output is `Result`, a superset of `common.ExecutionResult` (schemas allow extra properties; S10 decodes the schema type and ignores the rest). `Suite` adds `reason`, `classificationHint`, `environment`, `caseIds`; `Test` adds `retried`; `Result` adds `budgetStopped` and `risks`. `pkg/common` is outside the lock units.
- `evidence_missing` demotes: a suite that lacks any required evidence is `error` and every test that said `pass` is rewritten to `error`; no TestResult is `pass` without its evidence. For a test-producing runner (`gotest`, `vitest`, `jest`, `pytest`, `junit`, `playwright`, `schemathesis`, `spectral`, `pact`) junit is required even when the manifest forgets it.
- `go test -json` has no junit file, so the stage turns its stdout into `junit.xml` (`runners.GoTestJSON` + `MarshalJUnit`). A package that fails without a failing test (compile error) becomes one `error` test, never a green empty run. The same converter reads the isolated re-runs.
- A runner that does not report tests (zap, k6, axe, observability, custom, cli) gets one `TestResult` per case from how the command ended, with the suite's evidence keys.
- The health check is an HTTP GET when it starts with `http(s)://` (probed by the worker before a sandbox is started, so a 503 starts nothing) and a command otherwise (run in the session). The after-probe runs only when the before-probe passed.
- Secrets reach the sandbox as files below `.qa/secrets/<name>`; the only environment variable is `QA_CRED_DIR`. The real sandbox refuses environment names that look like secrets, which also rules out `QA_SECRET_*_FILE`.
- Coverage of changed lines is measured only when `Options.Diff` supplies the S03 diff and a coverage artifact parses (Go profile, lcov or Cobertura). Changed lines that are not instrumented are ignored; a diff with no instrumented line measures nothing (no gate), not 100 percent. The number is written as a `measurements` artifact in the shape S10's `verdict.Measurements` reads (`coverageChangedPct`, plus `zapHigh` and `a11ySerious` from the ZAP and axe reports).
- Ledger rows are `kind=skill_run`, `stage=S09`, with `wall_ms`; `Options.CostMicrosPerSecond` prices them (default 0, the sandbox ledgers its own spend). The budget is checked before each suite starts; the first exhausted check skips all remaining suites with reason `budget` and sets `budgetStopped`.
- Registration of the stage in `cmd/qa-worker` is not done here (outside the lock units); see Blockers.

## Verification
- `go test -tags integration -race -count=1 ./pkg/lib/runners/... ./pkg/lib/stages/s09execute/...`: ok, 82 passing tests and subtests, 0 failures. The integration tests run a real `go test` on a copy of `fixtures/qa/go-service` in the host sandbox (junit, coverage, the fixture's flaky test passing on retry).
- `go test ./pkg/... ./cmd/... ./ci/... -count=1`: ok (includes the forbidden-token gate tests).
- `make fmt-check vet forbidden`: clean. `golangci-lint run` on both packages (also with `-tags integration`): clean. `go run ./cmd/docs-check`: ok. `gitleaks git --log-opts=origin/main..HEAD`: no leaks.
- `make check` was not run in full: its frontend gate needs the pnpm workspace and this ticket touches no TypeScript.

## Review
- Inside lock units: pkg/lib/runners, pkg/lib/stages/s09execute, tasks/W-019, docs/technical/worker/s09-execute-capture.md. No shared append-only file touched.

## Blockers
- Registering `s09execute.New(...)` in `cmd/qa-worker/wire.go` needs the composition root to supply `Environments`, `Workspace` and `Diff` from the store, the run and S03; those sources are not on `main` as functions this ticket may call. Wire it in the ticket that owns the worker wiring.
