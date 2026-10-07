---
title: S10 analyze, classification and verdict
ticket: W-020
audience: technical
related: [W-001, W-018, V-006, P-003]
updated: 2026-10-07
---
# S10 analyze: classification and verdict

Stage S10 turns what S09 executed into the run's `Verdict`. A red test is not automatically a product bug and a green suite is not automatically proof, so S10 first says why every failure happened, then judges each acceptance criterion, then applies the quality gates. The code is two packages:

- `pkg/lib/stages/s10analyze` is the stage. It gathers the inputs, classifies failures (`Classifier`, `ModelAnalyst`), loads gate measurements and writes the results.
- `pkg/lib/verdict` is the pure part: `Compute` builds the verdict from classified results, `Store` persists it. It never calls a model.

## How it works

```mermaid
flowchart TD
  S06[S06 plan: cases, RTM, clarification] --> G
  S08[S08 authoring: integrity, cost] --> G
  S09[S09 execution: suites, tests, probes, artifacts] --> G
  T[ticket: ACs, labels] --> G
  G[gather] --> C{failed or flipped test?}
  C -->|rule matches| D[deterministic class: environment, flaky, infra]
  C -->|no rule| A[qa-analyst: product or test_defect]
  D --> V[verdict.Compute]
  A --> V
  M[measurements artifacts] --> V
  P[previous pass] --> V
  R[approved risks] --> V
  V --> S[(qa_verdicts, qa_run_cases)]
  V --> B[bundle 10-verdict.json]
  V --> O[S10 output = Verdict]
```

### Classification

A test needs a class when it failed (`fail`, `error`) or flipped (passed after a failed attempt). `Classifier.Classify` applies these rules in this order and stops at the first match; none of them calls a model.

