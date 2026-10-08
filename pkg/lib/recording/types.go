package recording

import (
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Recording kinds, the values of qa_recordings.kind.
const (
	KindBrowser = "browser"
	KindDesktop = "desktop"
	KindVoice   = "voice"
)

// Notes a Report can carry.
const (
	// NoteTruncated means the session reached MaxDuration and was cut there.
	NoteTruncated = "recording_truncated"
	// NoteDisabled means recording was off for the project and nothing was produced.
	NoteDisabled = "recording_disabled"
)

// Defaults.
const (
	DefaultMaxDuration = 60 * time.Minute
	DefaultWidth       = 1280
	DefaultHeight      = 800
	DefaultFPS         = 15
	DefaultDisplay     = ":99"
)

// Names of the files a recording writes, relative to the run's evidence prefix.
const (
	VideoName    = "recording/run.webm"
	ChaptersName = "recording/chapters.vtt"
	clipDir      = "recording/clips/"
)

// Evidence kinds of the artifacts a recording uploads.
const (
	EvidenceVideo    = "video"
	EvidenceChapters = "chapters"
)

// Environment variables Env sets for the playwright-ui runner. The skill's
// playwright config template reads them.
const (
	EnvRecording = "FORGE_QA_RECORDING"
	EnvVideo     = "FORGE_QA_RECORD_VIDEO"
	EnvTrace     = "FORGE_QA_RECORD_TRACE"
	EnvOutputDir = "FORGE_QA_RECORD_DIR"
)

// Config tunes one recording session.
type Config struct {
	// Enabled turns recording on. Off means Start launches nothing.
	Enabled bool
	// Chapters writes chapters.vtt and sets ChaptersKey.
	Chapters bool
	// MaxDuration caps the session. Zero means DefaultMaxDuration.
	MaxDuration time.Duration
	// Width, Height and FPS size the desktop capture and the voice waveform video.
	Width, Height, FPS int
	// Display is the X display of a desktop capture. Zero value means DefaultDisplay.
	Display string
	// HostMode captures the developer's own screen (avfoundation on macOS,
	// gdigrab on Windows, x11grab on the existing display on Linux) and starts no Xvfb.
	HostMode bool
}

func (c Config) withDefaults() Config {
	if c.MaxDuration <= 0 {
		c.MaxDuration = DefaultMaxDuration
	}
	if c.Width <= 0 {
		c.Width = DefaultWidth
	}
	if c.Height <= 0 {
		c.Height = DefaultHeight
	}
	if c.FPS <= 0 {
		c.FPS = DefaultFPS
	}
	if c.Display == "" {
		c.Display = DefaultDisplay
	}
	return c
}

// DefaultEnabled reports whether recording is on by default for a surface:
// the forgeqa, ui and voice kinds record, everything else does not.
func DefaultEnabled(surface string) bool {
	switch strings.ToLower(strings.TrimSpace(surface)) {
	case "forgeqa", "forge-qa", "ui", "voice":
		return true
	}
	return false
}

// ConfigFrom builds a Config from a project's qa.yaml recording block. A
// project with no block takes the surface default for both switches; a block
// that is present decides Enabled and Chapters itself.
func ConfigFrom(surface string, rc *common.RecordingConfig) Config {
	if rc == nil {
		on := DefaultEnabled(surface)
		return Config{Enabled: on, Chapters: on}
	}
	return Config{Enabled: rc.Enabled, Chapters: rc.Chapters}
}

// NoteText describes a Report note as a sentence for a plan.
func NoteText(note string) string {
	switch note {
	case NoteTruncated:
		return "recording stopped at the maximum duration"
	case NoteDisabled:
		return "recording disabled"
	}
	return note
}

// Clip is one per-test video of a browser recording.
type Clip struct {
	// TestID names the test the clip belongs to; TestResult.Evidence refers to its key.
	TestID string
	// Path is the video file the runner wrote.
	Path string
	// StartedAt is when the test began. Optional: without it the clip starts
	// when the previous clip was attached.
	StartedAt time.Time
}

// ClipRef is an uploaded clip.
type ClipRef struct {
	TestID   string             `json:"testId"`
	Artifact common.ArtifactRef `json:"artifact"`
}

// Report is what a finished session adds to the common.Recording the port returns.
type Report struct {
	// Kind of the session.
	Kind string `json:"kind"`
	// Notes holds recording_truncated or recording_disabled.
	Notes []string `json:"notes,omitempty"`
	// Disabled is true when recording was off and nothing was produced.
	Disabled bool `json:"disabled,omitempty"`
	// Truncated is true when the cap cut the session.
	Truncated bool `json:"truncated,omitempty"`
	// Video and Chapters are the uploaded run.webm and chapters.vtt.
	Video    common.ArtifactRef  `json:"video"`
	Chapters *common.ArtifactRef `json:"chapters,omitempty"`
	// Clips are the per-test videos of a browser recording, in order.
	Clips []ClipRef `json:"clips,omitempty"`
	// Cues are the chapters written to chapters.vtt.
	Cues []Cue `json:"cues,omitempty"`
	// DroppedMarks counts marks that arrived after the cap.
	DroppedMarks int `json:"droppedMarks,omitempty"`
}

// ClipKeys maps a test id to the object key of its clip, for TestResult.Evidence.
func (r Report) ClipKeys() map[string]string {
	out := make(map[string]string, len(r.Clips))
	for _, c := range r.Clips {
		out[c.TestID] = c.Artifact.Key
	}
	return out
}
