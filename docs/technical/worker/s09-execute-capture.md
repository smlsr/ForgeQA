---
title: S09 execute and capture
ticket: W-019
audience: technical
related: [W-001, W-020, P-017, V-005, W-029]
updated: 2026-10-07
---
# S09 execute and capture

Stage S09 runs every planned case with the runner of its skill, inside a sandbox, and keeps the evidence that proves the result. A green test is only proof when the files the skill's `evidenceRules` name exist next to it, so S09 treats missing evidence as an error and never as a pass. The code is two packages:

- `pkg/lib/stages/s09execute` is the stage: matrix, probes, sandbox, evidence, retries, measurements, budget, ledger and bundle.
- `pkg/lib/runners` is the pure part: the table that says how each runner in `SKILLS.md` is started, isolated and read back, and the parsers for junit, `go test -json`, coverage and unified diffs. It starts nothing and reads no file.

## How it works

```mermaid
flowchart TD
  S06[S06 plan: cases, environments] --> M
  R[regression selection] --> M
  M[matrix: group by skill and environment] --> D{decided at build time?}
  D -->|unknown skill or environment, missing capability| E1[suite error, hint environment]
  D -->|perf skill and allow_load false| S1[suite skipped load_not_allowed + RISK note]
  D -->|runnable| B{budget left?}
  B -->|no| S2[suite skipped budget, budgetStopped]
  B -->|yes| P1[before probe: GET or command]
  P1 -->|unhealthy| E2[suite error environment_unhealthy; no sandbox, no after probe]
  P1 -->|healthy| X[start sandbox at the run commit, write secret files, seed, run the skill command]
  X --> C[collect files; match evidence kinds; Evidence.Save]
  C --> Q{required evidence present?}
  Q -->|no| E3[suite error evidence_missing; passed tests demoted to error]
  Q -->|yes| J[junit to TestResult per plan case]
  J --> T[retry failing tests in isolation, up to thresholds.retries]
  T --> K[measurements: coverage of changed lines, ZAP high, axe serious]
  K --> P2[after probe]
  P2 --> L[ledger skill_run, suite result]
  L --> O[ExecutionResult + bundle 09-execution.json, artifacts.json]
```

### Matrix

`buildMatrix` takes the plan's cases plus the regression selection (`Options.Regression`, the plan pins of a regression run use the same path) and groups them by `skillKey` and environment in order of first appearance. A case with no skill, the `manual` skill or kind `manual` is not S09's; it stays in the manual queue. A group is decided before any sandbox starts when:

| Condition | Suite status | Reason | Hint |
|---|---|---|---|
| The skill is not in the project's catalog | `error` | `skill_not_found` | |
| The skill proves `perf` or runs `k6` and the environment has `allowLoad` false or does not exist | `skipped` | `load_not_allowed`, plus a `risks[]` note per AC of its cases | |
| The case names an environment the project does not have | `error` | `environment_unknown` | `environment` |
| The skill `requires.env` has a capability the environment lacks | `error` | `capability_missing: <names>` | `environment` |

The environment of a case is its own `environment`, else the plan's first, else the project's first.

### Probes, secrets and seed

The health check is an HTTP GET when it starts with `http://` or `https://` (2xx is healthy) and a command otherwise. A URL is probed by the worker before a sandbox is started, so an unhealthy environment starts nothing; a command runs inside the session. An unhealthy before-probe ends the suite as `error` with reason `environment_unhealthy` and hint `environment` (S10 reads it as an environment failure, not a product failure), runs no test and skips the after-probe. The after-probe runs once the tests and retries are done and is recorded in `envProbes`; it does not change the suite status. A failing `seedCommand` is `error` with reason `seed_failed` and hint `environment`.

Secret references of the environment and of the skill (`requires.secrets`) are resolved through `ports.SecretResolver` and written into the workspace as `.qa/secrets/<name>`; the only environment variable is `QA_CRED_DIR`. The real sandbox refuses environment names that look like secrets, so no value or file path is passed in an environment variable. A missing secret is `error` with reason `secret_missing` and hint `environment`; a value never appears in a reason, a log line or an artifact.

### Runners

`runners.For(runner)` returns the `Spec` of each runner. `Spec.Argv` takes the skill's `execution.command` (or the runner default), fills `{targets}`, `{baseUrl}` and `{outDir}`, and adds the flags that make the runner leave its evidence in `.qa/out` unless the command already sets them. `Spec.Env` adds `QA_BASE_URL`, `BASE_URL` and `QA_OUT_DIR`, and what the runner reads (`PLAYWRIGHT_JUNIT_OUTPUT_NAME`, `JEST_JUNIT_OUTPUT_FILE`).

