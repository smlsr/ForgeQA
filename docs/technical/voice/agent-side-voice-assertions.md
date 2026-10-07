---
title: Agent-side voice assertions
ticket: V-006
audience: technical
related: [P-018, V-001, V-004, V-005, V-007, V-008]
updated: 2026-10-06
---
# Agent-side voice assertions

`pkg/lib/voice/assert` measures the quality of a voice call from the artifacts `twoway` stored. The native template tests prove structure (a field exists, a string is contained); this package adds what they cannot: word error rate against the scripted text, translation adequacy, turn timing and drift over past passes. It then merges both sets of results into one `VoiceRunResult` with a status per acceptance criterion, the `voice.werMax` and `voice.judgeMin` gates, and a classification stage S10 can act on.

## How it works

```mermaid
flowchart LR
  store[(object store)] -->|TRANSCRIPT STATS QA| normalize[Normalize]
  normalize --> obs[Observations]
  scenario[VoiceScenario agentAssertions] --> eval[Evaluate]
  obs --> eval
  history[prior passes] --> eval
  judge[qa-judge via Models] --> eval
  native[native twoway results] --> merge[merge]
  eval --> merge
  merge --> result[VoiceRunResult]
  result --> s10[S10 gates and verdict]
```

1. **Normalize.** `Normalize` reads TRANSCRIPT, STATS and QA into `Observations`. Each transcript element becomes an `Observation` with its party (`participant`, or `is_agent` when `participant` is empty), its text and translation, and `relMs`: its timestamp minus the answer time. The answer time is the earliest `telephony.answer_time` of a non-agent session in STATS; without STATS it is the transcript `startts`, then the first element. Every numeric field at the top level of STATS and QA and directly under each STATS session becomes a metric; a metric with several values (one per session) is read as its maximum.
2. **Evaluate.** `Evaluator.Evaluate` runs each entry of `scenario.agentAssertions` and returns one `AssertionResult` per entry.
3. **Merge.** Results are attached to criteria, gates are computed and the call is classified.

### Assertions

| Kind | Target | Threshold (0 = default) | Pass when |
|---|---|---|---|
| `wer` | `overall` (default), `turns` (worst turn group), `caller`, `agent`, `turn:<n>` | `voice.werMax`, 0.15 | observed WER ≤ threshold |
| `chrf` | `translation` (default) | 0.5 | mean chrF over the expected translations ≥ threshold |
| `judge` | `translation` (default) | `voice.judgeMin`, 4 | judge score ≥ threshold |
| `timing` | a STATS or QA field such as `tts_ttfa_ms`, `e2e_latency_ms`, `dead_air_time` | required, > 0 | observed value ≤ threshold |
| `trend` | `wer`, `latency`, or empty for both | replaces the matching drift limit | never fails; a drift is a `risk` result with a note |

**WER.** Text is lowercased, apostrophes are dropped, any other punctuation separates words, and the words are compared with word-level Levenshtein distance. Accents are kept. Consecutive scripted turns of one party form a turn group, and so do consecutive transcript elements of one party (ASR splits one spoken turn into chunks). Group *k* of a party is compared with transcript run *k* of that party. A group the transcript lacks scores WER 1; transcript runs beyond the script, such as a route greeting, are counted in `unscriptedRuns` and ignored. A turn with no text (DTMF only) is not scripted speech. The overall WER is total edits over total reference words. A reference of zero words divides by one.

**chrF.** Character n-grams of order 1 to 6, whitespace removed, case kept, beta 2; precision and recall are averaged over the orders both strings have n-grams for. The expected translation of a transcript element comes from `Input.ExpectedTranslations` (element index to text), because a `VoiceTurn` carries no translation. An expected element that is not in the transcript scores 0.

**Judge.** One completion per assertion on the logical model `qa-judge`: up to `JudgeMaxPairs` (20) `{source, translation, from, to}` pairs go in, `{"score": 1-5, "reasoning": "..."}` comes out, capped at `JudgeMaxTokens` (400). The reasoning is attached to the result. The call goes through `ports.Models`, which ledgers it and enforces the run budget; the token and cost figures are in the evidence. Prompts and completions are never logged.

**Timing.** The observed value is the maximum over the sessions that carry the field. A field absent from STATS and QA is an `error` result with an environment cause, not a pass.

