---
title: Recording service
ticket: W-029
audience: technical
related: [P-017, P-018, V-007]
updated: 2026-10-07
---
# Recording service

`pkg/lib/recording` records a run as `run.webm` plus `chapters.vtt`. A reviewer in the manual queue watches the video and jumps to the step that proves an acceptance criterion. Stage S09 drives it: it starts a session before a suite, marks suite, test and step boundaries, and finishes the session when the suite ends. `*recording.Session` implements `ports.Recording`.

Three kinds exist. They differ only in where the video comes from.

| Kind | Source of `run.webm` | Used for |
|---|---|---|
| `browser` | The per-test videos the `playwright-ui` runner writes, joined in the order the tests finished | UI suites |
| `desktop` | `Xvfb` at 1280x800 and `ffmpeg -f x11grab` at 15 fps; `avfoundation` or `gdigrab` in host mode | Desktop tooling in the sandbox |
| `voice` | The `in` and `out` WAV files of a call, as one audio track (caller left, callee right) under a `showwaves` waveform video | Voice studio and twoway runs |

## How it works

```mermaid
sequenceDiagram
  participant S09
  participant Rec as recording.Session
  participant Tools as ffmpeg / Xvfb
  participant Ev as ports.Evidence
  participant DB as qa_recordings
  participant B as run bundle
  S09->>Rec: Start(kind)
  Rec->>Tools: desktop: start Xvfb and x11grab
  Rec-->>S09: browser: Env() = video and trace on
  loop suite, test, step
    S09->>Rec: Mark(label, acId, stepId)
  end
  S09->>Rec: browser: AddClip(testId, video.webm) per test
  S09->>Rec: Finish()
  Rec->>Tools: stop capture, or concat clips, or draw waveform
  Rec->>Ev: Save run.webm, chapters.vtt, per-test clips
  Rec->>DB: insert row (kind, keys, duration_ms, bytes)
  Rec->>B: AppendEvent recording.linked
  Rec-->>S09: common.Recording
```

**States.** `Start` once, then `Mark` any number of times, then `Finish` once. `Mark` or `Finish` before `Start` returns `ErrInvalidState`; `Start` twice returns `ErrInvalidState`; any call after `Finish` returns `ErrClosed`. `Abort` ends a session without producing anything and removes its files; use it when the run fails before `Finish`.

**Chapters.** `Mark(label, acId, stepId)` stores the time of the call. `Finish` turns the marks into WebVTT cues: sorted by time, strictly increasing start times, each cue ending where the next begins and the last at the end of the video, never past it. Cue text is `AC-2 · step 3 · <label>`; a bare step id gets the word "step", empty parts are left out. `<`, `>` and `&` are escaped and newlines become spaces, so a label can never break a cue. `MarkAt(offset, ...)` places a chapter at an explicit time, for sources that know their own timeline, such as a voice replay.

**Browser timeline.** Playwright writes one video per test, so `run.webm` has no gaps between tests while the run has. A mark therefore belongs to the first clip attached at or after the mark. Its cue starts at that clip's offset in `run.webm` plus the time since the clip started, clamped to the clip. A clip starts at `Clip.StartedAt`, or when the previous clip was attached. A mark after the last clip sits at the end of the video.

**Joining clips.** ffmpeg's `concat` filter scales every clip onto one canvas (1280x800, 15 fps, padded) and encodes VP8, so clips of different sizes still join. Clip durations come from `ffprobe`; a webm written live has no duration in its header, so the file is decoded once and the last timestamp is used.

**Desktop capture.** `Xvfb` starts first, then `ffmpeg`. ffmpeg exits at once while the display is not up, so it is started again (up to 20 times, 300 ms apart) until it stays up. If Xvfb itself exits, `Start` fails with its message. `Finish` ends ffmpeg with `q` on stdin (SIGINT after 10 s, kill after another 10 s), which writes the end of the file, and only then ends Xvfb. A process that had to be killed is an error.

**Cap.** `MaxDuration` is 60 minutes. A desktop capture stops at the cap through a timer; later marks are dropped and counted in `Report.DroppedMarks`. A browser or voice recording longer than the cap is cut to it with ffmpeg `-t`; marks past the cut are dropped. In every case the artifact is uploaded and `Report.Notes` holds `recording_truncated`, which the bundle event also carries.

**Disabled.** With `Config.Enabled` false, `Start` starts nothing, `Mark` and `AddClip` do nothing, `Env()` is empty, and `Finish` returns a zero `common.Recording` with `Report.Notes = ["recording_disabled"]`. S09 puts that in the plan. No ffmpeg process, no file, no evidence, no row.

