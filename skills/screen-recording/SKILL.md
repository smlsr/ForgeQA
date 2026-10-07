# screen-recording

A run-level video with chapters. A reviewer in the manual queue opens `run.webm`, clicks a chapter and lands on the step that proves an acceptance criterion. The recording is made by `pkg/lib/recording`, which S09 drives. This skill supplies the image tools, the Playwright switches and the annotations that put chapters on the video.

## When to use

- The run has UI routes (`playwright-ui`) or a voice call (`twoway-voice-e2e`): record it.
- A desktop tool runs in the sandbox with a virtual display: record the display.
- Never for a logger-only or API-only ticket. Applicability decides; do not add this skill by hand to such a plan.
- `recording.enabled: false` in `qa.yaml` switches it off. Then S09 produces no video and the plan says "recording disabled".

## Setup

The skill image needs `ffmpeg` (with libvpx and libopus), `ffprobe` and `Xvfb`. `selftest/selftest.sh --tools` checks them.

| Kind | What is recorded | How |
|---|---|---|
| `browser` | every test of a `playwright-ui` suite | the runner is started with `FORGE_QA_RECORDING=on`, `FORGE_QA_RECORD_VIDEO=on`, `FORGE_QA_RECORD_TRACE=on` and `FORGE_QA_RECORD_DIR`; the per-test videos are joined in order |
| `desktop` | a virtual display, 1280x800 at 15 fps | `Xvfb` plus `ffmpeg -f x11grab` (`avfoundation` or `gdigrab` in host mode) |
| `voice` | the in and out WAV files of a call | one audio track, caller left and callee right, drawn with `showwaves` |

Render `templates/playwright.recording.ts.tmpl` into the project's Playwright config so the runner reads those variables.

## Pattern

1. Annotate each test with the AC it proves, with `templates/ac-steps.ts.tmpl`. The annotation `@ac AC-2` is what S09 reads to call `Mark(label, "AC-2", stepId)`.
2. Mark at suite and test boundaries and at each named step. Marks cost nothing; a missing mark is a missing chapter.
3. Cue text is `AC-2 · step 3 · <action>`. Keep the action short and in the words of the test step.
4. A run past 60 minutes stops at the cap; the video is still uploaded and carries the note `recording_truncated`.

## What to assert

- `run.webm` exists, has a video stream and a duration above zero.
- `chapters.vtt` has at least one cue per annotated AC, with start times that only increase and stay inside the video.
- A `qa_recordings` row exists with the right kind.

## Anti-patterns

- Recording a run whose ticket has no UI or voice surface.
- Waiting with `waitForTimeout` to "give the video time". The video records what happens; a fixed sleep only makes it longer.
- Putting secrets, tokens or personal data on screen. The video is evidence; it is stored for the evidence TTL.
- Writing `chapters.vtt` by hand. Chapters come from marks only.

## Worked example (TypeScript)

See `examples/web-app.spec.ts`: three tests annotated AC-1 to AC-3 against the `web-app` fixture. After S09 the run bundle has `recording/run.webm` and `recording/chapters.vtt` with three cues.