| Runner | Default command | Evidence it leaves | Isolated re-run |
|---|---|---|---|
| `gotest` | `go test {targets}` + `-json -count=1 -coverprofile` | stdout becomes `junit.xml`; `coverage.out` | `-run ^Name$ <package>` |
| `vitest` | `npx vitest run` | `junit.xml`, `coverage/lcov.info` | `-t <name> <file>` |
| `jest` | `npx jest --ci` | `junit.xml`, `coverage/lcov.info` | `-t <name> <file>` |
| `pytest` | `python -m pytest` | `junit.xml`, `coverage.xml` | `-k <name> <file>` |
| `junit` | `mvn -B test` | `target/surefire-reports/*.xml` | `-Dtest=Class#method` |
| `playwright` | `npx playwright test` | `junit.xml`, video, trace, HAR under `pw/` | `--grep <name> <file>` |
| `schemathesis`, `spectral` | `schemathesis run`, `spectral lint` | `junit.xml` | not isolated |
| `oasdiff` | `oasdiff breaking` | stdout becomes `junit.xml` | not isolated |
| `pact`, `lostpixel`, `twoway`, `cli`, `http`, `custom` | the manifest's command | what the command writes to `QA_OUT_DIR` | not isolated |
| `k6` | `k6 run` | `k6-summary.json` | not isolated |
| `zap` | `zap-baseline.py -t <url>` | `zap.json`, `zap.html` | not isolated |
| `axe` | `npx axe` | `axe.json` | not isolated |
| `promptfoo` | `npx promptfoo eval` | `promptfoo.json` | not isolated |

A runner that reports tests (`gotest`, `vitest`, `jest`, `pytest`, `junit`, `playwright`, `schemathesis`, `spectral`, `pact`) must leave a junit file: `junit` is required for it even when the manifest forgets to list it. Any other runner gets one `TestResult` per case of the suite, with the status of how the command ended (exit code 0 is `pass`) and the suite's evidence keys.

### Evidence

