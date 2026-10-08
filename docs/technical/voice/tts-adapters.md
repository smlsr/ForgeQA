---
title: TTS adapters
ticket: V-002
audience: technical
related: [P-018]
updated: 2026-10-06
---
# TTS adapters

`pkg/lib/voice/tts` turns scenario text into speech. One `Synthesizer` interface sits in front of four vendors (Google Text-to-Speech, Deepgram Aura, Azure Speech and a mock), and an `Engine` gives all of them the same voice selection, clip cache, retries, 8 kHz conversion, work-ledger entry and log hygiene. The voice pipeline calls it once per scenario turn; the mixer that builds the stereo WAV reads the clips. The WAV codec and the sample-rate converter live next door in `pkg/lib/voice/audio`.

## How it works

```mermaid
sequenceDiagram
  participant S as scenario writer
  participant E as tts.Engine
  participant C as voices.yaml catalog
  participant O as object store
  participant V as vendor adapter
  participant L as work ledger
  S->>E: Synthesize(Request{Text, Lang, Party})
  E->>C: Select(vendor, lang, party)
  C-->>E: voice, locale, fallback?
  E->>O: Get qa/{tenant}/{project}/voice/tts-cache/{sha256}.wav
  alt cache hit
    O-->>E: vendor-rate WAV
  else miss
    loop up to 4 attempts, backoff on 429 and 5xx
      E->>V: Synthesize(BackendRequest)
      V-->>E: PCM16 mono at the vendor rate
    end
    E->>O: Put vendor-rate WAV
    E->>L: Append(kind tts, characters, cost)
  end
  E->>E: audio.Resample to 8 kHz
  E-->>S: Clip{PCM, 8000 Hz, DurationMs, Voice, Metadata}
```

Steps, in order:

1. **Validate.** Text or SSML is required, the language is required and the party is `caller` (default) or `agent`.
2. **Select the voice.** An explicit `Request.Voice` wins. Otherwise `Catalog.Select` looks for the full tag (`es-ES`), then the base language (`es`), then `*`. A broader match sets `Clip.Metadata["voice_fallback"]` to the key that answered, so `fr-CA` records `fr`. No match is `ErrNoVoice`. The locale sent to the vendor is read from the voice name (`es-ES-Neural2-A` gives `es-ES`), so a fallback voice never carries the wrong language code.
3. **Cache.** The key is `sha256(vendor|voice|lang|text|ssml)` under `qa/{tenant}/{project}/voice/tts-cache/`. The stored object is the vendor-rate PCM16 WAV, so a hit costs no vendor call and the key matches the contract exactly. A cache read or write failure is logged and never stops a synthesis; an unreadable entry is treated as a miss and rewritten.
4. **Call the vendor** through `pkg/util/retry`: four attempts, 500 ms base delay doubling each time, jitter, and a `Retry-After` header raises the wait. 429 and 5xx retry; other 4xx do not. After the last attempt the error wraps `ErrRateLimited` (429) or `ErrVendor` (5xx, transport).
5. **Resample** to 8 kHz mono (`Config.TargetRate`) with a Kaiser-windowed sinc low-pass at the lower Nyquist frequency, so 24 kHz speech is band-limited before it is decimated. Duration is preserved to one sample.
6. **Ledger.** One `common.LedgerEntry` of kind `tts` per vendor call: `TokensIn` holds the billable characters (the entry has no character field), `CostUsdMicros` is characters times `usdPerMillionChars` from `voices.yaml` (one USD per million characters is one micro per character), `Model` is the vendor and `RunID` comes from the request. A cache hit writes nothing because it costs nothing.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go interface | `tts.Synthesizer` | `Synthesize(ctx, Request) (Clip, error)` |
| Go type | `tts.Engine` | `tts.New(Config)`; selection, cache, retry, resample, ledger |
| Go interface | `tts.Backend` | one vendor attempt; `tts.NewBackend(vendor, BackendOptions)` builds `google`, `deepgram`, `azure` or `mock` |
| Go type | `tts.Catalog` | `DefaultCatalog()`, `ParseCatalog`, `Override`, `Select`, `CostMicros` |
| Go func | `audio.Resample`, `audio.ResamplePCM16` | windowed-sinc rate conversion |
| Go func | `audio.EncodeWAV`, `audio.DecodeWAV`, `audio.DownmixMono` | PCM16 WAV codec |
| Port | `ports.ObjectStore`, `ports.LedgerSink`, `ports.SecretResolver` | consumed through the fakes in tests |

`Clip` holds mono PCM16 little-endian bytes, `SampleRate`, `DurationMs`, `Vendor`, `Voice`, `Lang`, `Characters`, `CacheHit` and `Metadata`. `Clip.WAV()` wraps the bytes in a WAV header for the mixer.

