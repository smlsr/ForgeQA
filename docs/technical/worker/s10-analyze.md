---
title: S10 analyze and verdict
ticket: W-020
audience: technical
related: [W-001, W-018, P-018]
updated: 2026-10-07
---
# S10 analyze and verdict

Stage S10 turns the raw results of S09 into the verdict of the run. A red test is not automatically a product bug and a green suite is not automatically proof, so S10 classifies every failure, gives every acceptance criterion (AC) a status that needs evidence, applies the quality gates, applies the risks a person accepted, and diffs the pass against the previous one.

The work is split in two packages. `pkg/lib/verdict` is pure and has no model, no clock and no I/O: equal inputs give an identical `common.Verdict`. `pkg/lib/stages/s10analyze` is the `pipeline.Stage` that gathers the inputs, asks `qa-analyst` for the failures the rules cannot place, and persists the result.

## How it works

```mermaid
flowchart TD
  S06[S06 plan: cases, RTM] --> stage
  S08[S08 integrity report] --> stage
  S09[S09 suites, tests, env probes] --> stage
  src[Source: thresholds, measurements, labels, approved risks, previous pass] --> stage
  stage[s10analyze.Stage] --> rules["verdict.Classify: infra, environment, flaky (no model)"]
  rules -->|placed| compute
  rules -->|not placed| analyst["Analyst: one qa-analyst call, product or test_defect"]
  analyst --> compute["verdict.Compute: per AC, gates, accepted risks, overall, diff, notes"]
  compute --> db[("qa_verdicts, qa_run_cases.status")]
  compute --> bundle["bundle 10-verdict.json, 10-verdict-diff.json"]
  compute --> metrics["forgeqa_classification_total, forgeqa_integrity_failures_total"]
```

### 1. Classification

A test needs a class when it failed, errored, or passed only after an earlier attempt failed (`verdict.Problem`). The rules run in this order and the first match wins; none calls a model.

| Class | Rule (name in the reason) |
|---|---|
| `infra` | exit code 137 or OOMKilled, sandbox tool crash, runner missing, image pull failure, suite produced no junit |
| `environment` | a failed environment probe, connection refused, DNS failure, `i/o timeout`, timeout to an env URL, missing capability, suite skipped by probe, missing seed (`seed command not run`, empty table) |
| `flaky` | a later attempt passed, `retry N … pass`, passed in isolation, or flake score above `thresholds.flakeScoreRisk` with a non-deterministic signature (disagreeing attempts or an executor marker). A marker with no score also counts |

Everything else is `product` or `test_defect`, and only `qa-analyst` decides between them. `Analyst` sends all such failures in one call (prompt `skills/roles/qa/s10/S10-analyze.md`, logs redacted and cut to 4000 bytes) and validates the reply:

- A `test_defect` is accepted only when the reasoning cites the AC id of the failing case and the reply quotes the assertion. Otherwise it becomes `product`, source `fallback`.
- A class the rules own (`flaky`, `environment`, `infra`), a missing entry or an unknown class also becomes `product`.
- When the call fails (error, budget, invalid JSON), every ambiguous failure is `product` with reason `analyst_unavailable`. A red test is never downgraded on a guess. A budget error also marks the run as budget-stopped, so the overall can never be PASS.

### 2. Per-AC status

An AC maps to cases through the plan cases and the RTM, and a case maps to tests by `caseId`.

