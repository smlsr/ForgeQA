---
title: Voice replay
ticket: V-007
audience: technical
related: [P-018, A-018]
updated: 2026-10-06
---
# Voice replay

`pkg/lib/voice/replay` turns one voice call into evidence a reviewer can read and listen to. It renders a self-contained HTML page (audio players, a timeline, a two-column transcript, the twoway native results, the agent assertions and the STATS, QA and SCORE summaries), a `replay.json` with the same content for the console's React viewer, and a short markdown summary for the Jira comment. It runs in the worker after the agent-side assertions and before the evidence is saved.

## How it works

```mermaid
sequenceDiagram
  participant S as voice stage
  participant R as replay.Render
  participant E as evidence store
  participant A as GET /v1/voice/scenarios/{id}/replay (A-018)
  S->>R: VoiceRunResult, artifacts, input WAV, twoway -out WAV
  R-->>S: Output (HTML, ReplayJSON, CSP)
  S->>E: save voice/replay.html and voice/replay.json
  A->>E: open latest voice/replay.html
  A-->>A: serve with Output.Headers (CSP)
  S->>R: RenderSummary (same inputs)
  R-->>S: markdown for the Jira comment
```

`Render` first builds one `Document` (the content of `replay.json`) and then renders the HTML template from it, so the page and the JSON cannot disagree.

1. **Validation.** A result with no transaction id, a turn whose party is not `caller` or `agent`, a turn that ends before it starts, or an audio or artifact URL that is not an absolute `http` or `https` URL returns `ports.ErrInvalid`. Turns are put in start order.
2. **Timeline.** Every turn is a bar on a millisecond axis measured from answer. Two turns whose spans intersect make an overlap region (start and end of the intersection, and the two turn numbers). A turn with `dtmf` digits makes a DTMF marker at that turn's start.
3. **Per-turn WER.** The observation's `wer` is shown. When it is absent and the turn has both scripted and ASR text, the page computes word error rate (word-level edit distance over lower-cased words without punctuation).
4. **Verdict per acceptance criterion.** Native and agent results that carry an `acId` are grouped. Any failure fails the criterion; any skipped test, or a scenario criterion no test reached, makes it a risk; otherwise it passes. A native test that reads a source that was never produced cannot fail a criterion (it counts as a risk).
5. **Classification.** A source (`TRANSCRIPT`, `STATS`, `QA`, `SCORE`) is missing when `VoiceRunResult.Missing` names it, or when its artifact is absent or unreadable and a native test reads it. Any missing source makes the run `environment`. Otherwise `VoiceRunResult.Classification` is used when set; else any failure is `product` and no failure is `pass`. The overall status is `fail` for a failed criterion or a product failure, `risk` for an environment run or an unproven criterion, else `pass`.
6. **Panels.** STATS, QA and SCORE are read from the artifact JSON. A panel with no artifact shows `not produced — enable qa_scoring on route <dest>`, not an empty table.
7. **Redaction.** Every free-text value (scripted, ASR and translated text, test names, locations, `Have` and `Expected`, rationales, panel values) goes through `pkg/util/redact` before it reaches the page or `replay.json`. Signed URLs are not redacted. The template escapes everything else.

### Page layout

| Block | Content |
|---|---|
| Header | Scenario, route, transaction, server and client call ids, run id, overall status, classification banner, one chip per acceptance criterion |
| Audio | Input WAV and the twoway `-out` recording, each with `Both`, `Caller (L)`, `Agent (R)` channel buttons (the letters follow the scenario's channel map) |
| Timeline | Inline SVG: caller lane, agent lane, overlap regions, DTMF markers, a playhead that follows the players; clicking a bar or a transcript row seeks both players |
| Transcript | One row per turn in a Caller column or an Agent column: scripted, ASR and translated text, WER, quality flags, DTMF |
| twoway native | Each template test: name, source and location, operation, expected, `Have:` and status |
| Agent assertions | Kind, target, threshold, measured, criterion, status, rationale |
| STATS, QA, SCORE | Latencies and counters, dead air and hold time, scores with rationale |
| Raw artifacts | Links to the signed artifact URLs |

### Security

The page loads nothing from outside. Its CSS and its single script are inline and carry the render's nonce. The timeline is SVG so that no `style=` attribute is needed. The policy served with the page is:

```text
default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'; img-src data:;
media-src <origins of the two audio URLs>; style-src 'nonce-N'; script-src 'nonce-N'
```

The same policy, without `frame-ancestors` (browsers ignore it in a `meta` tag), is also in a `<meta http-equiv>` element so a saved copy stays protected. The audio elements use `crossorigin="anonymous"` so the channel buttons can route the sound through Web Audio; the artifact bucket must therefore answer with `Access-Control-Allow-Origin` for the console's origin. Without CORS the players still play; only the channel buttons go silent.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `replay.Render(result, artifacts, wavIn, wavOut, opts) (Output, error)` | `Output{HTML, ReplayJSON, CSP, Nonce}`; `Output.Headers()` returns the response headers |
| Go | `replay.RenderSummary(result, artifacts, wavIn, wavOut, opts) (string, error)` | Markdown for the Jira comment; `Options.ReplayURL` adds the link |
| Go | `replay.WordErrorRate(ref, hyp)` | Used for turns without a WER |
| Evidence key | `voice/replay.html`, `voice/replay.json` | `replay.EvidenceKeyHTML`, `replay.EvidenceKeyJSON` |
| Templates | `templates/voice/replay.html.tmpl`, `templates/voice/summary.md.tmpl` | Embedded through `templates/voice` |
| HTTP | `GET /v1/voice/scenarios/{id}/replay` | Served by A-018 from the latest `voice/replay.html` |

`VoiceRunResult` lives in this package until the voice ingestion tickets add a shared type to `pkg/common`. It carries the scenario, the call ids, the normalized turns, the native results with their `Have` and `Expected` values, the agent assertions, the sources the driver reported missing and an optional classification.

## Data

`replay.json` (`version` 1) has these top-level keys: `scenario`, `ids`, `overall`, `classification`, `verdicts`, `audio`, `timeline` (`durationMs`, `turns`, `overlaps`, `dtmf`), `turns`, `native`, `agent`, `panels` (`stats`, `qa`, `score`) and `artifacts`. Times are milliseconds from answer. The golden file is `pkg/lib/voice/replay/testdata/replay.golden.json`. The file holds signed URLs, so store it with the run's evidence and do not paste it into tickets.

## Configuration

No configuration keys. The route and the languages come from the scenario.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| An artifact (STATS, QA, SCORE) was not produced | Renders the page; the run is classified `environment` | The panel says `not produced — enable qa_scoring on route <dest>` and the banner says `environment` |
| An artifact is not valid JSON | Same as missing | The panel says `unreadable —` and the reason |
| An audio URL is missing | Renders the page without that player | `Audio not produced for this run.` |
| Input is invalid (no transaction id, bad URL, bad turn) | `Render` returns `ports.ErrInvalid` | The voice stage records a stage error |
| Bucket without CORS | Players work, channel buttons are silent | Browser console CORS message |

## Observability

The package logs nothing and starts no spans; the voice stage that calls it logs the render and saves the output. Nothing in the output carries tokens, secrets, card numbers or artifact bytes.

## Run and test locally

```bash
go test ./pkg/lib/voice/replay/...
go test ./pkg/lib/voice/replay/... -update   # rewrite the goldens after a deliberate change
```

The tests cover the two-column transcript, the native and agent tables, the audio elements, the HTML shape, the nonce on every script, the CSP, the overlap and DTMF timeline, the missing-artifact panels and the markdown goldens.
