# E2E Template Scripting Spec

Authoritative for a QA agent writing or generating `twoway` templates.
Implementation: `AutomatedSIP/template/template.go`, `template_functions.go`.
Consumer: `AutomatedSIP/twoway/main.go` (`runFullTest`).

## Template file schema

```json
{
  "name": "Human-readable suite name",
  "description": "What this template validates",
  "audioFilename": "hint only — not enforced by runner",
  "audioLength": 20,
  "audioPackets": 1200,
  "tests": [ /* required */ ]
}
```

Extra JSON keys (e.g. `glossary_info`, `dlp_profile`, `participants`) are
**documentation only** — Go unmarshaling ignores unknown fields. Only `tests`
are executed.

### Assertion object

```json
{
  "name": "RTP_RXCheck",
  "source": "STATS",
  "location": "sessions[{APP.ClientCID}].telephony.rtp_rx",
  "valueType": "int",
  "operation": ">=",
  "expected": "1000"
}
```

| Field | Required | Notes |
|-------|----------|-------|
| `name` | yes | Unique within template; becomes gotest case name suffix |
| `source` | yes | `APP` \| `TRANSCRIPT` \| `STATS` \| `QA` \| `SCORE` |
| `location` | yes | Path syntax below |
| `valueType` | yes* | `int`, `int32`, `int64`, `string`, `bool` (*not needed for ISNULL/NOTNULL) |
| `operation` | yes | See operations table |
| `expected` | yes | Always a string; parsed per `valueType` |

## Sources → artifacts

| `source` | Object file | When available |
|----------|-------------|---------------|
| `APP` | in-memory | Always after call setup (`TransactionID`, `ServerCID`, `ClientCID`) |
| `TRANSCRIPT` | `<tid>.json` | After call publish |
| `STATS` | `<tid>_stats.json` | Watched first (poll every 5s, timeout **480s**) |
| `QA` | `<tid>_qa.json` | Requires `qa_scoring` / scoring path on `test_client` |
| `SCORE` | `<tid>_score.json` | Requires `translation_scoring` (and related) flags |

If `-bucket` or `-template` is omitted, twoway runs a **connectivity-only** call
(no artifact assertions).

Full-test flow always loads **all four** bucket objects (transcript, stats, qa,
score). Missing QA/SCORE fails `templateload` even if the template never asserts
on them — so e2e no-DB config must enable scoring for the routes under test.

## Location syntax

- **Dot:** `legs`, `analysis.csat_score.score`
- **Array index:** `elements[0].text`
- **Array iterate:** `elements[].translated` — collect all values; comparison
  uses any-match / any-fail rules (see below)
- **Map key:** `sessions[some-call-id].telephony.rtp_rx`
- **APP substitution:** `{APP.TransactionID}`, `{APP.ServerCID}`, `{APP.ClientCID}`

Common patterns:

```
sessions[{APP.ClientCID}].telephony.rtp_rx
sessions[{APP.ServerCID}].telephony.is_agent
elements[].text
elements[].translated
intent_secondary
analysis.ttec_pq_score.score
```

### `APP` source locations

- `TransactionID` — special-cased
- Any key in `app.Values` (today: `ServerCID`, `ClientCID`)

## Operations

### All types

| Operation | Meaning |
|-----------|---------|
| `ISNULL` | Value is null / missing |
| `NOTNULL` | Value is present and not null |

### Numeric (`int` / `int32` / `int64`)

| Operation | `expected` |
|-----------|------------|
| `=` `<` `>` `<=` `>=` | Single number string |
| `Range` | `"min,max"` inclusive |

`!=` is **not** implemented for numerics.

### String

| Operation | Notes |
|-----------|-------|
| `=` | Exact, case-sensitive |
| `!=` | Inequality (also array-aware) |
| `Contains` | Substring, case-sensitive |
| `NotContains` | Negated substring |
| `ContainsI` | Case-insensitive contains |
| `NotContainsI` | Case-insensitive not-contains |
| `ContainsAnyI` | `expected` is `a\|b\|c` (any candidate, case-insensitive) |
| `RegexMatch` | Go `regexp.MatchString` on `expected` |

### Bool

| Operation | `expected` |
|-----------|------------|
| `=` | `"true"` or `"false"` |

### Array-iteration semantics (`location` with `[]`)

When the path yields a slice:

