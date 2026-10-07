---
ticket: W-029
prompt: Implement W-029
branch: warp/W-029-FQA-270
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:52
---
# W-029 — Recording service: Playwright video, desktop ffmpeg capture, WebVTT chapters

## Goal
`pkg/lib/recording` records a run (browser, desktop or voice), keeps chapter marks for every acceptance criterion and step, and on `Finish` uploads `run.webm` and `chapters.vtt` through `ports.Evidence`, inserts the `qa_recordings` row and links the recording in the run bundle. It is the real implementation of `ports.Recording`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestRecording_AC1_browserClipsConcatWithChapters` | `go test ./pkg/lib/recording/... -run AC1` | pass |
| AC-2 | `TestRecording_AC2_desktopXvfbCapture` (build tag `integration`) | `go test -tags integration ./pkg/lib/recording/... -run AC2` | pass |
| AC-3 | `TestRecording_AC3_disabledProducesNothing` | `go test ./pkg/lib/recording/... -run AC3` | pass |
| AC-4 | `TestRecording_AC4_capTruncatesAndUploads` (+ real capture variant under `integration`) | `go test ./pkg/lib/recording/... -run AC4` | pass |
| AC-5 | `TestRecording_AC5_*` (WebVTT golden, upload and link, cap) and the integration suite | `go test -tags integration ./pkg/lib/recording/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/recording/` — the package.
- `skills/screen-recording/` — skill folder (`skill.yaml`, `SKILL.md`, templates, selftest, CHANGELOG).
- `docs/technical/worker/recording-service.md` — technical page.
- `tasks/W-029/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan.
- [x] 2. Types, config, clock, WebVTT writer + golden.
- [x] 3. Media (ffprobe, concat, waveform) and desktop capture (Xvfb + ffmpeg, per-OS args).
- [x] 4. Session: state machine, marks, browser clips, voice audio, cap, upload, store, bundle link.
- [x] 5. Skill folder.
- [x] 6. Docs page.
- [x] 7. Verify, RESULT.json, PR.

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
- AC-1: `go test ./pkg/lib/recording/... -run AC1` pass (fake media: join order, cue offsets per clip, qa_recordings row, bundle event). Integration: three live-written webm clips (800x600, 1280x720, 640x480; no duration header) joined; ffprobe shows a video stream of about 4.6 s; `chapters.vtt` has 3 cues for AC-1..AC-3, increasing, inside the video; `qa_recordings` row read back under tenant claims: kind browser, duration_ms > 0, keys and bytes match.
- AC-2: `go test -tags integration ./pkg/lib/recording/... -run AC2` pass: 10 s Xvfb session with `xmessage` windows and `xsetroot` colours; ffprobe: one video stream, 1280x800, duration within 1.5 s of 10 s; Xvfb and ffmpeg exited after `Finish`.
- AC-3: `-run AC3` pass: no process, no ffmpeg/ffprobe call, no evidence, row, bundle event or temp file; note `recording_disabled`.
- AC-4: `-run AC4` pass: fake clock to 60 min stops the capture once, late mark dropped, upload and note `recording_truncated`; browser and voice cut with `-t`. Integration: 2 s cap on a real capture gives a video of about 2 s.
- AC-5: `go test -tags integration ./pkg/lib/recording/...` pass: 53 tests, none skipped (ffmpeg 6.1.1, Xvfb, Postgres 16.4 with `make schema` applied); also with `-race`. Golden file `testdata/chapters.golden.vtt` was written by hand before the first run.
- Gates: `make fmt-check vet forbidden` exit 0; `golangci-lint run ./pkg/lib/recording/...` (with and without `-tags integration`) clean; `go test -race -count=1 ./pkg/... ./cmd/...` pass; `go run ./cmd/docs-check` ok; `gitleaks git --log-opts=origin/main..HEAD` no leaks; `git diff --stat origin/main -- go.mod go.sum` empty; `sh skills/screen-recording/selftest/selftest.sh` ok; `skill.yaml` validates against `schemas/skill.json`. No process left behind (`pgrep Xvfb ffmpeg` empty). `make check` also runs MkDocs through Docker and the frontend gates, which this ticket does not touch; the Go, forbidden, docs-check and gitleaks parts were run directly.
- Behaviour diff vs `origin/main`: none; the package, skill folder and page are new.

## Review
Self-review of the full diff: everything is inside the lock units; no module added; no secret or video bytes in logs; errors carry the file or tool name; every temp dir is removed on success, failure and `Abort`; process stop is idempotent so the cap timer and `Finish` can both stop a capture; marks never fail a run (late marks are dropped and counted). Simpler alternative considered and rejected: running ffmpeg through `ports.Session.Exec` (synchronous, cannot hold a background capture).