| Order | Class | Rule |
|---|---|---|
| 1 | `environment` | An environment probe (of the case's environment, or any when the case names none) failed. |
| 2 | `environment` | An attempt error says connection refused, `ECONNREFUSED`, no such host, `ENOTFOUND`, or a missing seed. |
| 3 | `environment` | An attempt error is a timeout and names the host of an environment base URL. |
| 4 | `flaky` | The test passed on retry. |
| 5 | `flaky` | `flakeScore` is above `thresholds.flakeScoreRisk` (0.2) and the failure signature is not deterministic (two different signatures across attempts and known history). |
| 6 | `infra` | The error says out of memory, exit 137, sandbox crash, a runner or executable that is missing, a killed process or a full disk. |
| 7 | `product` or `test_defect` | The `qa-analyst` decides. |

A signature is the first line of the failure with numbers, hex and ids blanked, so two failures of one cause compare equal.

The analyst (`ModelAnalyst`) uses the logical model `qa-analyst` and the prompt `skills/roles/qa/s10/S10-analyze.md`. It receives the test, the criteria it proves, every attempt's failure message (truncated, already redacted) and the labels of the run's artifacts. It must answer `class` (`product` or `test_defect`), `reasoning` that names an AC id of the test as a whole token (`AC-1` is not found inside `AC-10`, `AC-1-2` or `XAC-1`; punctuation, whitespace and `'s` around it are fine), the failing `assertion` and an optional `note`. An answer that breaks any of that is `ErrInvalidAnswer`.

Analyst problems never produce a PASS or an invented FAIL. An error or an invalid answer classifies the test `infra` with the reason, which makes the AC RISK. A budget stop or a cancelled context is returned as an error and ends the stage.

### Per-AC status

An AC maps to its cases through the plan's `acIds` and the RTM, and a case maps to tests through `TestResult.caseId`.

| Status | When |
|---|---|
| `pass` | Every mapped case ran, no test flipped (failed and then passed on retry), and every evidence kind the skill's `evidenceRules.required` names exists in the suite. |
| `fail` | A mapped test failed and was classified `product`. A product failure beats any risk on the same AC. |
| `risk` | Anything else: a failure classified `environment`, `flaky`, `infra` or `test_defect` (a test defect is never a pass), a test that flipped, missing required evidence, a skipped test, a mapped case with no test, or no executed test at all (`no_executed_tests`). |
| `na` | The AC carries the tag `proposed` or `declined`. |

### Gates

`verdict.Gates` has a row per measured value: `coverageChangedPct`, `mutationScore`, `assertionDensity` (lines per assertion, worst case), `a11ySerious`, `spectralErrors`, `apiBreaking`, `zapHigh`, `securityHigh`, `k6.<name>` and `voice.werMax`, `voice.judgeMin`. Each row is `{name, value, threshold, passed, severity}`. Severity is `fail` except `mutationScore` (`risk`, as in the integrity check) and `apiBreaking` (from `thresholds.apiBreaking`: `block` is `fail`, `risk` is `risk`). `apiBreaking` passes when the ticket carries the label `api:breaking-approved`. `Options.Severity` overrides a gate by name. A value that was not measured makes no row.

Skills write the numbers into an artifact of kind `measurements` (JSON, same field names as `verdict.Measurements`, all optional, unknown fields rejected). When several suites write one, the stage merges them: the lowest coverage, mutation score and judge score, the highest assertion density and word error rate, the sum of counts. A file that cannot be read or parsed fails the stage: a gate skipped because its input was broken would pass a run that must not pass.

### Overall

- `fail` when any AC is `fail` or a gate with severity `fail` failed.
- `risk` when any AC is `risk` and not accepted, a gate with severity `risk` failed, any integrity check from S08 failed, a test failed or flipped without proving any AC, a suite was skipped (budget stop), the run budget is spent, or S06 recorded an assumed clarification.
- `pass` otherwise.

An approved approval of kind `risk` whose subject is the AC id (or ends with `:<AC id>`) puts the AC into `acceptedRisks[]` with the approver and the reason. The AC stays `risk` in `perAc`, so the render shows it. Accepting does not hide other risks, and it never turns a `fail` into anything else.

### Pass diff

With a previous pass, `deltas` holds `newlyFailing`, `newlyPassing` (matched by test id), `flakes`, `coverageDeltaPct` (change of the `coverageChangedPct` gate) and `costDeltaUsdMicros`. `verdict.Diff` also lists tests that are still failing and the cases added and removed; the schema does not carry them, so they go to the log and to renderers that ask for them.

### Notes

Each AC gets one note appended to its `reasons` as `note: <text>`. The text is the analyst's note of a failing test when it passes `verdict.ValidateNote` (at most 60 words and it names an artifact of the run, by base name or key); otherwise a deterministic note that cites the first artifact. `Verdict.notes` is a summary of at most 60 words. A rejected analyst note is counted in `Result.NoteIssues` and logged as a number, never as text.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Stage | `s10analyze.New(Options) (*Stage, error)` | Implements `pipeline.Stage`; register it for `S10`. `Options.Store` is required. |
| Options | `Analyst`, `Thresholds`, `ApprovedRisks`, `Environments`, `FlakeHistory`, `Severity` | All optional. `ports.Approvals` has no list call, so the composition root supplies `ApprovedRisks`. Without `Thresholds` the defaults of `thresholds.yaml` apply. |
| Go | `s10analyze.Classifier{Thresholds, Analyst}` | `Deterministic(facts)` and `Classify(ctx, runID, facts)`. |
| Go | `verdict.Compute(Input) (Result, error)` | Pure. Fails when a failed or flipped test has no valid class. |
| Go | `verdict.Store` | `Save` writes `qa_verdicts` (one row per run, replaced on a rerun) and the `status` of `qa_run_cases`; `Previous` reads the earlier pass. `NewMemStore`, `NewGormStore`. |
| Output | S10 row | `common.Verdict`, validated against `schemas/stage-S10.json`; the same document is stored in `qa_verdicts.payload` (`schemas/verdict.json`) and written as `10-verdict.json` to the bundle. |

`qa_run_cases` rows are per criterion and skill. `Save` updates the row of `(run, ac, skill)` and creates it when S06 or S08 did not. Only `status` is written.

## Data

No migration. Tables written: `qa_verdicts` (`overall`, `payload`), `qa_run_cases` (`status`). Tables read: `qa_runs` and `qa_stage_results` (the previous pass's S09 output, for test ids). Every call runs inside `db.WithSystem` for the run's project.

## Configuration

| Key | Default | Used for |
|---|---|---|
| `thresholds.coverageChangedPct` | 80 | gate |
| `thresholds.mutationScore` | 60 | gate |
| `thresholds.assertionDensityLines` | 12 | gate |
| `thresholds.a11ySerious`, `spectralErrors`, `zapHigh`, `securityHigh` | 0 | gates |
| `thresholds.apiBreaking` | `block` | gate severity |
| `thresholds.voice.werMax`, `voice.judgeMin` | 0.15, 4 | gates |
| `thresholds.flakeScoreRisk` | 0.2 | flaky rule 5 |
| `thresholds.retries` | 2 | read by S09, not by S10 |

The keys exist in `CONFIG-KEYS.md`; this ticket adds none.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Analyst unavailable or answers badly | The test is classified `infra`, its AC is RISK | Reason `the analyst could not decide: ...` in the AC's reasons |
| Run budget exhausted during classification | The stage returns the error; the runner records the run as budget-stopped | `forgeqa_budget_stops_total` |
| A failed or flipped test reaches `Compute` without a class | `Compute` errors, the stage fails | The stage row has status `fail` |
| Measurements artifact unreadable, over 1 MiB or with unknown fields | The stage fails, no verdict is stored | `s10analyze: parse measurements <key>: ...` |
| S06 output missing | The stage fails | `no ok output for S06` |
| S09 output missing or skipped | Every AC is RISK `no_executed_tests` | The verdict shows it |
| Verdict violates `schemas/verdict.json` | `Store.Save` rejects it | `qa_verdicts.payload` hook error |

## Observability

Metrics: `forgeqa_classification_total{class}` counts the classified tests of each verdict, `forgeqa_integrity_failures_total{check}` counts failed integrity checks carried into the verdict. The stage logs one line per run with `overall`, the AC and gate counts, the classification counts and the number of rejected notes. It never logs prompts, completions, failure messages or artifact bytes. Analyst spend is the S10 stage cost; `Verdict.costUsdMicros` is S08 plus S09 plus S10.

## Run and test locally

```bash
go test ./pkg/lib/verdict/... ./pkg/lib/stages/s10analyze/...
go test -tags integration ./pkg/lib/verdict/...   # needs the compose Postgres (make schema)
```

The 20 failure logs are `pkg/lib/stages/s10analyze/testdata/failures/*.json` with the expected classes in `testdata/golden.json`; the model-free rules cover the 14 environment, flaky and infra ones and a scripted analyst answers the other 6.