After the command the stage collects `.qa/out/**` plus the runner's own globs. A file is evidence of a kind (`runners.Match`) when its base name or a parent directory is the kind (`observations.json`, `video/run.webm`), its extension is the kind's (`.webm`, `.vtt`, `.har`), or the runner lists it (`report` for the k6 summary). Every file of a wanted kind (the skill's required and optional kinds, plus `junit` and `coverage`) is saved with `Evidence.Save` as `{skillKey}/{environment}/{file}` and becomes an `ArtifactRef` of the suite. `logs` also keeps the redacted standard output.

A required kind with no non-empty file, or a junit that cannot be parsed, makes the suite `error` with reason `evidence_missing: <kinds>`. Every test of that suite that said `pass` is rewritten to `error` (with the missing kinds as the attempt's error), so no `TestResult` is `passed` without its evidence. The evidence that did exist is still stored. A package of `go test` that fails to build becomes one `error` test (`[package failed]`) with the compiler output, never an empty green run.

### Tests and mapping

Each junit test becomes a `TestResult`. `caseId` comes from, in order: a junit property `caseId` or `case`; a plan case id in the name as a whole token; an AC id in the name (`AC-1`, `AC1`, `AC_1`, `ac-1`, Go's `TestX_AC1_y`; `AC-1` is never found in `AC-10`) or the property `ac`, spread over the cases of that AC; a case `target` contained in the name. A test that matches nothing keeps an empty `caseId`.

### Retries

A test that failed (not one that errored) is re-run alone up to `thresholds.retries` times (2 when no thresholds are injected). Attempt 1 is the original result; each re-run appends an attempt. The test's final status is the last attempt; when it passed after a failed attempt `retried` is true and S10 classifies the flip as `flaky`. A runner that cannot isolate a test (see the table) is not retried. A suite whose command exited non-zero with no failed test is `error` with reason `runner_exit_nonzero`; with a failed test that later passed, the non-zero exit is explained and the suite is `pass`.

### Measurements

When `Options.Diff` supplies the run's diff and a coverage artifact parses (Go profile, lcov or Cobertura), the stage writes a `measurements` artifact `{coverageChangedPct}`: the share of changed lines that are instrumented and ran. Changed lines that are not code are ignored, and a diff with no instrumented line measures nothing rather than 100 percent. The ZAP report adds `zapHigh` and the axe report `a11ySerious`. The file has the shape S10 reads (`verdict.Measurements`); an unreadable ZAP or axe report is `error` with reason `measurements_invalid`.

### Budget, concurrency and cost

Before each suite that can run, the stage calls `ports.Budget.Check`. At the first `ErrBudgetExceeded` every remaining suite is `skipped` with reason `budget` and the output has `budgetStopped: true`; the stage is still `ok`, and S10 turns the ACs of those suites into RISK. Suites run one at a time unless `Options.Concurrency` allows more; a skill's `execution.parallelism` caps its own suites. Results keep matrix order. Each suite appends one ledger row `kind=skill_run`, `stage=S09`, with `wall_ms` and a cost of `Options.CostMicrosPerSecond` per second (0 by default; the sandbox ledgers its own spend).

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Stage | `s09execute.New(Options) *Stage` | Implements `pipeline.Stage` for `S09`. Needs the sandbox, evidence and skills ports. |
| Options | `Environments`, `Thresholds`, `Workspace`, `Diff`, `Regression`, `HTTP`, `Concurrency`, `CostMicrosPerSecond`, `SandboxEnv` | All optional. The composition root supplies the first four from the project store, the run and S03. |
| Output | `s09execute.Result` | The schema `common.ExecutionResult` (`schemas/stage-S09.json`) plus `suites[].reason`, `classificationHint`, `environment`, `caseIds`, `tests[].retried`, `budgetStopped` and `risks[]`. S10 decodes the schema type and ignores the rest. |
| Bundle | `09-execution.json`, `artifacts.json` | The result and an index of every artifact with its sha256 and size. |
| Go | `runners.For`, `Spec.Argv`, `Spec.Env`, `Spec.Isolated`, `ParseJUnit`, `GoTestJSON`, `ParseCoverage`, `ParseChangedLines`, `CoverageOfChanged`, `Match` | Pure helpers; each is unit-tested. |

## Data

No migration. S09 writes evidence objects through `ports.Evidence` (keys `qa/{tenant}/{project}/{ticket}/pass{N}/{skill}/{environment}/{file}`), ledger rows, and the two bundle files.

## Configuration

| Key | Default | Used for |
|---|---|---|
| `thresholds.retries` | 2 | isolated re-runs of a failing test |
| `environments[].healthcheck`, `seedCommand`, `capabilities`, `secretRefs`, `allowLoad` | none | probes, seed, capability check, secrets, the load gate |
| skill `execution.image`, `command`, `timeoutMinutes`, `parallelism` | none | sandbox image, command, per-command timeout and sandbox lifetime, suite concurrency |
| skill `evidenceRules.required`, `optional` | none | which files are kept and which must exist |
| run budget (`budget.perRunUsd`) | 25 | the budget stop, through `ports.Budget` |

This ticket adds no configuration key.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Required evidence missing or junit unreadable | Suite `error` `evidence_missing`; passed tests become `error` | The suite reason and the attempt errors |
| Environment unhealthy before the suite | Suite `error`, hint `environment`, nothing runs, no after-probe | A failed `before` probe with the status code |
| Sandbox cannot start | Suite `error` `sandbox_failed`, hint `infra` | The reason |
| The command cannot run (policy denial, engine error) | Suite `error` `runner_failed`, hint `infra` | The reason, redacted and cut to 200 characters |
| Load case on an environment that forbids load | Suite `skipped` `load_not_allowed` and a RISK note per AC | `risks[]` |
| Budget exhausted | Remaining suites `skipped` `budget`, `budgetStopped` | `forgeqa_budget_stops_total` |
| Evidence store, ledger or budget port fails, or the context is cancelled | The stage fails and the runner records it | The stage row |

## Observability

Metrics: `forgeqa_skill_executions_total{skill_key,status}`, `forgeqa_skill_duration_ms{skill_key}`, `forgeqa_evidence_bytes_total{kind}` and `forgeqa_budget_stops_total{project_id}`. The stage logs one line per run (suite, probe and risk counts, `budget_stopped`) and a warning when required evidence is missing. It never logs standard output, artifact bytes or secret values; failure messages in attempts pass through the redactor.

## Run and test locally

```bash
go test ./pkg/lib/runners/... ./pkg/lib/stages/s09execute/...
go test -tags integration ./pkg/lib/stages/s09execute/...
```

The unit tests drive the stage through the pipeline harness with a scripted sandbox. The integration tests run the same stage against `fixtures/qa/go-service` in the host sandbox: a real clone, a real `go test`, the fixture's flaky test (`FIXTURE_FLAKY=1`) and a real junit and coverage profile. They need `git` and the fixture's modules in the Go module cache. The skill image `ghcr.io/forge-qa/skill-go:1` is not published yet, so the docker sandbox is not part of these tests; the stage only uses `ports.Sandbox`, so it runs there unchanged.
