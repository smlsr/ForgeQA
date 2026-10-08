---
title: WAV authoring for twoway
ticket: V-003
audience: technical
related: [P-018, V-001, V-002, V-004, V-005]
updated: 2026-10-06
---
# WAV authoring for twoway

`pkg/lib/voice/mixer` turns a voice scenario and the audio of each turn into the one WAV file that `twoway` plays. In that file each channel is one party of the call, so the placement of the turns, the codec, the DTMF tones and the lead-in decide whether the call behaves like a real conversation. A wrong WAV makes every later assertion meaningless. The package also reads such a file back (`Analyze`) so tests and the studio can check what was authored.

## How it works

```mermaid
flowchart LR
  sc[VoiceScenario] --> build
  clips[clip per turn<br/>from the TTS port] --> build
  route[route greetingLeadInMs] -.-> build
  subgraph build [mixer.Build]
    direction TB
    place[place turns<br/>lead-in, gap, startMs, overlap<br/>start rounded up to 20 ms] --> norm[one gain per channel<br/>speech at -20 dBFS RMS]
    norm --> sum[add clips and DTMF<br/>on the party's channel<br/>clipping guard]
    sum --> codec{codec}
    codec -->|pcmu| mu[mu-law encode and decode]
    codec -->|pcm16| keep[unchanged]
    mu --> wav[stereo 16-bit 8 kHz RIFF]
    keep --> wav
  end
  build --> out[WAV, timeline,<br/>audioLength, audioPackets]
  out --> store[Store as test_files/name.wav<br/>in run evidence]
  out --> compiler[template compiler V-004]
  out --> analyze[Analyze: RMS, silence, DTMF]
```

**Placement.** Turns are laid out in scenario order. The first turn starts at the lead-in. Every later turn starts after everything placed so far plus its `gapMs` (600 ms when unset), unless it names a `startMs` or is an overlap. Every start is rounded up to a multiple of 20 ms (160 samples) so a turn begins on an RTP packet boundary. A turn is its clip followed by its DTMF digits. Its `endMs` is the end of the last digit's silent half.

**Lead-in.** `audio.leadInMs`, else the route's `greetingLeadInMs` (passed as `WithRouteLeadIn`), else 3000 ms. No turn starts before it, so the call has time to set up and the route can play its greeting.

**Overlap.** A turn with `overlap: true` and a `startMs` starts there. Without a `startMs` it starts at the midpoint of the previous turn. Overlapping audio is added sample by sample. A turn that names a `startMs` before the audio already placed ends, without `overlap`, is rejected with `ErrInvalid`: the scenario would overlap by accident.

**Loudness.** The clips of each channel get one gain so their RMS is -20 dBFS (full scale is 32768). One gain per channel keeps the relative level of the turns on that channel. DTMF is added after that, so its level is fixed.

**DTMF.** Each digit is the dual tone of the keypad, 100 ms on and 100 ms off, with each of the two tones at a quarter of full scale (peak -6 dBFS). Digits `0-9 A-D * #` are valid and are sent in band on the channel of the turn's party. RFC 2833 is not produced; the flag for it comes later.

**Clipping guard.** If the sum on a channel passes 32000, the whole channel is scaled so its peak is 32000. This never triggers for one clip per channel at -20 dBFS; it protects overlapping turns of one party and spiky clips.

**Codec.** `pcmu` (the default) sends every sample through G.711 mu-law encode and decode, so the file carries what a telephone line would. `pcm16` leaves the samples alone. The timeline and length do not depend on the codec.

**Length.** `samples = end of the last turn + hangupOffsetMs`, per channel. `audioPackets = ceil(samples / 160)`, `audioLength = samples / 8000` seconds. The file is not padded to a whole packet.

