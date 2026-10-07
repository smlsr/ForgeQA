package recording

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// Cue is one WebVTT chapter.
type Cue struct {
	Start time.Duration `json:"start"`
	End   time.Duration `json:"end"`
	Text  string        `json:"text"`
}

// mark is a chapter before its time on the video is known.
type mark struct {
	at   time.Duration
	text string
}

// CueText renders the cue text "AC-2 · step 3 · open the login page". Empty
// parts are left out; a bare step id such as "3" gets the word "step".
func CueText(label, acID, stepID string) string {
	var parts []string
	if v := strings.TrimSpace(acID); v != "" {
		parts = append(parts, v)
	}
	if v := strings.TrimSpace(stepID); v != "" {
		if !strings.HasPrefix(strings.ToLower(v), "step") {
			v = "step " + v
		}
		parts = append(parts, v)
	}
	if v := strings.TrimSpace(label); v != "" {
		parts = append(parts, v)
	}
	return strings.Join(parts, " · ")
}

// FormatTimestamp renders d as HH:MM:SS.mmm.
func FormatTimestamp(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

const minCue = time.Millisecond

// buildCues turns marks into cues on a video of length total: sorted by time,
// strictly increasing starts, every cue ending where the next begins and the
// last at total. A mark past the end of the video lands on its last millisecond.
func buildCues(marks []mark, total time.Duration) []Cue {
	if len(marks) == 0 {
		return nil
	}
	sorted := append([]mark(nil), marks...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].at < sorted[j].at })
	last := total - minCue
	if last < 0 {
		last = 0
	}
	cues := make([]Cue, len(sorted))
	prev := time.Duration(-1)
	for i, m := range sorted {
		start := m.at
		if start < 0 {
			start = 0
		}
		if start > last {
			start = last
		}
		if start <= prev {
			start = prev + minCue
		}
		prev = start
		cues[i] = Cue{Start: start, Text: m.text}
	}
	for i := range cues {
		end := total
		if i+1 < len(cues) {
			end = cues[i+1].Start
		}
		if end < cues[i].Start+minCue {
			end = cues[i].Start + minCue
		}
		cues[i].End = end
	}
	return cues
}

// vttText makes cue text safe inside a WebVTT payload.
func vttText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}

// WriteVTT writes cues as a WebVTT file.
func WriteVTT(w io.Writer, cues []Cue) error {
	var sb strings.Builder
	sb.WriteString("WEBVTT\n")
	for _, c := range cues {
		fmt.Fprintf(&sb, "\n%s --> %s\n%s\n", FormatTimestamp(c.Start), FormatTimestamp(c.End), vttText(c.Text))
	}
	_, err := io.WriteString(w, sb.String())
	return err
}
