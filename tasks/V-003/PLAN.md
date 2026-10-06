---
ticket: V-003
prompt: Implement V-003
branch: warp/V-003-FQA-263
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:30
---
# V-003 — WAV authoring for twoway: stereo 8 kHz, channel mapping, μ-law, DTMF, lead-in

## Goal
`pkg/lib/voice/mixer` turns a `VoiceScenario` and its per-turn clips into the stereo 16-bit 8 kHz WAV that `twoway` plays, with the turn timeline, packet count and length the template needs, and `Analyze` reads such a WAV back (channel RMS, silence map, Goertzel DTMF).

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestMixer_AC1_fourTurnESENStereoLayout` | `go test ./pkg/lib/voice/mixer/... -run AC1` | todo |
| AC-2 | `TestMixer_AC2_dtmfDetectedInOrderOnCallerChannelOnly` | `go test ./pkg/lib/voice/mixer/... -run AC2` | todo |
| AC-3 | `TestMixer_AC3_pcmuQuantizesAndPcm16DoesNot` | `go test ./pkg/lib/voice/mixer/... -run AC3` | todo |
| AC-4 | `TestMixer_AC4_leadInAndOverlapWithoutClipping` | `go test ./pkg/lib/voice/mixer/... -run AC4` | todo |
| AC-5 | channel mapping, alignment, DTMF generation/detection, μ-law, lead-in, overlap, normalization, golden header (`TestMixer_AC5_*`) | `go test ./pkg/lib/voice/mixer/...` | todo |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/voice/mixer/` — `Build`, `Analyze`, μ-law, DTMF, WAV codec, evidence storing, `ports.Mixer` adapter, tests.
- `docs/technical/voice/wav-authoring-twoway.md` — technical page.
- `tasks/V-003/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan, branch.
- [ ] 2. WAV codec, μ-law, DTMF tones and Goertzel detector (unit tests first).
- [ ] 3. `Build`: validation, timeline, normalization, mixing, codec round trip.
- [ ] 4. `Analyze`, `FileName`/`Store`, `ports.Mixer` adapter + `MixerSuite`.
- [ ] 5. One test per AC plus the AC-5 coverage list.
- [ ] Docs: technical page `docs/technical/voice/wav-authoring-twoway.md`
- [ ] Verify: every AC command, `make check` (as far as the VM allows), self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
- Ticket `Build` returns `(WAV, []TimelineEntry, error)`; the ticket's "Timeline[]" is the slice. `clips` is `map[int]Clip` with `Clip = common.AudioClip` (wav-pcm16, any rate/channel count; converted to mono 8 kHz).
- The port `ports.Mixer` has a different shape (slice in, `AudioClip` out); `Port` adapts it and runs `portstest.MixerSuite`. Registration in a `cmd/*/wire.go` is left to the ticket that wires voice (not in this lock).
- Route `greetingLeadInMs` reaches `Build` as `WithRouteLeadIn(ms)`. Lead-in order: `audio.leadInMs`, route value, 3000. Every turn starts at or after the lead-in (the ticket only requires the first caller turn; applying it to all turns is the simplest rule that satisfies it).
- Codec unset → `pcmu` (telephony default). Channels unset → caller L, agent R. `audio.sampleRate` other than 8000 → `ErrInvalid`. Both parties on one channel → `ErrInvalid`.
- `gapMs` 0 means unset (JSON `omitempty`) → 600 ms; the first turn has no gap (it starts at the lead-in).
- `startMs > 0` is an absolute start; it is raised to the lead-in if earlier. Without `overlap` a start before the end of the placed audio is `ErrInvalid`. `overlap:true` without `startMs` starts at the midpoint of the previous turn.
- All starts are rounded up to a 20 ms (160-sample) boundary. A turn is clip, then its DTMF digits (100 ms on, 100 ms off each); its `endMs` is the end of the last digit's off period. A turn without a clip is allowed only when it has DTMF.
- Normalization: one gain per channel so the RMS of that channel's clips is −20 dBFS (reference 32768); DTMF is added after at −6 dBFS peak (two tones of 0.25 full scale). Channels are mixed additively; if the sum peaks above 32000 the channel is scaled down to 32000 (clipping guard).
- Total samples = end of last turn + `hangupOffsetMs`; `audioPackets = ceil(samples/160)`; the WAV is not padded.
- `Analyze` DTMF: 40 ms Goertzel blocks every 20 ms; a block is a digit when one row and one column tone carry at least 80 % of its energy and nothing else does; two or more adjacent blocks make an event. Time resolution is 20 ms.
- Evidence kind for the WAV is `wav`, name `test_files/<slug>.wav`.

## Blockers
- None.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
