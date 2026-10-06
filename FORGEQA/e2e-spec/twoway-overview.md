# ADDI Translation Server End-to-End Testing Harness

This document describes the `twoway` application. For the consolidated QA-agent
pack (suite catalog, examples, runbook), start at
[`../../e2e/README.md`](../../e2e/README.md).

## Overview

`twoway` is a CLI that simulates a two-leg SIP call against the ADDI Translation
Server: outbound INVITE, callback answer, WAV playback, then validation of
published STATS / TRANSCRIPT / QA / SCORE JSON via template assertions.

Typical feature coverage:

* Standard two-way voice
* DLP redaction
* Glossary / ignore tags / acronyms
* Vendor ASR/TTS/translation routes
* Streaming TTS (`tts_ttfa_ms`)
* End-of-call QA / translation scoring

## How it Works

1. Outbound SIP INVITE to ADDI (`-dest`).
2. ADDI callbacks to `-listen` (default `:5080`).
3. Plays `-wav` over RTP; optional DTMF / hangup handling in the harness.
4. ADDI publishes `<tid>.json`, `<tid>_stats.json`, `<tid>_qa.json`,
   `<tid>_score.json` to the configured bucket.
5. `twoway` waits for STATS (up to 480s), loads all four artifacts, and runs
   each assertion in `-template`.

## How to Use

```bash
./twoway -dest sip:12345@127.0.0.1:5060 \
  -wav ./../../test_files/test01_20s.wav \
  -bucket addi-dev-tests \
  -template test01_20s.json
```

### Command-line Flags

| Flag | Description |
|------|-------------|
| `-dest` | Destination SIP URI (**required**) |
| `-wav` | WAV file to play |
| `-listen` | Callback listen address (default `:5080`) |
| `-out` | Recording prefix (default `output`) |
| `-bucket` | GCS bucket name, or exact `disk` for `../../data/buckets` |
| `-template` | Template JSON filename |
| `-gotest` | Emit gotestsum JSONL |

Omit `-bucket` or `-template` → connectivity-only (no assertions).

**Storage note:** `-bucket disk:/path` is **not** implemented. Use `disk` only.
Server `-disk` does not fully offline all publishers; see
[`../../e2e/RUNNING.md`](../../e2e/RUNNING.md).

## Template Files

Templates are JSON files with a `tests` array. Example:

```json
{
  "name": "test01",
  "tests": [
    {
      "name": "test_transcription",
      "source": "TRANSCRIPT",
      "location": "elements[].translated",
      "valueType": "string",
      "operation": "Contains",
      "expected": "hello"
    }
  ]
}
```

Full DSL: [`../../e2e/SCRIPTING.md`](../../e2e/SCRIPTING.md).

### Test Definition Fields

* `name` — assertion name
* `source` — `APP`, `TRANSCRIPT`, `STATS`, `QA`, or `SCORE`
* `location` — path into the source (see Location Syntax)
* `valueType` — `int`, `int32`, `int64`, `string`, `bool`
* `operation` — see Operations
* `expected` — comparison value (always a string in JSON)

Metadata fields such as `audioFilename`, `glossary_info`, or `dlp_profile` are
not enforced by the runner.

### Location Syntax

* Dot: `results.languageCode` / `legs`
* Index: `elements[0].text`
* Iterate: `elements[].translated` (any-match for equality/contains)
* Map: `sessions[call-id-1234]`
* Dynamic: `{APP.ServerCID}`, `{APP.ClientCID}`, `{APP.TransactionID}`

Example: `sessions[{APP.ClientCID}].telephony.rtp_rx`

### Operations

#### All types

| Operation | Description |
|-----------|-------------|
| `ISNULL` | Value null / missing |
| `NOTNULL` | Value present |

#### Numeric (`int`, `int32`, `int64`)

| Operation | `expected` |
|-----------|------------|
| `=` `<` `>` `<=` `>=` | Number string |
| `Range` | `"min,max"` inclusive |

Numeric `!=` is not implemented.

#### String

| Operation | Description |
|-----------|-------------|
| `=` | Exact equality |
| `!=` | Inequality |
| `Contains` / `NotContains` | Case-sensitive substring |
| `ContainsI` / `NotContainsI` | Case-insensitive |
| `ContainsAnyI` | Any of `a\|b\|c` (case-insensitive) |
| `RegexMatch` | Go regexp |

#### Bool

| Operation | `expected` |
|-----------|------------|
| `=` | `"true"` / `"false"` |

## Building Tests

1. Add WAV under `test_files/`.
2. Add template under `AutomatedSIP/twoway/`.
3. Ensure no-DB SIP route + profiles + flags exist for `-dest`.
4. Run via `twoway` or register in `CICD_Testing/run_e2e_tests.sh`.

Suite catalog: [`../../e2e/SUITE.md`](../../e2e/SUITE.md).

## Storage: artifacts go to GCS

Default e2e bucket: `addi-dev-tests` (see transcription load profiles). Point
twoway at `-bucket addi-dev-tests` and use GCP ADC
(`gcloud auth application-default login`).

Object names:

* `<tid>.json` — TRANSCRIPT
* `<tid>_stats.json` — STATS
* `<tid>_qa.json` — QA
* `<tid>_score.json` — SCORE

Example shapes: [`../../e2e/examples/artifacts/`](../../e2e/examples/artifacts/).