| Status | When |
|---|---|
| `fail` | any mapped test is a `product` failure |
| `risk` | no test of the AC executed (reason `no_executed_tests`), or only `environment`, `flaky`, `infra` or `test_defect` problems, a skipped test, a mapped case that never ran, or missing evidence (`missing_evidence:<skill>:<kind>` against the skill's `evidenceRules.required`) |
| `pass` | every mapped case ran, all tests passed on the first attempt, and the required evidence kinds exist in the suite artifacts |

`test_defect` is always RISK, never PASS. A problem test that maps to no AC (for example a regression test) still moves the overall: product is FAIL, anything else RISK.

### 3. Gates

A gate is evaluated only when its measurement exists. Each gate is `{name, value, threshold, passed, severity}` with `severity` `fail` (the ticket's "block") or `risk`.

| Gate | Passes when | Default severity |
|---|---|---|
| `coverageChangedPct` | value ≥ `thresholds.coverageChangedPct` | fail |
| `mutationScore` | value ≥ `thresholds.mutationScore` | risk |
| `assertionDensity` | lowest assertions per body line ≥ 1 / `thresholds.assertionDensityLines` | risk |
| `a11ySerious`, `spectralErrors`, `zapHigh`, `securityHigh` | count ≤ the threshold | fail |
| `apiBreaking` | no breaking change, or the label `api:breaking-approved` | `thresholds.apiBreaking` (`block` is fail) |
| `k6:<threshold>` | k6 reports the threshold passed | fail |
| `voiceWerMax`, `voiceJudgeMin` | WER ≤ `voice.werMax`, judge ≥ `voice.judgeMin` | fail |

`Facts.Severity` overrides a severity by gate name (thresholds merged with policy).

### 4. Overall

| Overall | Rule |
|---|---|
| `fail` | any AC is `fail`, a failed gate has severity `fail`, or an unmapped product failure exists |
| `risk` | no `fail`, and any AC is `risk` and not accepted, a `risk` gate failed, an integrity check failed, the run stopped at its budget, planning recorded assumptions, an unmapped non-product failure exists, or the ticket has no AC in scope |
| `pass` | otherwise |

### 5. Accepted risks

`Facts.AcceptedRisks` (approved approvals of kind `risk`) apply only to ACs whose status is `risk`. The AC stays `risk` in `perAc`, gets the reason `accepted_risk`, and is copied to `acceptedRisks[]` with reason and actor, so the render shows it. An accepted AC no longer lifts the overall to `risk`; the overall is `pass` only when nothing else is RISK. A `fail` AC cannot be accepted.

### 6. Pass diff

`verdict.Compare` compares the pass with the previous snapshot (final status per test, case ids, changed-line coverage, run cost): newly failing (passed before), newly passing (failed before), still failing, flakes, cases added and removed, coverage delta in points, cost delta in micros. `verdict.deltas` carries what `common.VerdictDeltas` can hold. The full diff, including still-failing and cases added or removed, is the bundle file `10-verdict-diff.json`.

### 7. Notes

`verdict.notes` holds one line per AC. An analyst note is kept only if it has 1 to 60 words and names an artifact of the AC (key, file name, file name without extension, or kind, each at least four characters, as a whole word). Otherwise it is replaced by a deterministic note that always cites the junit artifact, the first artifact, or `09-execution.json`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Stage | `s10analyze.Stage` (`New(Deps, Options)`) | Implements `pipeline.Stage` for S10. Output is `schemas/stage-S10.json`. Cost is the analyst call. |
| Port | `ports.Models` | Logical model `qa-analyst`. Any `Deps.Models`, else `rc.Adapters.Models`. |
| Port | `ports.BundleWriter` | Writes `10-verdict.json` and, after a first pass, `10-verdict-diff.json`. |
| Package interface | `s10analyze.Source` | `Facts` (thresholds, severity overrides, measurements, labels, evidence rules, flake scores, accepted risks, assumptions, budget stop, report keys, previous snapshot, run cost) and `FailureLog`. The S09, approvals and config tickets supply it. |
| Package interface | `s10analyze.Store` | `SaveVerdict`, `SetCaseStatuses`. `MemStore` and `GormStore` implement it. |
| Library | `verdict.Classify`, `Compute`, `Gates`, `Compare`, `ValidateNote` | Pure functions. |

## Data

- `qa_verdicts`: one row per run (`run_id` is unique), `overall` plus `payload` = `verdict.json`, validated against `schemas/verdict.json` by the model hook. A second S10 run replaces the row.
- `qa_run_cases.status`: set per AC from `perAc` for the rows that exist; no row is created.
- Bundle: `10-verdict.json` is byte-for-byte the verdict; `10-verdict-diff.json` exists only when there is a previous pass.
- No migration, no new config key, no new bus event.

## Configuration

Reads `thresholds.yaml` values (`coverageChangedPct`, `mutationScore`, `assertionDensityLines`, `a11ySerious`, `spectralErrors`, `apiBreaking`, `zapHigh`, `securityHigh`, `voice.werMax`, `voice.judgeMin`, `flakeScoreRisk`) through `Source`. See `docs/technical/contracts/CONFIG-KEYS.md`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| `Source.Facts` returns an error | The stage fails (`stage_error`); nothing is stored | Stage row `fail` with the redacted error |
| Analyst error, budget stop or invalid JSON | Ambiguous failures become `product`; a budget stop keeps the overall from being PASS | Log `analyst_unavailable` or `analyst_budget_exceeded` |
| Analyst claims `test_defect` without citing the AC and the assertion | Treated as `product` | `fallback` source in the classification |
| Analyst note too long, empty or without an artifact | Replaced by the deterministic note | Log `analyst_note_rejected` with the AC id |
| S06 or S09 output missing | Empty plan or execution; every AC is RISK `no_executed_tests` | Log warning, verdict `risk` |
| `FailureLog` fails | The attempt errors alone are classified | Log `failure_log_unavailable` |
| Store or bundle write fails | The stage returns the error and the runner records it as a failed stage | Stage row `fail` |

## Observability

Logs (zerolog, fields service, module, run_id, stage from the run logger): `verdict_computed` with overall and counts, `analyst_unavailable`, `analyst_budget_exceeded`, `analyst_note_rejected`, `failure_log_unavailable`. Prompts, completions, log bodies and artifact bytes are never logged. Logs sent to the model are redacted through `pkg/util/redact`.

Metrics: `forgeqa_classification_total{class}` (one per classified failure) and `forgeqa_integrity_failures_total{check}` (one per failed integrity check in the verdict). Dashboard `forge-qa / quality`; the integrity alert is the existing one.

## Run and test locally

```bash
go test ./pkg/lib/verdict/... ./pkg/lib/stages/s10analyze/...
go test -tags integration ./pkg/lib/stages/s10analyze/...   # needs make compose-up and make schema
```

The 20 golden failure logs are `fixtures/data/failures/<class>-NN-<slug>.log`; the class in the file name is the expected classification.
