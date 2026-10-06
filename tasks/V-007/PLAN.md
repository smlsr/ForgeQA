---
ticket: V-007
prompt: Implement V-007
branch: warp/V-007-FQA-266
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:30
---
# V-007 — Voice replay: two-column transcript HTML, timeline, audio, twoway-native results

## Goal
`pkg/lib/voice/replay` renders one voice call (`VoiceRunResult` + artifacts + both WAVs) as a self-contained, CSP-strict HTML page and a `replay.json` for the console viewer, and renders a compact markdown summary for the Jira comment.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestReplay_AC1_twoColumnTranscriptNativeAndAgentTables`, `TestReplay_AC1_validHTMLAndNonceOnEveryScript`, `TestReplay_AC1_audioElementsUseSignedURLs` | `go test ./pkg/lib/voice/replay/... -run AC1` | todo |
| AC-2 | `TestReplay_AC2_overlapAndDTMFGoldenJSON` | `go test ./pkg/lib/voice/replay/... -run AC2` | todo |
| AC-3 | `TestReplay_AC3_missingScoreSaysEnableQAScoringAndClassifiesEnvironment` | `go test ./pkg/lib/voice/replay/... -run AC3` | todo |
| AC-4 | `TestReplay_AC4_summaryGoldenPassing`, `TestReplay_AC4_summaryGoldenFailingListsACIDs` | `go test ./pkg/lib/voice/replay/... -run AC4` | todo |
| AC-5 | `TestReplay_AC5_htmlGolden`, `_replayJSONGolden`, `_cspHeader`, `_missingArtifactRendering`, `_markdownSummary` | `go test ./pkg/lib/voice/replay/...` | todo |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/voice/replay/` — types, view model, render, summary, WER, CSP, tests, goldens.
- `templates/voice/replay.html.tmpl`, `templates/voice/summary.md.tmpl` — the templates.
- `templates/voice/embed.go` — one `go:embed` file so the package reads the templates from the binary (precedent: `schemas/embed.go`).
- `docs/technical/voice/voice-replay.md`, `docs/user/voice/voice-replay.md`.
- `tasks/V-007/`.

## Steps
- [ ] 1. Plan committed.
- [ ] 2. Types + view model + timeline geometry (overlaps, DTMF) — proves: AC-2.
- [ ] 3. HTML template, CSP, nonce, render — proves: AC-1, AC-3.
- [ ] 4. Markdown summary — proves: AC-4.
- [ ] 5. Goldens and the AC-5 test set.
- [ ] Docs: technical page, user page.
- [ ] Verify: every AC command, `make check` gates, self-review.
- [ ] RESULT.json filled, PR opened.

## Decisions
- `VoiceRunResult` does not exist in `pkg/common` (the voice ingestion tickets own it and are not on `main`). It is defined in `pkg/lib/voice/replay` as the renderer's input, shaped from `FORGEQA/spec/VOICE-TWOWAY.md` (normalized observations, native results with Have/Expected, agent assertions). Moving it to `pkg/common` later is a rename.
- `templates/` has no Go package on `main`; `templates/voice/embed.go` is the single non-template file added there, mirroring `schemas/embed.go`. The lock names the two template files; this file is their loader.
- The timeline is inline SVG: presentation attributes are not governed by `style-src`, so the CSP needs no `'unsafe-inline'` and no `style=` attributes. The only script carries the page nonce.
- CSP: `default-src 'none'`; `style-src` and `script-src` allow only the nonce; `media-src` lists the origins of the two audio URLs; no `connect-src`, no `img-src` beyond `data:`. The same policy is delivered as a `<meta>` tag and as `Output.CSP` for the A-018 handler (`frame-ancestors 'self'` only exists in the header).
- A source (STATS, QA, SCORE, TRANSCRIPT) counts as missing when `result.Missing` names it, or when its artifact body is absent and a native result reads that source. Any missing source → classification `environment`. Otherwise the supplied `Classification` wins, else failures → `product`, else `pass`.
- QA, SCORE and STATS panels say `not produced — enable qa_scoring on route <dest>` (VOICE-TWOWAY: required by `templateload`); TRANSCRIPT says to check the route's transcript output.
- Per-turn WER is shown from the observation; when absent and both scripted and ASR text exist it is computed (word-level edit distance, lower-cased, punctuation stripped).
- Every free-text value goes through `pkg/util/redact.String`; signed URLs are not redacted (the signature is the value) and only `http`/`https` URLs are accepted.
- The nonce comes from `Options.Nonce` (tests fix it) or `crypto/rand`; the output is otherwise deterministic, so goldens are byte-stable after nonce normalization.
- Verdict per AC is derived from native and agent results carrying an `acId`; any fail → fail, any skipped/error or no result for a scenario AC → risk, else pass.
- The `ports.Replay` adapter (`TwowayRunResult` only) is not part of this ticket; the port has no WAVs or observations.

## Blockers
- None.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