- For `=` / `Contains` / `ContainsI` / `ContainsAnyI`: **any** element match → pass
- For `!=` / `NotContains` / `NotContainsI`: **any** element that “matches the
  positive check” → fail (i.e. none may contain / equal)

## Artifact field maps (targets)

### STATS (`<tid>_stats.json`)

Top-level (see `ADDICONFIG.XStatJSON`):

- `transaction_id`, `start_time`, `end_time`, `client_id`, `subclient_id`
- `legs`, `errors`, `metadata`, `sessions` (map keyed by SIP call-id)

Per session (`sessions[<id>]`):

- Identity: `session_id`, `reference_id`, `start_time`, `end_time`, `session_type`
- `telephony.*`: `call_id`, `answer_time`, `direction`, `ani`, `dnis`,
  `trunk_name`, `error_code`, `rtp_rx`, `rtp_tx`, `last_rx`, `dtmf_count`,
  `buffer_len`, `bye_ts`, `bye_rx`, `bye_tx`, `auto_close`, `is_agent`
- ASR: `asr_chunks`, `asr_emit`, `asr_errors`, `asr_words`, `asr_characters`
- SLM / translation / TTS counters and times
- Latency: `asr_handoff_latency_ms`, `translation_latency_ms`, `tts_latency_ms`,
  `tts_ttfa_ms`, `tts_ttfa_max_ms`, `e2e_latency_ms`, (+ `*_max_ms` variants)

Streaming TTS e2e typically asserts `tts_ttfa_ms >= 1`.

Examples: `examples/artifacts/sample_stats.json`.

### TRANSCRIPT (`<tid>.json`)

- Call: `callid`, `reference`, `timestamp`, `startts`, `endts`, `source`,
  `target`, `ani`, `lines`, …
- `elements[]`: `participant`, `timestamp`, `text`, `translated`, `source`,
  `target`, `index`, `quality_flags` (optional)

Examples: `examples/artifacts/sample_transcript.json`.

### QA (`<tid>_qa.json`)

Flat scoring features (examples): `intent_primary`, `intent_secondary`,
`hold_time`, `dead_air_time`, various booleans / `"N/A"` strings.

Examples: `examples/artifacts/sample_qa.json`.

### SCORE (`<tid>_score.json`)

No checked-in production dump; synthetic shape in
`examples/artifacts/sample_score.json` mirrors assertions in `test01_20s.json`:

- `call_id`
- `analysis.ttec_pq_score.score` / `.rationale`
- `analysis.sentence_error_analysis.total_sentences` /
  `.error_rate_percentage` (string like `"12.5%"`)
- `analysis.word_error_analysis.*`
- `analysis.csat_score.*` (score often `1..5`)
- `analysis.cr_score.*`
- `analysis.sentiment_scores.caller_sentiment` / `.rationale`

## Minimal examples

Connectivity + RTP + legs:

```json
{
  "name": "smoke",
  "tests": [
    {
      "name": "LegsCheck",
      "source": "STATS",
      "location": "legs",
      "valueType": "int",
      "operation": "=",
      "expected": "2"
    }
  ]
}
```

Glossary-style any-of translation:

```json
{
  "name": "Glossary_Term",
  "source": "TRANSCRIPT",
  "location": "elements[].translated",
  "valueType": "string",
  "operation": "ContainsAnyI",
  "expected": "Administrador de Dispositivos|administrador de dispositivos"
}
```

Streaming TTS proof:

```json
{
  "name": "TTS_TTFA",
  "source": "STATS",
  "location": "sessions[{APP.ClientCID}].tts_ttfa_ms",
  "valueType": "int",
  "operation": ">=",
  "expected": "1"
}
```

## Authoring checklist for the QA agent

1. Pick/create WAV under `test_files/`.
2. Ensure a no-DB SIP directory entry / profiles exist for `-dest` (or reuse an
   existing route under `XServer_Load_Directory.go` / profile loaders).
3. Enable any feature flags on `test_client` required by the behavior.
4. Write template under `AutomatedSIP/twoway/`.
5. Use a unique `-listen` port and `-out` prefix if running in parallel.
6. Prefer `Contains` / `ContainsI` / `ContainsAnyI` for ASR-sensitive text.
7. Register the test in `CICD_Testing/run_e2e_tests.sh` (and optionally
   `AutomatedSIP/twoway/runtest_parallel.sh`) when promoting to the suite.
