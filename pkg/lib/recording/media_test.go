package recording

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type call struct {
	name string
	args []string
}

func stub(calls *[]call, answers ...func(name string, args []string) ([]byte, []byte, error)) CmdRunner {
	return func(_ context.Context, name string, args ...string) ([]byte, []byte, error) {
		*calls = append(*calls, call{name, args})
		i := len(*calls) - 1
		if i >= len(answers) {
			i = len(answers) - 1
		}
		return answers[i](name, args)
	}
}

func answer(stdout, stderr string, err error) func(string, []string) ([]byte, []byte, error) {
	return func(string, []string) ([]byte, []byte, error) { return []byte(stdout), []byte(stderr), err }
}

func TestRecording_AC5_probeReadsDurationAndStreams(t *testing.T) {
	var calls []call
	m := FFmpeg{Run: stub(&calls, answer(`{"streams":[{"codec_type":"video"},{"codec_type":"audio"}],"format":{"duration":"12.480000"}}`, "", nil))}
	info, err := m.Probe(context.Background(), "a.webm")
	if err != nil {
		t.Fatal(err)
	}
	if info.Duration != 12480*time.Millisecond || !info.HasVideo || !info.HasAudio {
		t.Errorf("info = %+v", info)
	}
	if len(calls) != 1 || calls[0].name != "ffprobe" {
		t.Errorf("calls = %v", calls)
	}
}

func TestRecording_AC5_probeDecodesWhenTheHeaderHasNoDuration(t *testing.T) {
	var calls []call
	m := FFmpeg{Run: stub(&calls,
		answer(`{"streams":[{"codec_type":"video"}],"format":{"duration":"N/A"}}`, "", nil),
		answer("", "frame=10 time=00:00:01.20 bitrate=1\nframe=30 time=00:00:03.48 bitrate=1\n", nil))}
	info, err := m.Probe(context.Background(), "playwright.webm")
	if err != nil {
		t.Fatal(err)
	}
	if info.Duration != 3480*time.Millisecond || !info.HasVideo {
		t.Errorf("info = %+v", info)
	}
	if len(calls) != 2 || calls[1].name != "ffmpeg" || !strings.Contains(strings.Join(calls[1].args, " "), "-f null -") {
		t.Errorf("calls = %v", calls)
	}
}

func TestRecording_AC5_probeErrorsNameTheFile(t *testing.T) {
	var calls []call
	m := FFmpeg{Bin: "/opt/ffmpeg", ProbeBin: "/opt/ffprobe", Run: stub(&calls, answer("", "No such file", errors.New("exit status 1")))}
	_, err := m.Probe(context.Background(), "gone.webm")
	if err == nil || !strings.Contains(err.Error(), "gone.webm") || !strings.Contains(err.Error(), "No such file") {
		t.Errorf("Probe = %v", err)
	}
	if calls[0].name != "/opt/ffprobe" {
		t.Errorf("binary = %s", calls[0].name)
	}
	bad := FFmpeg{Run: stub(&calls, answer("not json", "", nil))}
	if _, err := bad.Probe(context.Background(), "x"); err == nil {
		t.Error("garbage from ffprobe must be an error")
	}
}

func TestRecording_AC5_concatJoinsInOrderOnOneCanvas(t *testing.T) {
	var calls []call
	m := FFmpeg{Run: stub(&calls, answer("", "", nil))}
	size := Size{1280, 800, 15}
	if err := m.Concat(context.Background(), []string{"a.webm", "b.webm", "c.webm"}, "run.webm", size, 0); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(calls[0].args, " ")
	ia, ib, ic := strings.Index(args, "-i a.webm"), strings.Index(args, "-i b.webm"), strings.Index(args, "-i c.webm")
	if !(ia >= 0 && ia < ib && ib < ic) {
		t.Errorf("inputs out of order: %s", args)
	}
	for _, want := range []string{"[v0][v1][v2]concat=n=3:v=1:a=0[v]", "scale=1280:800", "pad=1280:800", "fps=15", "libvpx"} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q: %s", want, args)
		}
	}
	if strings.Contains(args, " -t ") || !strings.HasSuffix(args, "run.webm") {
		t.Errorf("args = %s", args)
	}
	if err := m.Concat(context.Background(), []string{"a.webm"}, "run.webm", size, 90*time.Second); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(calls[1].args, " "), "-t 90.000") {
		t.Errorf("limit not passed: %v", calls[1].args)
	}
	if err := m.Concat(context.Background(), nil, "run.webm", size, 0); err == nil {
		t.Error("no clips must be an error")
	}
	failing := FFmpeg{Run: stub(&calls, answer("", "Invalid data", errors.New("exit status 1")))}
	if err := failing.Concat(context.Background(), []string{"a"}, "o", size, 0); err == nil || !strings.Contains(err.Error(), "Invalid data") {
		t.Errorf("Concat = %v", err)
	}
}

func TestRecording_AC5_waveformDrawsBothSides(t *testing.T) {
	var calls []call
	m := FFmpeg{Run: stub(&calls, answer("", "", nil))}
	size := Size{1280, 800, 15}
	if err := m.Waveform(context.Background(), "in.wav", "out.wav", "run.webm", size, 12*time.Second); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(calls[0].args, " ")
	for _, want := range []string{"-i in.wav -i out.wav", "amerge=inputs=2", "showwaves=s=1280x800", "libopus", "-t 12.000"} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q: %s", want, args)
		}
	}
	if err := m.Waveform(context.Background(), "", "out.wav", "run.webm", size, time.Second); err != nil {
		t.Fatal(err)
	}
	one := strings.Join(calls[1].args, " ")
	if strings.Contains(one, "-i in.wav") || !strings.Contains(one, "asplit[l][r]") {
		t.Errorf("one-sided args = %s", one)
	}
	if err := m.Waveform(context.Background(), "", "", "o", size, time.Second); err == nil {
		t.Error("no audio must be an error")
	}
	if err := m.Waveform(context.Background(), "in.wav", "", "o", size, 0); err == nil {
		t.Error("no length must be an error")
	}
}

func TestRecording_AC5_clipsFromDirAreOldestFirst(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-time.Hour)
	for i, name := range []string{"zeta", "alpha", "mid"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name, "video.webm")
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, base.Add(time.Duration(i)*time.Minute), base.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "no-video"), 0o755); err != nil {
		t.Fatal(err)
	}
	clips, err := ClipsFromDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range clips {
		ids = append(ids, c.TestID)
	}
	if strings.Join(ids, ",") != "zeta,alpha,mid" {
		t.Errorf("order = %v, want the order the tests finished", ids)
	}
	if empty, err := ClipsFromDir(t.TempDir()); err != nil || len(empty) != 0 {
		t.Errorf("empty dir = %v, %v", empty, err)
	}
}
