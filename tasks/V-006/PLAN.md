---
ticket: V-006
prompt: Implement V-006
branch: warp/V-006-FQA-265
status: planning            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:20
---
# V-006 — Agent-side voice assertions: WER, chrF/judge, timing, trends; merged result

## Goal
`pkg/lib/voice/assert` turns twoway artifacts into Observations, evaluates the scenario's `agentAssertions` (`wer`, `chrf`, `judge`, `timing`, `trend`) and merges them with the native results into one `VoiceRunResult` with per-AC status, gates and a classification.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestAssert_AC1_werOnSampleTranscript`, `TestAssert_AC1_twoSubstitutionsRaiseTurnWER` | `go test ./pkg/lib/voice/assert/... -run AC1` | todo |
| AC-2 | `TestAssert_AC2_judgePassesAdequateFailsMistranslation` | `go test ./pkg/lib/voice/assert/... -run AC2` | todo |
| AC-3 | `TestAssert_AC3_timingFailsAt900PassesWithinThreshold` | `go test ./pkg/lib/voice/assert/... -run AC3` | todo |
| AC-4 | `TestAssert_AC4_trendWERDriftNote`, `TestAssert_AC4_withinLimitsNoNote` | `go test ./pkg/lib/voice/assert/... -run AC4` | todo |
| AC-5 | normalization, WER/chrF exactness, judge, timing, trend, merge, classification tests | `go test ./pkg/lib/voice/assert/...` | todo |

## Files (all inside my lock units)
- `pkg/lib/voice/assert/` — package code and tests.
- `docs/technical/voice/agent-side-voice-assertions.md` — technical page.
- `tasks/V-006/` — plan and result.

## Steps
- [ ] 1. Observations: artifact normalization (party, relMs, stats) — proves: normalization tests.
- [ ] 2. WER (token Levenshtein, turn alignment) and chrF — proves: AC-1 and exactness tests.
- [ ] 3. Judge, timing, trend — proves: AC-2, AC-3, AC-4.
- [ ] 4. Merge, per-AC mapping, gates, classification, `Asserter` (ports.VoiceAsserter) — proves: merge and classification tests.
- [ ] Docs: technical page.
- [ ] Verify: every AC command, `make check` gates, self-review.
- [ ] RESULT.json filled, PR opened.

## Decisions
- The package may only import stdlib, `pkg/common` and `pkg/lib/ports`; result types (`VoiceRunResult` and friends) live in the package because `pkg/common` is outside this ticket's locks.
- Turn alignment for WER: both the scenario turns and the transcript elements are grouped into runs of consecutive same-party items; run k of a party is compared with turn-group k of that party. A missing run scores WER 1; transcript runs beyond the script (route greeting) are counted as `unscriptedRuns` and ignored.
- WER normalization: lowercase, apostrophes dropped, other punctuation treated as a separator, whitespace tokens. No accent folding. Reference of zero tokens divides by 1. Overall WER = total edits / total reference tokens.
- Assertion threshold 0 means the gate default (`voice.werMax` 0.15, `voice.judgeMin` 4); chrF default 0.5 (no gate named in the spec); trend `threshold` overrides the WER drift limit (0.05) when target is `wer`, or the latency drift fraction (0.20) when target is `latency`; timing needs a threshold > 0.
- chrF is chrF (beta 2, character n-grams 1–6, whitespace removed, case kept), averaged P and R over the orders both strings have. The expected translation per transcript element comes from `Input.ExpectedTranslations` (element index → text) because `VoiceTurn` has no such field.
- Judge: one `qa-judge` completion per assertion over up to `JudgeMaxPairs` pairs, JSON `{score, reasoning}`, `MaxTokens` capped; cost is recorded in evidence; the run budget itself is enforced by the Models port.
- Agent assertions map to ACs through `Input.ACMap` (key `<kind>:<target>`), falling back to every `scenario.acIds`; native tests map through `Input.ACMap[testName]`.
- Trend: baseline is the mean of the last N (default 3) prior passes; only a worsening beyond the limit is noted; a trend note makes the assertion `risk`, never `fail`.
- Classification: missing artifacts / hint `environment` / unusable inputs → `environment`; otherwise any failed assertion or native test → `product`; empty when everything passed (a risk-only trend note leaves it empty).

## Blockers
- None. Twoway driver, artifact ingestion and the mock bucket belong to other tickets; this package reads artifact bytes through `ports.ObjectStore` keys from `TwowayRunResult.Artifacts`.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
