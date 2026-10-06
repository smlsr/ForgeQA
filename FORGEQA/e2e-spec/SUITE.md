# E2E Test Suite Catalog

Synced with `CICD_Testing/run_e2e_tests.sh`,
`AutomatedSIP/twoway/runtest_parallel.sh`, and templates under
`AutomatedSIP/twoway/` on `dev/1.5.1`.

## Which runners enable which tests

| # | Template | CI `run_e2e_tests.sh` | Local `runtest_parallel.sh` |
|---|----------|----------------------|-----------------------------|
| 1 | `test01_20s.json` | **on** `:5081` | **on** `:5081` |
| 2 | `test_glossary.json` | **on** `:5082` | **on** `:5082` |
| 3 | `test_acronyms_ignoretags.json` | **on** `:5083` | **on** `:5083` |
| 4 | `test_dlp.json` | **on** `:5084` | **on** `:5084` |
| 5 | `test01_20s_spanish.json` (Deepgram ASR + Google TTS + Deepl) | **on** `:5085` | **on** `:5085` |
| 6 | `test01_20s_spanish.json` (Deepgram ASR + Deepgram TTS + Deepl) | **on** `:5086` | **on** `:5086` |
| 7 | `test01_397s_google_asr.json` | commented `:5087` | — (local uses 5087 for numbers) |
| 8 | `test_numbers_es.json` | **on** `:5088` | **on** as Test 7 `:5087` |
| 9+ | vendor / streaming templates | commented | subset on (see below) |