**Trend.** The baseline is the mean of the last `TrendWindow` (3) prior passes of the scenario, oldest first in `Input.History`. A WER increase above 0.05 raises note `wer_drift`; an increase of the p95 `e2e_latency_ms` above 20 % raises `latency_drift`. Both notes carry `current`, `baseline`, `drift` and `limit`. Only a worsening counts, and an empty history raises nothing.

### Merged result

`VoiceRunResult` holds `scenarioId`, `route`, `ids` (transaction, server and client call ids), `wer`, `native[]`, `agent[]`, `perAc[]`, `gates[]` and `classification`.

- **Per AC.** A native test maps to a criterion through `Input.ACMap[testName]`, an agent assertion through `Input.ACMap["<kind>:<target>"]`. Anything unmapped counts for every id in `scenario.acIds`. An AC is `fail` when any mapped result failed, else `risk` when any result errored or noted a drift, else `pass` when something proved it, else `untested`.
- **Gates.** `voice.werMax` (observed overall WER, `<=`) appears when a `wer` assertion ran; `voice.judgeMin` (lowest judge score, `>=`) when a `judge` assertion ran. They use the project limits whatever threshold the assertion carried.
- **Classification.** Missing or unusable artifacts (`Run.Missing`, an `environment` hint from the driver, or an unreadable TRANSCRIPT) give `environment`. Otherwise a failed assertion, native test or gate gives `product`. Otherwise the cause of an assertion that could not run: `environment` (missing metric or translations), `infra` (judge unavailable or invalid answer), `test_defect` (malformed assertion). A pass, or a trend note alone, has no classification.

### Port adapter

`Asserter` implements `ports.VoiceAsserter`. It reads the TRANSCRIPT, STATS and QA keys of `TwowayRunResult.Artifacts` from `ports.ObjectStore`; a key the store does not have is a missing artifact, not an error. `Assert` returns the overall WER, `Passed` and one `TestResult` per agent assertion; `Run` returns the full `VoiceRunResult`. A call without a transaction id is `ports.ErrInvalid`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port | `ports.VoiceAsserter` | implemented by `assert.Asserter` |
| Port used | `ports.ObjectStore` | artifact bytes |
| Port used | `ports.Models` | judge, logical model `qa-judge` |
| Go | `Normalize`, `ComputeWER`, `ChrF`, `EvalTrend`, `Evaluator.Evaluate` | pure except the judge call |

## Data

No tables and no migrations. Inputs are the TRANSCRIPT, STATS and QA shapes described in `FORGEQA/spec/VOICE-TWOWAY.md`; the output type `VoiceRunResult` is JSON-serializable and is the voice part of the verdict's `voiceReport`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `voice.werMax` (`Config.WERMax`) | 0.15 | project thresholds | no |
| `voice.judgeMin` (`Config.JudgeMin`) | 4 | project thresholds | no |
| `Config.ChrFMin` | 0.5 | package default | no |
| `Config.WERDrift` | 0.05 | package default | no |
| `Config.LatencyDrift` | 0.20 | package default | no |
| `Config.TrendWindow` | 3 | package default | no |
| `Config.JudgeModel` | `qa-judge` | package default | no |
| `Config.JudgeMaxPairs` / `JudgeMaxTokens` | 20 / 400 | package default | no |

A zero `Config` field takes its default. The package adds no config key to `CONFIG-KEYS.md`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| TRANSCRIPT missing or unreadable | every transcript-based assertion is an `error`; classification `environment` | evidence names the artifact |
| STATS or QA lacks the timed field | that timing assertion is an `error` with cause `environment` | evidence names the field |
| Judge model unavailable, over budget or answers without a score | that assertion is an `error` with cause `infra` | evidence carries the model error |
| Transcript has no translated pairs | judge is an `error` with cause `environment` | evidence suggests checking translation scoring on the route |
| Object store fails other than not-found | `Asserter` returns the error | caller decides |
| Malformed assertion (unknown kind or target, timing without threshold) | `error` with cause `test_defect` | evidence names the problem |

## Observability

The package writes no logs and opens no spans; every figure is in the result evidence so the replay and the verdict show it. The judge call is ledgered by the `Models` implementation.

## Run and test locally

```bash
go test ./pkg/lib/voice/assert/...
```

The tests read `FORGEQA/e2e-spec/examples/artifacts/sample_transcript.json` and need no network, bucket or model.