**Upload and link.** `Finish` saves `recording/run.webm` (kind `video`), `recording/chapters.vtt` (kind `chapters`, only when chapters are on) and `recording/clips/<test>.webm` per test through `ports.Evidence.Save`, inserts the `qa_recordings` row, and appends one `recording.linked` event to the bundle (`recordingId`, `kind`, `objectKey`, `chaptersKey`, `durationMs`, `chapterCount`, `notes`, `clips`). `Report.ClipKeys()` maps a test id to its clip key; S09 stores it in `TestResult.evidence`. The files sit under the run's evidence prefix, so they are part of the run bundle.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `recording.New(Options) (*Session, error)` | `Options`: `Run`, `Config`, `Evidence`, `Store`, optional `Bundle`, `Media`, `Launcher`, `Clock`, `WorkDir`. Enabled sessions need `Run`, `Evidence` and `Store`. |
| Port | `*Session` as `ports.Recording` | `Start(kind)`, `Mark(label, ac, step)`, `Finish() common.Recording`. |
| Go | `Session.Env()`, `OutputDir()` | Browser only: the variables that tell the runner to record. |
| Go | `Session.AddClip(Clip)`, `ClipsFromDir(dir)` | Attach per-test videos. `ClipsFromDir` lists `<dir>/<test>/video.webm` oldest first. |
| Go | `Session.SetAudio(in, out)` | Voice only. |
| Go | `Session.MarkAt`, `Session.Abort`, `Session.Report()` | Explicit chapter time, cleanup, and the notes, clip refs and cues of a finished session. |
| Go | `recording.ConfigFrom(surface, *common.RecordingConfig)` | Builds `Config` from `qa.yaml`. |
| Go | `Store`, `DBStore`, `MemoryStore` | `DBStore` writes `qa_recordings` through `db.WithSystem`, so row level security applies. |
| Go | `Media`, `FFmpeg`, `Launcher`, `ExecLauncher` | The seams to ffmpeg, ffprobe and the capture processes. |

`common.Recording` has no notes field and `pkg/common` belongs to another ticket, so notes, clip refs and cues come from `Report()`, not from the port's return value.

**Runner environment (browser).** `Env()` returns `FORGE_QA_RECORDING=on`, `FORGE_QA_RECORD_VIDEO=on`, `FORGE_QA_RECORD_TRACE=on` and `FORGE_QA_RECORD_DIR=<dir>`. The skill's `templates/playwright.recording.ts.tmpl` turns them into Playwright's `video: "on"`, `trace: "on"` and `outputDir`. S09 reads `@ac` annotations (`skills/screen-recording/templates/ac-steps.ts.tmpl`) and calls `Mark` at suite and test boundaries and at each named step.

## Data

One row per recording in `qa_recordings` (`run_id`, `kind`, `object_key`, `chapters_key`, `duration_ms`, `bytes`). The table and its row level security policy exist since migration 004 and 005; this ticket adds no migration. `duration_ms` is the length of `run.webm` as ffprobe reads it.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `recording.enabled` | true for `forgeqa`, `ui` and `voice` projects, false otherwise | project | no |
| `recording.chapters` | same as `enabled` | project | no |
| Maximum duration | 60 minutes (`Config.MaxDuration`) | code default | no |
| Desktop size and rate | 1280x800, 15 fps (`Config.Width`, `Height`, `FPS`) | code default | no |
| X display | `:99` (`Config.Display`) | code default | no |

`recording.enabled` and `recording.chapters` already exist in `CONFIG-KEYS.md`; this ticket adds none. `common.RecordingConfig.Enabled` is a plain boolean, so a project with a `recording` block takes its values as they are, and a project without one takes the surface default.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| ffmpeg, ffprobe or Xvfb missing | `Start` (desktop) or `Finish` returns the exec error | `recording: start Xvfb: ...` or `recording: ffprobe <file>: ...` |
| Display does not come up | `Start` fails after 20 attempts, Xvfb is stopped | `recording: ffmpeg could not capture :99: <ffmpeg stderr>` |
| Xvfb exits (display in use) | `Start` fails at once | `recording: Xvfb :99 exited: <stderr>` |
| Browser recording with no clip, or a clip with no video stream | `Finish` returns `ErrInvalid`, nothing is uploaded | `a browser recording needs at least one clip` |
| Voice recording with no audio | `Finish` returns `ErrInvalid` | `a voice recording needs audio: call SetAudio` |
| Object store upload fails | `Finish` returns the error, no row is inserted, the temporary files are removed | `recording: upload recording/run.webm: ...` |
| Session reaches the cap | Capture stops, artifact uploaded | note `recording_truncated` |
| Run fails before `Finish` | The caller calls `Abort`: capture stopped, files removed | none |
| Recording disabled | Nothing starts | note `recording_disabled` |

## Observability

One log line per finished recording (zerolog, request fields from the context): `kind`, `duration_ms`, `cues`, `clips`, `truncated`. No span and no metric: S09 owns the stage span and reads the notes from `Report()`. Marks, file names and video bytes are never logged. Videos are evidence and follow the evidence TTL (`evidence.ttlDays`); do not put secrets on screen in a recorded flow.

## Run and test locally

```bash
go test ./pkg/lib/recording/...
go test -tags integration ./pkg/lib/recording/...
sh skills/screen-recording/selftest/selftest.sh
```

The unit tests use fake ffmpeg, a fake process launcher and a fake clock, and cover chapters (a golden `testdata/chapters.golden.vtt`), the three kinds, the cap, the disabled path and the state machine. The `integration` tag adds the tests that run real ffmpeg, Xvfb and Postgres: browser clips of three sizes joined and stored in `qa_recordings`, a 10 second `x11grab` capture with windows drawn by `xmessage` and `xsetroot`, a capture cut at a 2 second cap, a voice waveform, and tenant isolation of `DBStore`. A test whose tool is missing is skipped. The Postgres tests need `make compose-up schema`.