**Analyze.** `Analyze(wav)` returns, per channel, RMS, peak, the first non-zero sample and the silent stretches (20 ms frames under -50 dBFS). It also finds DTMF digits with a Goertzel detector: 40 ms blocks every 20 ms; a block is a digit when one row tone and one column tone carry at least 80 % of its energy and no other keypad tone is above a tenth of that; two adjacent blocks make a digit. Times are therefore on a 20 ms grid. Speech, single tones and noise are not reported as digits.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `Build(ctx, scenario, clips map[int]Clip, opts ...Option) (WAV, []TimelineEntry, error)` | `clips` is keyed by turn index. A turn with DTMF may have no clip. `Clip` is `common.AudioClip`: `wav-pcm16`, mono or stereo, any rate; it is converted to mono 8 kHz (channels averaged, linear resampling). |
| Go | `WAV{Bytes, DurationMs, Samples, Packets, ChannelMap}` | `AudioLengthSec()` and `Meta(filename)` give the template fields and the `common.WavMeta` for the compiler. |
| Go | `TimelineEntry{TurnIdx, Party, StartMs, EndMs, DTMF}` | One per turn, in scenario order. |
| Go | `WithRouteLeadIn(ms)` | The route's `greetingLeadInMs`. |
| Go | `Analyze(wav) (Analysis, error)` | `Analysis.RMSdBFS(channel, fromMs, toMs)`, `DigitsIn(channel, fromMs, toMs)`, `Digits(channel)`, `Channels[]`, `DTMF[]`. |
| Go | `FileName(name)`, `Store(ctx, evidence, run, name, wav)` | Writes `test_files/<name>.wav` as run evidence of kind `wav`. |
| Go | `Port{RouteLeadInMs}` | Implements `ports.Mixer`: clip `i` of the slice is turn `i`; returns an `AudioClip` of the stereo WAV. Passes `portstest.MixerSuite`. |

## Data

No tables and no wire format of its own. The WAV is RIFF, PCM (format 1), 2 channels, 8000 Hz, 16 bit little endian, a 44-byte header and interleaved left and right samples.

| Scenario field | Used as | Default |
|---|---|---|
| `audio.channels.caller`, `.agent` | channel of each party (`L` or `R`); they must differ | caller `L`, agent `R` |
| `audio.codec` | `pcmu` or `pcm16` | `pcmu` |
| `audio.sampleRate` | must be 8000 or unset | 8000 |
| `audio.leadInMs` | lead-in | route value, else 3000 |
| `audio.hangupOffsetMs` | silence after the last turn | 0 |
| `turns[].party` | `caller` or `agent` | required |
| `turns[].startMs` | absolute start, raised to the lead-in | sequential |
| `turns[].gapMs` | silence before the turn | 600 (0 means unset) |
| `turns[].overlap` | allow overlap with earlier audio | false |
| `turns[].dtmf` | digits after the clip | none |

The default channel mapping (caller on left, agent on right) is a project setting that is recorded in MEMORY `voice` once the team confirms it.

## Configuration

No configuration keys and no environment variables. The package limits one call to 10 minutes (`MaxDurationMs`).

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| No turns, unknown party, a turn without a clip or digits, a clip for a turn that does not exist | `Build` returns `ports.ErrInvalid` before it allocates any audio | The error text names the turn |
| Clip is not 16-bit PCM WAV | `ErrInvalid` naming the turn | `clip format ... is not wav-pcm16` or the WAV problem |
| Sample rate other than 8000, codec other than `pcmu` or `pcm16`, both parties on one channel | `ErrInvalid` | The error names the field |
| Turn starts before earlier audio ends and `overlap` is not set | `ErrInvalid` | The error names both times |
| Call longer than 10 minutes | `ErrInvalid` | The error names the limit |
| Context cancelled | `Build` stops between turns and returns the context error | `context canceled` |
| `Analyze` gets mono, non-8 kHz or non-16-bit audio | `ErrInvalid` | The error names the format found |

## Observability

The package logs nothing and starts no spans; it is a pure function of its input. The caller (the voice stage) records the authored length, packet count and the evidence key of the WAV.

## Run and test locally

```bash
go test ./pkg/lib/voice/mixer/...            # every test, including the golden WAV header
go test ./pkg/lib/voice/mixer/... -run AC2   # one acceptance criterion
go test ./pkg/lib/voice/mixer/... -cover
```

Author a WAV from the mock TTS in a test:

```go
clips := map[int]mixer.Clip{}
for i, turn := range scenario.Turns {
    clips[i], _ = fakes.NewSynthesizer().Synthesize(ctx, common.SynthRequest{Text: turn.Text, Language: turn.Lang})
}
wav, timeline, err := mixer.Build(ctx, scenario, clips, mixer.WithRouteLeadIn(route.GreetingLeadInMs))
analysis, _ := mixer.Analyze(wav.Bytes)
fmt.Println(analysis.Digits("L"), wav.Packets, wav.AudioLengthSec())
```
