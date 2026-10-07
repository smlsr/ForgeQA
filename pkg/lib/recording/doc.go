// Package recording implements ports.Recording: a video of one run with a
// WebVTT chapter for every acceptance criterion and step.
//
// A Session records one of three kinds. A browser recording collects the
// per-test videos the playwright-ui runner writes (Env tells the runner to turn
// video and trace on) and concatenates them, in order, into run.webm. A desktop
// recording starts a virtual display (Xvfb) and ffmpeg x11grab at 1280x800 and
// 15 fps; on a developer machine it uses avfoundation or gdigrab instead. A
// voice recording turns the in and out WAV files of a call into an audio track
// with a waveform video.
//
// Mark records a chapter at the current time. Finish writes chapters.vtt,
// uploads run.webm and the chapters through ports.Evidence, inserts the
// qa_recordings row through Store and links the files in the run bundle.
//
// A session stops at MaxDuration (60 minutes by default). The artifact is still
// uploaded and Report().Notes carries recording_truncated. With recording
// disabled nothing starts and nothing is uploaded; the note is recording_disabled.
//
// The package adds no Go module: ffmpeg, ffprobe and Xvfb are processes that the
// skill image provides.
package recording
