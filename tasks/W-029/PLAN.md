---
ticket: W-029
prompt: Implement W-029
branch: warp/W-029-FQA-270
status: planning             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:35
---
# W-029 — Recording service: Playwright video, desktop ffmpeg capture, WebVTT chapters

## Goal
`pkg/lib/recording` records a run (browser, desktop or voice), keeps chapter marks for every acceptance criterion and step, and on `Finish` uploads `run.webm` and `chapters.vtt` through `ports.Evidence`, inserts the `qa_recordings` row and links the recording in the run bundle. It is the real implementation of `ports.Recording`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestRecording_AC1_browserClipsConcatWithChapters` | `go test ./pkg/lib/recording/... -run AC1` | todo |
| AC-2 | `TestRecording_AC2_desktopXvfbCapture` (build tag `integration`) | `go test -tags integration ./pkg/lib/recording/... -run AC2` | todo |
| AC-3 | `TestRecording_AC3_disabledProducesNothing` | `go test ./pkg/lib/recording/... -run AC3` | todo |
| AC-4 | `TestRecording_AC4_capTruncatesAndUploads` (+ real capture variant under `integration`) | `go test ./pkg/lib/recording/... -run AC4` | todo |
| AC-5 | `TestRecording_AC5_*` (WebVTT golden, upload and link, cap) and the integration suite | `go test -tags integration ./pkg/lib/recording/...` | todo |

## Files (all inside my lock units)
- `pkg/lib/recording/` — the package.
- `skills/screen-recording/` — skill folder (`skill.yaml`, `SKILL.md`, templates, selftest, CHANGELOG).
- `docs/technical/worker/recording-service.md` — technical page.
- `tasks/W-029/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan.
- [ ] 2. Types, config, clock, WebVTT writer + golden.
- [ ] 3. Media (ffprobe, concat, waveform) and desktop capture (Xvfb + ffmpeg, per-OS args).
- [ ] 4. Session: state machine, marks, browser clips, voice audio, cap, upload, store, bundle link.
- [ ] 5. Skill folder.
- [ ] 6. Docs page.
- [ ] 7. Verify, RESULT.json, PR.

## Decisions
- **No new Go module.** Everything uses the standard library, ffmpeg and ffprobe as processes, and modules already in `go.mod` (GORM via `pkg/lib/db`).
- **The recorder runs where the tools run.** `Session` starts Xvfb and ffmpeg as local processes (`Launcher` interface, `exec` implementation). The skill image has them, and the skill's command runs the recorder inside the sandbox image. It does not go through `ports.Session.Exec`, which is synchronous and cannot hold a background capture.
- **`ports.Recording` is implemented by `*Session`.** `Finish` returns `common.Recording` (the port's shape). Notes (`recording_truncated`, `recording_disabled`), per-test clip artifacts and artifact refs come from `Session.Report()`, because `common.Recording` has no notes field and `pkg/common` is outside the lock units.
- **Browser timeline.** Playwright writes one video per test, so the concatenated `run.webm` has no gaps. A mark belongs to the first clip attached at or after the mark time; its cue time is that clip's offset in `run.webm` plus the mark's offset inside the clip (clamped to the clip). Clip durations come from ffprobe (decode fallback when a Playwright webm has no duration header).
- **Recording config.** `common.RecordingConfig.Enabled` is a plain bool, so "unset" cannot be told from false. A project without a `recording` block takes the surface default (on for `forgeqa`, `ui`, `voice`; off otherwise); a block present means `enabled` is its value.
- **Cap.** `MaxDuration` defaults to 60 minutes. A clock timer stops a desktop capture at the cap; browser and voice output is trimmed with `-t`. Marks beyond the cap are dropped. The result carries `recording_truncated` and the artifact is uploaded.
- **Disabled.** `Start` with recording off launches nothing; `Finish` returns a zero `common.Recording`, uploads nothing and reports `recording_disabled`.
- **Conformance suite.** `portstest.RecordingSuite` starts with kind `video`, which is not a `qa_recordings` kind; it is not run against this implementation. The same state-machine cases are tested with real kinds.
- **Docker-based AC-2.** The integration test runs Xvfb and ffmpeg on the runner (both installed); there is no skill image with ffmpeg in this repo yet (K-ticket).

## Blockers
- None.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
