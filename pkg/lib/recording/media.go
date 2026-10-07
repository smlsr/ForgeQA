package recording

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MediaInfo is what ffprobe says about a file.
type MediaInfo struct {
	Duration time.Duration
	HasVideo bool
	HasAudio bool
}

// Media is the ffmpeg and ffprobe work: inspecting a file and producing run.webm
// from clips or from call audio.
type Media interface {
	// Probe reads the duration and streams of a media file.
	Probe(ctx context.Context, path string) (MediaInfo, error)
	// Concat joins the video clips, in order, into out (webm). A positive limit
	// cuts the result at that length.
	Concat(ctx context.Context, clips []string, out string, size Size, limit time.Duration) error
	// Waveform turns the in and out WAV files (either may be empty) into out
	// (webm): the two sides as left and right of one audio track under a
	// waveform video. length is the length of the result, the longest side.
	Waveform(ctx context.Context, inWAV, outWAV, out string, size Size, length time.Duration) error
}

// Size is a video size and frame rate.
type Size struct{ Width, Height, FPS int }

// CmdRunner runs a command to completion and returns what it wrote.
type CmdRunner func(ctx context.Context, name string, args ...string) (stdout, stderr []byte, err error)

func execRunner(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

// FFmpeg implements Media with the ffmpeg and ffprobe binaries.
type FFmpeg struct {
	// Bin and ProbeBin default to ffmpeg and ffprobe on PATH.
	Bin, ProbeBin string
	// Run runs the commands; it defaults to os/exec.
	Run CmdRunner
}

var _ Media = FFmpeg{}

func (f FFmpeg) ffmpeg() string {
	if f.Bin != "" {
		return f.Bin
	}
	return "ffmpeg"
}

func (f FFmpeg) ffprobe() string {
	if f.ProbeBin != "" {
		return f.ProbeBin
	}
	return "ffprobe"
}

func (f FFmpeg) run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	if f.Run != nil {
		return f.Run(ctx, name, args...)
	}
	return execRunner(ctx, name, args...)
}

func tail(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 600 {
		s = "..." + s[len(s)-600:]
	}
	return s
}

type probeJSON struct {
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		CodecType string `json:"codec_type"`
		Duration  string `json:"duration"`
	} `json:"streams"`
}

func parseSeconds(s string) (time.Duration, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return time.Duration(v * float64(time.Second)), true
}

// Probe implements Media. A webm that a browser wrote live has no duration in
// its header, so when ffprobe reports none the file is decoded once and the
// last timestamp is the duration.
func (f FFmpeg) Probe(ctx context.Context, path string) (MediaInfo, error) {
	stdout, stderr, err := f.run(ctx, f.ffprobe(), "-v", "error", "-show_entries", "format=duration:stream=codec_type,duration", "-of", "json", path)
	if err != nil {
		return MediaInfo{}, fmt.Errorf("recording: ffprobe %s: %w: %s", path, err, tail(stderr))
	}
	var p probeJSON
	if err := json.Unmarshal(stdout, &p); err != nil {
		return MediaInfo{}, fmt.Errorf("recording: ffprobe %s: %w", path, err)
	}
	var info MediaInfo
	for _, s := range p.Streams {
		switch s.CodecType {
		case "video":
			info.HasVideo = true
		case "audio":
			info.HasAudio = true
		}
	}
	if d, ok := parseSeconds(p.Format.Duration); ok && d > 0 {
		info.Duration = d
		return info, nil
	}
	_, stderr, err = f.run(ctx, f.ffmpeg(), "-hide_banner", "-nostats", "-v", "info", "-i", path, "-f", "null", "-")
	if err != nil {
		return MediaInfo{}, fmt.Errorf("recording: decode %s: %w: %s", path, err, tail(stderr))
	}
	if d, ok := lastTime(stderr); ok {
		info.Duration = d
	}
	return info, nil
}

var timeRe = regexp.MustCompile(`time=(\d+):(\d+):(\d+(?:\.\d+)?)`)

