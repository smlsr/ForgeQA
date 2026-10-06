---
ticket: V-002
prompt: Implement V-002
branch: warp/V-002-FQA-262
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:30
---
# V-002 — TTS adapters: Google, Deepgram, Azure and mock with caching and voice selection

## Goal
`pkg/lib/voice/tts` turns text into 8 kHz mono PCM16 speech through one `Synthesizer` interface with four backends (google, deepgram, azure, mock), selecting a voice per language and party from `voices.yaml`, caching clips in the object store by content hash, retrying 429/5xx, ledgering characters and cost, and never logging text at info or any key. `pkg/lib/voice/audio` holds the WAV codec and the windowed-sinc `Resample`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestTTS_AC1_mockSecondCallIsACacheHit` | `go test ./pkg/lib/voice/tts/... -run AC1` | todo |
| AC-2 | `TestTTS_AC2_googleResamples24kTo8kAndLedgers` | `go test ./pkg/lib/voice/tts/... -run AC2` | todo |
| AC-3 | `TestTTS_AC3_retriesThenSucceeds`, `TestTTS_AC3_fourRateLimitsFail` | `go test ./pkg/lib/voice/tts/... -run AC3` | todo |
| AC-4 | `TestTTS_AC4_frCAFallsBackToFr` | `go test ./pkg/lib/voice/tts/... -run AC4` | todo |
| AC-5 | the whole package: adapters with fakes, cache, resample accuracy (`TestAudio_AC5_*`), voice selection, retries, `TestTTS_AC5_logsLeakNeitherTextNorKey` | `go test ./pkg/lib/voice/tts/...` and `go test ./pkg/lib/voice/audio/...` | todo |

## Files (all inside my lock units)
- `pkg/lib/voice/audio/` — `EncodeWAV`, `DecodeWAV`, PCM16 byte/sample helpers, `Resample` (Kaiser-windowed sinc, anti-aliased).
- `pkg/lib/voice/tts/` — `Synthesizer`, `Request`, `Clip`, errors; `Engine` (voice selection, cache, retry, resample, ledger, logging); backends `google`, `deepgram`, `azure`, `mock`; `voices.yaml` (embedded) and `Catalog`.
- `docs/technical/voice/tts-adapters.md` — technical page.
- `tasks/V-002/` — this plan and RESULT.json.
- `docs/technical/contracts/CONFIG-KEYS.md` is not on `main`, so the three `QA_TTS_*_REF` keys are documented in the technical page (see Decisions).

## Steps
- [x] 1. Plan.
- [ ] 2. `audio`: WAV codec + Resample + tests.
- [ ] 3. `tts`: types, catalog + voices.yaml, voice selection (AC-4).
- [ ] 4. `tts`: engine (cache, retry, resample, ledger, logs) + mock backend (AC-1).
- [ ] 5. `tts`: google/deepgram/azure over httptest fakes (AC-2, AC-3).
- [ ] 6. Leak test, docs page.
- [ ] Verify: every AC command, `make check`, self-review of the full diff.
- [ ] RESULT.json filled, PR opened.

## Decisions
- The ticket's `Synthesizer` takes `Request{Text, SSML, Lang, Voice, Party}` and returns `Clip`; `ports.Synthesizer` (P-018) has a different shape (`common.SynthRequest`, no party). The ticket wins for its package; no adapter to the port is added (wiring is out of the lock units; a follow-up registers one).
- Output is 8 kHz mono PCM16 by default (`Config.TargetRate`, 0 keeps the vendor rate). The cache stores the vendor-rate WAV so the key is exactly `sha256(vendor|voice|lang|text|ssml)`; resampling runs after a hit or a miss.
- Resampling is pure Go (windowed sinc); the ffmpeg fallback named in the ticket is not built because the Go path meets the accuracy test.
- Ledger entry: `Kind: "tts"`, `Model` = vendor, `TokensIn` = billable characters (`LedgerEntry` has no characters field), `CostUsdMicros` = characters × `usdPerMillionChars` from `voices.yaml`. Cache hits write no entry (cost 0). A ledger or cache write failure is logged and does not fail the clip that was already paid for.
- Credentials: the `QA_TTS_*_REF` value is a secret reference resolved per call through `ports.SecretResolver`. Google accepts an API key (header `X-Goog-Api-Key`) or an OAuth access token (`ya29.` prefix, Bearer); service-account JSON exchange is not built.
- Empty party means caller. A language with no exact entry falls back to its base language (`fr-CA` → `fr`), then to a `*` entry, and records `voice_fallback` in `Clip.Metadata`; no entry at all is `ErrNoVoice`.
- The mock uses espeak-ng only when `MockConfig.Espeak` is true and the binary is on PATH, so default output is byte-identical on every machine.
- `Request.RunID` is an optional extra field used only for the ledger entry.

## Blockers
- None.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