**PR gate live set today:** Tests **1–6 and Numbers (CI #8)**. Vendor/streaming
blocks remain commented to limit ASR/TTS spend.

Local `runtest_parallel.sh` numbering differs slightly: Numbers is local Test 7
on `:5087`; Deepgram stream / AssemblyAI / Cartesia / ElevenLabs / Soniox stream
are also started locally. Rime / Soniox ASR / Inworld may be absent from local
parallel — check the script before assuming coverage.

## Test details

### 1. Basic translation — `test01_20s.json`

- **Dest:** `sip:12345@127.0.0.1:5060`
- **Audio:** `test_files/test01_20s.wav`
- **Validates:** RTP, 2 legs, BYE, DTMF counts, French translation string, QA,
  full SCORE analysis ranges
- **Example copy:** `examples/templates/test01_20s.json`

### 2. Glossary — `test_glossary.json`

- **Dest:** `sip:glossary@127.0.0.1:5060`
- **Audio:** `test_files/test_glossary.wav`
- **Validates:** Glossary term translations (`ContainsI` / `ContainsAnyI` /
  `NotContainsI`)

### 3. Ignore tags / acronyms — `test_acronyms_ignoretags.json`

- **Dest:** `sip:12345-ignoretags@127.0.0.1:5060`
- **Audio:** `test_files/IgnoreTag.wav`

### 4. DLP — `test_dlp.json`

- **Dest:** `sip:12345-dlp@127.0.0.1:5060`
- **Audio:** `test_files/DLP.wav`
- **Validates:** Redaction markers in `elements[].text`

### 5. Deepgram ASR + Google TTS + Deepl — `test01_20s_spanish.json`

- **Dest:** `sip:12345-deepl@127.0.0.1:5060`
- **Audio:** `test_files/test01_20s.wav`

### 6. Deepgram ASR + Deepgram TTS + Deepl — same template

- **Dest:** `sip:12345_deepgramASR_deepgramTTS_deeplTranslate@127.0.0.1:5060`

### 7. Google ASR rotating — `test01_397s_google_asr.json`

- **Dest:** `sip:12345-google@127.0.0.1:5060`
- **Audio:** `test_files/E2E-Google-ASR-5-min-audio.wav`
- **CI:** commented (`:5087`)

### 8. Numbers EN→ES — `test_numbers_es.json`

- **Dest:** `sip:12345-deepl@127.0.0.1:5060`
- **Audio:** `test_files/test_numbers.wav`
- **CI:** **enabled** (`:5088`, report `e2e-report-numbers_es.xml`)
- **Validates:** numeric expressions stay intact (not split on internal
  punctuation) and translate EN→ES

### 9. Deepgram streaming TTS — `test01_20s_deepgram_stream.json`

- **Dest:** `sip:12345_deepgramTTS_stream@127.0.0.1:5060`
- **Proof:** `STATS` `tts_ttfa_ms >= 1`
- **Secrets:** optional `DEEPGRAM_ASR_MODEL`, `DEEPGRAM_TTS_MODEL`
- **CI:** commented (listen conflict note: was `:5088`; Numbers now owns that port)

### 10. AssemblyAI ASR — `test01_20s_assemblyai.json`

- **Dest:** `sip:12345_assemblyaiASR_googleTTS_deepl@127.0.0.1:5060`
- **Secrets:** `ASSEMBLYAI_API_KEY`, optional `ASSEMBLYAI_MODEL`
- **CI:** commented `:5089`

### 11. Cartesia streaming TTS — `test01_20s_cartesia_stream.json`

- **Dest:** `sip:12345_cartesiaTTS_stream@127.0.0.1:5060`
- **Secrets:** `CARTESIA_API_KEY`, optional `CARTESIA_MODEL`, `CARTESIA_VOICE_ID`
- **CI:** commented `:5090`

### 12. Rime streaming TTS — `test01_20s_rime_stream.json`

- **Dest:** `sip:12345_rimeTTS_stream@127.0.0.1:5060`
- **Secrets:** `RIME_API_KEY`, optional `RIME_MODEL` — do **not** set global
  `RIME_SPEAKER` for this bilingual case
- **CI:** commented `:5091`

### 13. Soniox ASR — `test01_20s_soniox.json`

- **Dest:** `sip:12345_sonioxASR_googleTTS_deepl@127.0.0.1:5060`
- **Secrets:** `SONIOX_API_KEY`, optional `SONIOX_MODEL`, `SONIOX_WS_URL`
- **CI:** commented `:5092`

### 14. ElevenLabs streaming TTS — `test01_20s_elevenlabs_stream.json`

- **Dest:** `sip:12345_elevenlabsTTS_stream@127.0.0.1:5060`
- **Secrets:** `ELEVENLABS_API_KEY`, `ELEVENLABS_VOICE_ID`, optional `ELEVENLABS_MODEL`
- **CI:** commented `:5093`

### 15. Soniox streaming TTS — `test01_20s_soniox_stream.json`

- **Dest:** `sip:12345_sonioxTTS_stream@127.0.0.1:5060`
- **Secrets:** shared `SONIOX_API_KEY`; optional TTS model/voice/WS URL
- **CI:** commented `:5094`

### 16. Inworld streaming TTS — `test01_20s_inworld_stream.json`

- **Dest:** `sip:12345_inworldTTS_stream@127.0.0.1:5060`
- **Secrets:** `INWORLD_API_KEY` (bracket if value contains `=`),
  `INWORLD_VOICE_ID`, optional `INWORLD_MODEL`
- **CI:** commented `:5095`

## Streaming profiles without dedicated e2e

No-DB load profiles with `PlayOnReceived: true` also exist for Google
(`*_google_stream`), AWS Polly (`*_aws_stream`), Microsoft
(`*_microsoft_stream`), and Murf (`EN-US_murf_stream`). No AutomatedSIP cases
yet.

## Adding a suite entry

1. WAV → `test_files/`
2. Template → `AutomatedSIP/twoway/`
3. Append backgrounded `gotestsum` + unique `-listen` / `-out` / junit name in
   `CICD_Testing/run_e2e_tests.sh`
4. `wait $PIDn || FAIL=1`
5. Mirror in `runtest_parallel.sh` if local parity is desired
6. Update this file + `CICD_Testing/E2E_TESTS.md`

## Audio inventory (`test_files/`)

| File | Used by |
|------|---------|
| `test01_20s.wav` | Tests 1, 5, 6, most streaming |
| `test_glossary.wav` | Test 2 |
| `IgnoreTag.wav` | Test 3 |
| `DLP.wav` | Test 4 |
| `E2E-Google-ASR-5-min-audio.wav` | Test 7 |
| `test_numbers.wav` | Test 8 (Numbers) |