// lastTime reads the final time= value ffmpeg printed.
func lastTime(out []byte) (time.Duration, bool) {
	m := timeRe.FindAllSubmatch(out, -1)
	if len(m) == 0 {
		return 0, false
	}
	last := m[len(m)-1]
	h, _ := strconv.Atoi(string(last[1]))
	mi, _ := strconv.Atoi(string(last[2]))
	s, _ := strconv.ParseFloat(string(last[3]), 64)
	return time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(s*float64(time.Second)), true
}

func seconds(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', 3, 64) }

func (s Size) dims() string { return fmt.Sprintf("%dx%d", s.Width, s.Height) }

const vp8Args = "-c:v libvpx -b:v 1M -crf 10 -deadline realtime -cpu-used 8 -pix_fmt yuv420p"

func vp8() []string { return strings.Fields(vp8Args) }

// concatArgs scales every clip onto one canvas and joins them with the concat
// filter, so clips of different sizes still join in order.
func concatArgs(clips []string, out string, size Size, limit time.Duration) []string {
	args := []string{"-y", "-hide_banner", "-v", "error"}
	var filter strings.Builder
	for i, c := range clips {
		args = append(args, "-i", c)
		fmt.Fprintf(&filter, "[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=%d[v%d];",
			i, size.Width, size.Height, size.Width, size.Height, size.FPS, i)
	}
	for i := range clips {
		fmt.Fprintf(&filter, "[v%d]", i)
	}
	fmt.Fprintf(&filter, "concat=n=%d:v=1:a=0[v]", len(clips))
	args = append(args, "-filter_complex", filter.String(), "-map", "[v]")
	args = append(args, vp8()...)
	if limit > 0 {
		args = append(args, "-t", seconds(limit))
	}
	return append(args, out)
}

// Concat implements Media.
func (f FFmpeg) Concat(ctx context.Context, clips []string, out string, size Size, limit time.Duration) error {
	if len(clips) == 0 {
		return fmt.Errorf("recording: no clips to concatenate")
	}
	if _, stderr, err := f.run(ctx, f.ffmpeg(), concatArgs(clips, out, size, limit)...); err != nil {
		return fmt.Errorf("recording: ffmpeg concat: %w: %s", err, tail(stderr))
	}
	return nil
}

// waveformArgs mixes the call into one audio track (caller on the left, callee
// on the right) and draws it with showwaves.
func waveformArgs(inWAV, outWAV, out string, size Size, length time.Duration) []string {
	args := []string{"-y", "-hide_banner", "-v", "error"}
	var sides []string
	for _, p := range []string{inWAV, outWAV} {
		if p != "" {
			args = append(args, "-i", p)
			sides = append(sides, p)
		}
	}
	var filter strings.Builder
	switch len(sides) {
	case 2:
		filter.WriteString("[0:a]aformat=channel_layouts=mono,apad[l];[1:a]aformat=channel_layouts=mono,apad[r];[l][r]amerge=inputs=2[a]")
	default:
		filter.WriteString("[0:a]aformat=channel_layouts=mono,asplit[l][r];[l][r]amerge=inputs=2[a]")
	}
	fmt.Fprintf(&filter, ";[a]asplit[a1][a2];[a2]showwaves=s=%s:mode=cline:rate=%d:split_channels=1:colors=0x4aa3ff|0xff7a59,format=yuv420p[v]", size.dims(), size.FPS)
	args = append(args, "-filter_complex", filter.String(), "-map", "[v]", "-map", "[a1]")
	args = append(args, vp8()...)
	args = append(args, "-c:a", "libopus", "-b:a", "64k")
	args = append(args, "-t", seconds(length))
	return append(args, out)
}

// Waveform implements Media. apad pads the shorter side, so length is what
// ends the file; the session passes the longest side, capped.
func (f FFmpeg) Waveform(ctx context.Context, inWAV, outWAV, out string, size Size, length time.Duration) error {
	if inWAV == "" && outWAV == "" {
		return fmt.Errorf("recording: no audio to draw")
	}
	if length <= 0 {
		return fmt.Errorf("recording: waveform needs a length")
	}
	if _, stderr, err := f.run(ctx, f.ffmpeg(), waveformArgs(inWAV, outWAV, out, size, length)...); err != nil {
		return fmt.Errorf("recording: ffmpeg waveform: %w: %s", err, tail(stderr))
	}
	return nil
}