### Vendors

| Vendor | Endpoint | Credential | Audio |
|---|---|---|---|
| `google` | `POST /v1/text:synthesize` on `texttospeech.googleapis.com` | API key in `X-Goog-Api-Key`, or an OAuth access token (`ya29.` prefix) as Bearer | `LINEAR16` WAV in `audioContent` (base64) |
| `deepgram` | `POST /v1/speak?model=<voice>&encoding=linear16&container=wav&sample_rate=24000` | `Authorization: Token <key>` | WAV; SSML is stripped to text because Aura has none |
| `azure` | `POST /cognitiveservices/v1` on `<region>.tts.speech.microsoft.com` | `Ocp-Apim-Subscription-Key` | `riff-24khz-16bit-mono-pcm`; plain text is escaped and wrapped in `<speak><voice>`, a full `<speak>` document is sent as written |
| `mock` | none | none | one sine tone per character at 16 kHz, 50 ms each; spaces are silence |

The mock picks each tone from the character and the voice name, so the caller and the agent sound different and the same request always gives the same bytes. Tones stay at least 40 Hz away from every DTMF row and column. With `MockConfig.Espeak` set and `espeak-ng` on `PATH` the mock speaks with espeak-ng instead (text goes in on stdin); without the binary it falls back to tones. It is off by default so CI and a laptop produce identical clips.

## Data

`voices.yaml` is compiled into the package (`go:embed`) and has two sections.

```yaml
pricing:
  google: {usdPerMillionChars: 16}
voices:
  google:
    es-ES: {caller: es-ES-Neural2-A, agent: es-ES-Neural2-B}
    fr:    {caller: fr-FR-Neural2-A, agent: fr-FR-Neural2-B}
```

A project overrides entries with the same shape in its voice config: `Catalog.Override` merges field by field, so setting only `agent` for `fr-CA` keeps the default `caller` (through the `fr` entry). Cached clips live in the object store only; no table is involved.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_TTS_GOOGLE_CREDS_REF` | none | per process | reference only (for example `vault:qa/tts/google`) |
| `QA_TTS_DEEPGRAM_KEY_REF` | none | per process | reference only |
| `QA_TTS_AZURE_KEY_REF` | none | per process | reference only |

The value of each key is a secret reference. `NewBackend` reads it through `BackendOptions.Getenv` (or `KeyRef` directly) and resolves it with `ports.SecretResolver` on every call, so the key is never kept. The resolved value is also registered with `pkg/util/redact`. The Azure region defaults to `eastus` (`BackendOptions.Region`). Engine settings are fields of `tts.Config`: `TargetRate` (8000), `Retry` (4 attempts, 500 ms), `TenantID` and `ProjectID` (cache folder, required with a store), `Logger`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Vendor answers 429 | Retries with backoff, honouring `Retry-After`; four failures in a row end the call | `ErrRateLimited` |
| Vendor answers 5xx or the connection fails | Same retries | `ErrVendor` after the last attempt |
| Vendor answers another 4xx | No retry | `ErrRejected` with the status only |
| Vendor returns audio that is not a PCM16 WAV | Treated as a vendor failure | `ErrVendor` |
| No voice for the language | Nothing is called | `ErrNoVoice` naming vendor, language and party |
| Secret reference unknown | Nothing is called | wrapped `ports.ErrNotFound` naming the reference, never the value |
| Object store down or entry corrupt | The synthesis continues as a miss | warn line `tts cache read failed`, `tts cache write failed` or `tts cache entry unreadable` |
| Ledger down | The clip, already paid for, is returned | error line `tts ledger write failed` |
| Context cancelled | Stops at once, no further attempt | `context.Canceled` |

## Observability

The engine logs through the `zerolog.Logger` in `Config` (build it with `pkg/util/log`, which redacts every line). Each line carries `vendor`, `voice`, `lang`, `tenant_id` and `project_id`. At info it writes one line per call: `tts synthesized` with `characters`, `cache_hit` and `duration_ms`. The text is logged only at debug, in the `tts request` line, after `redact.String`. Errors never include the vendor response body (it can echo the text) or the request URL, and no line contains a credential. `TestTTS_AC5_logsLeakNeitherTextNorKey` and `TestTTS_AC5_errorsLeakNeitherTextNorKey` guard this.

## Run and test locally

```bash
go test ./pkg/lib/voice/tts/... ./pkg/lib/voice/audio/...
go test -race -cover ./pkg/lib/voice/...
```

The vendor adapters are tested against `httptest` servers, the cache against `ports/fakes.ObjectStore`, retries against `util/clock.Fake`. Nothing in the tests reaches a vendor.
