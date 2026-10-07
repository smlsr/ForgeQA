package recording

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRecording_AC5_webvttGolden(t *testing.T) {
	marks := []mark{
		{0, CueText("open the login page", "AC-1", "1")},
		{4200 * time.Millisecond, CueText("submit valid credentials", "AC-1", "2")},
		{9750 * time.Millisecond, CueText("expect <b> & a --> b", "AC-2", "3")},
		{3725500 * time.Millisecond, CueText("late check", "AC-3", "4")},
	}
	var got bytes.Buffer
	if err := WriteVTT(&got, buildCues(marks, 3730*time.Second)); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/chapters.golden.vtt")
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("chapters.vtt differs from the golden file\n--- got\n%s\n--- want\n%s", got.String(), want)
	}
}

func TestRecording_AC5_cueText(t *testing.T) {
	for _, c := range []struct{ label, ac, step, want string }{
		{"open the page", "AC-2", "3", "AC-2 · step 3 · open the page"},
		{"open the page", "AC-2", "step-3", "AC-2 · step-3 · open the page"},
		{"open the page", "AC-2", "", "AC-2 · open the page"},
		{"suite boundary", "", "", "suite boundary"},
		{"", "AC-1", "1", "AC-1 · step 1"},
		{"  ", " ", " ", ""},
	} {
		if got := CueText(c.label, c.ac, c.step); got != c.want {
			t.Errorf("CueText(%q,%q,%q) = %q, want %q", c.label, c.ac, c.step, got, c.want)
		}
	}
}

func TestRecording_AC5_formatTimestamp(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{
		{0, "00:00:00.000"}, {-time.Second, "00:00:00.000"}, {999 * time.Millisecond, "00:00:00.999"},
		{61*time.Minute + 5*time.Second + 7*time.Millisecond, "01:01:05.007"},
		{100*time.Hour + time.Millisecond, "100:00:00.001"},
	} {
		if got := FormatTimestamp(c.d); got != c.want {
			t.Errorf("FormatTimestamp(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestRecording_AC5_cuesAreOrderedAndInsideTheVideo(t *testing.T) {
	total := 5 * time.Second
	cues := buildCues([]mark{
		{9 * time.Second, "past the end"},
		{time.Second, "b"},
		{time.Second, "same time as b"},
		{-time.Second, "before the start"},
	}, total)
	if len(cues) != 4 {
		t.Fatalf("cues = %d, want 4", len(cues))
	}
	var prev time.Duration = -1
	for i, c := range cues {
		if c.Start <= prev {
			t.Errorf("cue %d starts at %v, not after %v", i, c.Start, prev)
		}
		if c.End <= c.Start || c.End > total {
			t.Errorf("cue %d spans %v..%v in a %v video", i, c.Start, c.End, total)
		}
		prev = c.Start
	}
	if cues[0].Text != "before the start" || cues[3].Text != "past the end" {
		t.Errorf("order = %v", cues)
	}
	if cues[3].End != total {
		t.Errorf("last cue ends at %v, want %v", cues[3].End, total)
	}
	if buildCues(nil, total) != nil {
		t.Error("no marks must give no cues")
	}
}

func TestRecording_AC5_vttFileIsParseableByLine(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteVTT(&buf, buildCues([]mark{{0, "a\nb"}}, time.Second)); err != nil {
		t.Fatal(err)
	}
	if strings.Count(buf.String(), "\n\n") != 1 || strings.Contains(buf.String(), "a\nb") {
		t.Errorf("a newline in a label must not split the cue: %q", buf.String())
	}
}
