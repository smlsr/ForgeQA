package recording

import (
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func TestRecording_AC3_defaultsBySurface(t *testing.T) {
	for surface, want := range map[string]bool{
		"forgeqa": true, "FORGEQA": true, "ui": true, "voice": true, " UI ": true,
		"api": false, "": false, "perf": false,
	} {
		if got := DefaultEnabled(surface); got != want {
			t.Errorf("DefaultEnabled(%q) = %v, want %v", surface, got, want)
		}
		c := ConfigFrom(surface, nil)
		if c.Enabled != want || c.Chapters != want {
			t.Errorf("ConfigFrom(%q, nil) = %+v, want enabled=chapters=%v", surface, c, want)
		}
	}
}

func TestRecording_AC3_explicitBlockDecides(t *testing.T) {
	off := ConfigFrom("ui", &common.RecordingConfig{Enabled: false, Chapters: true})
	if off.Enabled {
		t.Error("recording.enabled=false must turn recording off even for a ui project")
	}
	on := ConfigFrom("api", &common.RecordingConfig{Enabled: true})
	if !on.Enabled || on.Chapters {
		t.Errorf("explicit block = %+v", on)
	}
}

func TestRecording_AC5_configDefaults(t *testing.T) {
	c := Config{}.withDefaults()
	if c.MaxDuration != 60*time.Minute || c.Width != 1280 || c.Height != 800 || c.FPS != 15 || c.Display != ":99" {
		t.Errorf("defaults = %+v", c)
	}
	keep := Config{MaxDuration: time.Minute, Width: 640, Height: 480, FPS: 5, Display: ":7"}.withDefaults()
	if keep.MaxDuration != time.Minute || keep.Width != 640 || keep.Display != ":7" {
		t.Errorf("explicit values changed: %+v", keep)
	}
}

func TestRecording_AC5_noteText(t *testing.T) {
	if NoteText(NoteDisabled) != "recording disabled" || NoteText(NoteTruncated) == "" || NoteText("other") != "other" {
		t.Error("NoteText")
	}
}
