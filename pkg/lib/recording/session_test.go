package recording

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestRecording_AC1_browserClipsConcatWithChapters(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	if err := s.Start(ctxT(), KindBrowser); err != nil {
		t.Fatal(err)
	}
	env := s.Env()
	if env[EnvVideo] != "on" || env[EnvTrace] != "on" || env[EnvRecording] != "on" || env[EnvOutputDir] == "" {
		t.Fatalf("Env = %v: the runner must be told to record video and trace", env)
	}
	if _, err := os.Stat(env[EnvOutputDir]); err != nil {
		t.Fatalf("output dir: %v", err)
	}

	clips := []struct {
		id string
		ac string
		d  time.Duration
	}{{"orders-happy", "AC-1", 2 * time.Second}, {"orders-edge", "AC-2", 3 * time.Second}, {"orders-negative", "AC-3", 1500 * time.Millisecond}}
	var paths []string
	for i, c := range clips {
		r.clock.Advance(500 * time.Millisecond)
		if err := s.Mark(ctxT(), "", c.ac, "1"); err != nil {
			t.Fatal(err)
		}
		r.clock.Advance(c.d)
		p := r.clipFile(c.id+".webm", c.d)
		paths = append(paths, p)
		if err := s.AddClip(ctxT(), Clip{TestID: c.id, Path: p}); err != nil {
			t.Fatalf("AddClip %d: %v", i, err)
		}
	}
	rec, err := s.Finish(ctxT())
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}

	if len(r.media.concats) != 1 || strings.Join(r.media.concats[0], ",") != strings.Join(paths, ",") {
		t.Fatalf("concat order = %v, want %v", r.media.concats, paths)
	}
	if rec.Kind != KindBrowser || rec.DurationMs != 6500 || rec.RunID != testRun.ID || rec.ID == "" {
		t.Errorf("recording = %+v", rec)
	}
	rep := s.Report()
	if got := r.read(rep.Video); !strings.HasPrefix(got, "concat:") || rep.Video.Key != "qa/tenant/p-hos/HOS-1/pass1/recording/run.webm" {
		t.Errorf("run.webm = %q at %s", got, rep.Video.Key)
	}
	vtt := r.read(*rep.Chapters)
	if !strings.HasPrefix(vtt, "WEBVTT\n") {
		t.Fatalf("chapters.vtt = %q", vtt)
	}
	if len(rep.Cues) < 3 {
		t.Fatalf("cues = %d, want at least 3", len(rep.Cues))
	}
	total := time.Duration(rec.DurationMs) * time.Millisecond
	var prev time.Duration = -1
	for i, ac := range []string{"AC-1", "AC-2", "AC-3"} {
		c := rep.Cues[i]
		if !strings.Contains(c.Text, ac) || !strings.Contains(vtt, c.Text) {
			t.Errorf("cue %d = %q, want the id %s (also in the file)", i, c.Text, ac)
		}
		if c.Start <= prev || c.End > total || c.Start >= total {
			t.Errorf("cue %d at %v..%v is not increasing or not inside %v", i, c.Start, c.End, total)
		}
		prev = c.Start
	}
	if rep.Cues[0].Start != 500*time.Millisecond || rep.Cues[1].Start != 2500*time.Millisecond || rep.Cues[2].Start != 5500*time.Millisecond {
		t.Errorf("cue starts = %v, %v, %v, want 0.5s into each clip: 0.5s, 2.5s, 5.5s", rep.Cues[0].Start, rep.Cues[1].Start, rep.Cues[2].Start)
	}

	rows := r.store.Rows()
	if len(rows) != 1 || rows[0].Recording.Kind != KindBrowser || rows[0].Recording.DurationMs <= 0 ||
		rows[0].Recording.ObjectKey != rep.Video.Key || rows[0].Recording.ChaptersKey != rep.Chapters.Key || rows[0].Bytes != rep.Video.Bytes {
		t.Errorf("qa_recordings rows = %+v", rows)
	}
	keys := rep.ClipKeys()
	if len(keys) != 3 || keys["orders-edge"] != "qa/tenant/p-hos/HOS-1/pass1/recording/clips/orders-edge.webm" {
		t.Errorf("clip keys = %v", keys)
	}

	raw, ok := r.bundle.File(testRun.ID, "events.jsonl")
	if !ok {
		t.Fatal("no bundle event written")
	}
	var ev struct {
		Type string
		Data map[string]any
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Type != "recording.linked" || ev.Data["recordingId"] != rec.ID || ev.Data["objectKey"] != rep.Video.Key || ev.Data["chaptersKey"] != rep.Chapters.Key {
		t.Errorf("bundle event = %s", raw)
	}
	if _, err := os.Stat(r.opts.WorkDir); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(r.opts.WorkDir); len(entries) != 0 {
		t.Errorf("work dir not cleaned: %v", entries)
	}
}

func TestRecording_AC1_stepMarksInsideAClipLandInsideIt(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	if err := s.Start(ctxT(), KindBrowser); err != nil {
		t.Fatal(err)
	}
	startedFirst := r.clock.Now()
	r.clock.Advance(time.Second)
	_ = s.Mark(ctxT(), "open", "AC-1", "1")
	r.clock.Advance(2 * time.Second)
	_ = s.Mark(ctxT(), "submit", "AC-1", "2")
	r.clock.Advance(time.Second)
	if err := s.AddClip(ctxT(), Clip{TestID: "first", Path: r.clipFile("a.webm", 4*time.Second), StartedAt: startedFirst}); err != nil {
		t.Fatal(err)
	}
	r.clock.Advance(10 * time.Second)
	_ = s.Mark(ctxT(), "later", "AC-2", "1")
	r.clock.Advance(time.Second)
	if err := s.AddClip(ctxT(), Clip{TestID: "second", Path: r.clipFile("b.webm", 2*time.Second), StartedAt: r.clock.Now().Add(-time.Second)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Finish(ctxT()); err != nil {
		t.Fatal(err)
	}
	cues := s.Report().Cues
	want := []time.Duration{time.Second, 3 * time.Second, 4 * time.Second}
	if len(cues) != 3 {
		t.Fatalf("cues = %v", cues)
	}
	for i := range want {
		if cues[i].Start != want[i] {
			t.Errorf("cue %d (%s) starts at %v, want %v", i, cues[i].Text, cues[i].Start, want[i])
		}
	}
	if cues[2].End != 6*time.Second {
		t.Errorf("last cue ends at %v, want the video end", cues[2].End)
	}
}

func TestRecording_AC1_marksAfterTheLastClipSitAtTheEnd(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindBrowser)
	_ = s.AddClip(ctxT(), Clip{TestID: "only", Path: r.clipFile("a.webm", 2*time.Second)})
	r.clock.Advance(time.Second)
	_ = s.Mark(ctxT(), "after", "AC-9", "1")
	if _, err := s.Finish(ctxT()); err != nil {
		t.Fatal(err)
	}
	cues := s.Report().Cues
	if len(cues) != 1 || cues[0].Start >= 2*time.Second || cues[0].End != 2*time.Second {
		t.Errorf("cues = %+v", cues)
	}
}

func TestRecording_AC1_duplicateTestIdsGetDistinctKeys(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindBrowser)
	for _, id := range []string{"a b/c", "a b/c", "***"} {
		if err := s.AddClip(ctxT(), Clip{TestID: id, Path: r.clipFile("x.webm", time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Finish(ctxT()); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, c := range s.Report().Clips {
		keys = append(keys, c.Artifact.Key[strings.LastIndex(c.Artifact.Key, "/")+1:])
	}
	if strings.Join(keys, ",") != "a-b-c.webm,a-b-c-2.webm,clip.webm" {
		t.Errorf("clip names = %v", keys)
	}
}

func TestRecording_AC1_browserNeedsClipsAndValidClips(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindBrowser)
	for name, c := range map[string]Clip{"no id": {Path: "x"}, "no path": {TestID: "t"}, "missing file": {TestID: "t", Path: "/nonexistent/video.webm"}} {
		if err := s.AddClip(ctxT(), c); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: AddClip = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := s.Finish(ctxT()); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Finish without clips = %v, want ErrInvalid", err)
	}
	if got := r.savedNames(); len(got) != 0 {
		t.Errorf("uploaded %v", got)
	}
}

func TestRecording_AC1_clipWithoutVideoStreamIsRejected(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindBrowser)
	p := r.clipFile("a.webm", time.Second)
	r.media.noVideo[p] = true
	_ = s.AddClip(ctxT(), Clip{TestID: "a", Path: p})
	if _, err := s.Finish(ctxT()); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Finish = %v, want ErrInvalid", err)
	}
}

func TestRecording_AC3_disabledProducesNothing(t *testing.T) {
	cfg := ConfigFrom("ui", &common.RecordingConfig{Enabled: false, Chapters: true})
	r := newRig(t, cfg)
	s := r.session()
	if err := s.Start(ctxT(), KindDesktop); err != nil {
		t.Fatal(err)
	}
	if err := s.Mark(ctxT(), "x", "AC-1", "1"); err != nil {
		t.Fatalf("Mark on a disabled recording = %v, want nil", err)
	}
	rec, err := s.Finish(ctxT())
	if err != nil {
		t.Fatal(err)
	}
	if rec.ObjectKey != "" || rec.ID != "" {
		t.Errorf("recording = %+v, want zero", rec)
	}
	rep := s.Report()
	if !rep.Disabled || len(rep.Notes) != 1 || rep.Notes[0] != NoteDisabled || NoteText(rep.Notes[0]) != "recording disabled" {
		t.Errorf("report = %+v", rep)
	}
	if len(r.launcher.procs) != 0 || len(r.media.probed)+len(r.media.concats)+len(r.media.waves) != 0 {
		t.Errorf("a disabled recording started %d processes and ran %d media calls", len(r.launcher.procs), len(r.media.probed))
	}
	if len(r.evidence.Calls()) != 0 || len(r.store.Rows()) != 0 || len(r.bundle.Calls()) != 0 {
		t.Error("a disabled recording wrote evidence, a row or a bundle event")
	}
	if entries, _ := os.ReadDir(r.opts.WorkDir); len(entries) != 0 {
		t.Errorf("a disabled recording created %v", entries)
	}
}

func TestRecording_AC3_disabledBrowserTellsTheRunnerNothing(t *testing.T) {
	r := newRig(t, Config{})
	s := r.session()
	_ = s.Start(ctxT(), KindBrowser)
	if env := s.Env(); len(env) != 0 {
		t.Errorf("Env = %v, want none", env)
	}
	if err := s.AddClip(ctxT(), Clip{TestID: "t", Path: "/nonexistent"}); err != nil {
		t.Errorf("AddClip when disabled = %v, want nil", err)
	}
	if _, err := s.Finish(ctxT()); err != nil {
		t.Fatal(err)
	}
	if !s.Report().Disabled {
		t.Error("not reported as disabled")
	}
}

func TestRecording_AC4_capTruncatesAndUploads(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	if err := s.Start(ctxT(), KindDesktop); err != nil {
		t.Fatal(err)
	}
	r.clock.Advance(10 * time.Minute)
	_ = s.Mark(ctxT(), "before the cap", "AC-1", "1")
	r.clock.Advance(49*time.Minute + 59*time.Second)
	if p := r.launcher.byName("ffmpeg")[0]; p.stopped != 0 {
		t.Fatal("capture stopped before the cap")
	}
	r.clock.Advance(time.Second)
	ff := r.launcher.byName("ffmpeg")[0]
	if ff.stopped != 1 {
		t.Fatalf("ffmpeg stopped %d times at the cap, want 1", ff.stopped)
	}
	if err := s.Mark(ctxT(), "after the cap", "AC-2", "1"); err != nil {
		t.Fatalf("Mark after the cap = %v: a late mark is dropped, not an error", err)
	}
	r.clock.Advance(5 * time.Minute)
	r.media.durations["desktop.webm"] = 60 * time.Minute
	rec, err := s.Finish(ctxT())
	if err != nil {
		t.Fatal(err)
	}
	rep := s.Report()
	if !rep.Truncated || len(rep.Notes) != 1 || rep.Notes[0] != NoteTruncated {
		t.Errorf("report = %+v, want the note %s", rep, NoteTruncated)
	}
	if rec.DurationMs != int64(60*time.Minute/time.Millisecond) {
		t.Errorf("duration = %d ms, want the cap", rec.DurationMs)
	}
	if rep.Video.Key == "" || r.read(rep.Video) != "capture" {
		t.Error("the truncated artifact was not uploaded")
	}
	if len(rep.Cues) != 1 || !strings.Contains(rep.Cues[0].Text, "AC-1") || rep.DroppedMarks != 1 {
		t.Errorf("cues = %+v dropped = %d: want the mark before the cap only", rep.Cues, rep.DroppedMarks)
	}
	if len(r.store.Rows()) != 1 {
		t.Error("no qa_recordings row")
	}
	raw, _ := r.bundle.File(testRun.ID, "events.jsonl")
	if !strings.Contains(string(raw), NoteTruncated) {
		t.Errorf("the bundle event lacks the note: %s", raw)
	}
}

func TestRecording_AC4_finishBeforeTheCapIsNotTruncated(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindDesktop)
	r.clock.Advance(time.Minute)
	r.media.durations["desktop.webm"] = time.Minute
	if _, err := s.Finish(ctxT()); err != nil {
		t.Fatal(err)
	}
	r.clock.Advance(2 * time.Hour)
	if rep := s.Report(); rep.Truncated || len(rep.Notes) != 0 {
		t.Errorf("report = %+v", rep)
	}
	if ff := r.launcher.byName("ffmpeg")[0]; ff.stopped < 1 {
		t.Error("ffmpeg not stopped")
	}
}

func TestRecording_AC4_customCap(t *testing.T) {
	cfg := fullConfig()
	cfg.MaxDuration = 90 * time.Second
	r := newRig(t, cfg)
	s := r.session()
	_ = s.Start(ctxT(), KindDesktop)
	r.clock.Advance(90 * time.Second)
	if ff := r.launcher.byName("ffmpeg")[0]; ff.stopped != 1 {
		t.Errorf("capture not stopped at the configured cap")
	}
	_ = s.Abort(ctxT())
}

func TestRecording_AC4_browserLongerThanTheCapIsCut(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindBrowser)
	_ = s.AddClip(ctxT(), Clip{TestID: "long-a", Path: r.clipFile("a.webm", 40*time.Minute)})
	r.clock.Advance(time.Minute)
	_ = s.Mark(ctxT(), "in the first hour", "AC-1", "1")
	_ = s.AddClip(ctxT(), Clip{TestID: "long-b", Path: r.clipFile("b.webm", 40*time.Minute)})
	r.clock.Advance(time.Minute)
	_ = s.Mark(ctxT(), "past the cut", "AC-2", "1")
	_ = s.AddClip(ctxT(), Clip{TestID: "long-c", Path: r.clipFile("c.webm", 10*time.Minute)})
	rec, err := s.Finish(ctxT())
	if err != nil {
		t.Fatal(err)
	}
	if r.media.limits[0] != 60*time.Minute {
		t.Errorf("concat limit = %v, want 60m", r.media.limits[0])
	}
	rep := s.Report()
	if !rep.Truncated || rep.Notes[0] != NoteTruncated || rec.DurationMs != 3600000 {
		t.Errorf("report = %+v duration %d", rep, rec.DurationMs)
	}
	if len(rep.Clips) != 3 {
		t.Errorf("clips uploaded = %d, want all 3", len(rep.Clips))
	}
}

func TestRecording_AC4_voiceLongerThanTheCapIsCut(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindVoice)
	in, out := r.clipFile("in.wav", 70*time.Minute), r.clipFile("out.wav", 65*time.Minute)
	if err := s.SetAudio(ctxT(), in, out); err != nil {
		t.Fatal(err)
	}
	_ = s.MarkAt(ctxT(), 30*time.Minute, "mid call", "AC-1", "2")
	_ = s.MarkAt(ctxT(), 65*time.Minute, "after the cap", "AC-2", "1")
	if _, err := s.Finish(ctxT()); err != nil {
		t.Fatal(err)
	}
	rep := s.Report()
	if r.media.waveLen != 60*time.Minute || !rep.Truncated || len(rep.Cues) != 1 || rep.DroppedMarks != 1 {
		t.Errorf("length %v report %+v", r.media.waveLen, rep)
	}
}

func TestRecording_AC5_voiceMixesBothSides(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindVoice)
	in, out := r.clipFile("in.wav", 8*time.Second), r.clipFile("out.wav", 10*time.Second)
	_ = s.SetAudio(ctxT(), in, out)
	_ = s.MarkAt(ctxT(), 2*time.Second, "caller speaks", "AC-1", "1")
	_ = s.MarkAt(ctxT(), 6*time.Second, "callee answers", "AC-1", "2")
	rec, err := s.Finish(ctxT())
	if err != nil {
		t.Fatal(err)
	}
	if rec.Kind != KindVoice || rec.DurationMs != 10000 || r.media.waves[0] != in+"|"+out || r.media.waveLen != 10*time.Second {
		t.Errorf("recording %+v waves %v len %v", rec, r.media.waves, r.media.waveLen)
	}
	cues := s.Report().Cues
	if len(cues) != 2 || cues[0].Start != 2*time.Second || cues[1].Start != 6*time.Second || cues[1].End != 10*time.Second {
		t.Errorf("cues = %+v", cues)
	}
}

func TestRecording_AC5_voiceNeedsAudio(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	_ = s.Start(ctxT(), KindVoice)
	if err := s.SetAudio(ctxT(), "/nonexistent.wav", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("SetAudio missing file = %v", err)
	}
	if _, err := s.Finish(ctxT()); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Finish without audio = %v, want ErrInvalid", err)
	}
}

func TestRecording_AC5_chaptersOffMeansNoChaptersFile(t *testing.T) {
	cfg := fullConfig()
	cfg.Chapters = false
	r := newRig(t, cfg)
	s := r.session()
	_ = s.Start(ctxT(), KindBrowser)
	_ = s.Mark(ctxT(), "x", "AC-1", "1")
	_ = s.AddClip(ctxT(), Clip{TestID: "a", Path: r.clipFile("a.webm", time.Second)})
	rec, err := s.Finish(ctxT())
	if err != nil {
		t.Fatal(err)
	}
	if rec.ChaptersKey != "" || s.Report().Chapters != nil || strings.Contains(strings.Join(r.savedNames(), ","), "chapters") {
		t.Errorf("recording %+v saved %v", rec, r.savedNames())
	}
}

func TestRecording_AC5_stateMachine(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	if err := s.Mark(ctxT(), "x", "AC-1", "1"); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("Mark before Start = %v", err)
	}
	if _, err := s.Finish(ctxT()); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("Finish before Start = %v", err)
	}
	if err := s.AddClip(ctxT(), Clip{}); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("AddClip before Start = %v", err)
	}
	if err := s.Start(ctxT(), "video"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Start with an unknown kind = %v", err)
	}
	if err := s.Start(ctxT(), KindBrowser); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(ctxT(), KindBrowser); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("Start twice = %v", err)
	}
	if err := s.Mark(ctxT(), "", "", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("an empty mark = %v", err)
	}
	if err := s.SetAudio(ctxT(), "", ""); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("SetAudio on a browser recording = %v", err)
	}
	_ = s.AddClip(ctxT(), Clip{TestID: "a", Path: r.clipFile("a.webm", time.Second)})
	if _, err := s.Finish(ctxT()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Finish(ctxT()); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("Finish twice = %v", err)
	}
	if err := s.Mark(ctxT(), "x", "AC-1", "1"); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("Mark after Finish = %v", err)
	}
	if err := s.Start(ctxT(), KindBrowser); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("Start after Finish = %v", err)
	}
	if err := s.AddClip(ctxT(), Clip{}); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("AddClip after Finish = %v", err)
	}
}

func TestRecording_AC5_newValidatesWiring(t *testing.T) {
	r := newRig(t, fullConfig())
	for name, mut := range map[string]func(*Options){
		"no evidence": func(o *Options) { o.Evidence = nil },
		"no store":    func(o *Options) { o.Store = nil },
		"no run":      func(o *Options) { o.Run.ID = "" },
	} {
		o := r.opts
		mut(&o)
		if _, err := New(o); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: New = %v, want ErrInvalid", name, err)
		}
	}
	o := Options{Config: Config{Enabled: false}}
	if _, err := New(o); err != nil {
		t.Errorf("a disabled session needs no wiring: %v", err)
	}
}

type failingEvidence struct{ ports.Evidence }

func (failingEvidence) Save(context.Context, common.Run, string, string, io.Reader) (common.ArtifactRef, error) {
	return common.ArtifactRef{}, errors.New("object store down")
}

func TestRecording_AC5_uploadFailureIsReportedAndCleansUp(t *testing.T) {
	r := newRig(t, fullConfig())
	r.opts.Evidence = failingEvidence{r.evidence}
	s := r.session()
	_ = s.Start(ctxT(), KindBrowser)
	_ = s.AddClip(ctxT(), Clip{TestID: "a", Path: r.clipFile("a.webm", time.Second)})
	_, err := s.Finish(ctxT())
	if err == nil || !strings.Contains(err.Error(), "object store down") {
		t.Errorf("Finish = %v", err)
	}
	if len(r.store.Rows()) != 0 {
		t.Error("a row was inserted for an artifact that was not uploaded")
	}
	if entries, _ := os.ReadDir(r.opts.WorkDir); len(entries) != 0 {
		t.Errorf("work dir not cleaned: %v", entries)
	}
}

func TestRecording_AC5_abortCleansUpAndStopsTheCapture(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	if err := s.Start(ctxT(), KindDesktop); err != nil {
		t.Fatal(err)
	}
	if err := s.Abort(ctxT()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ffmpeg", "Xvfb"} {
		if ps := r.launcher.byName(name); len(ps) != 1 || ps[0].stopped == 0 {
			t.Errorf("%s not stopped by Abort", name)
		}
	}
	if entries, _ := os.ReadDir(r.opts.WorkDir); len(entries) != 0 {
		t.Errorf("work dir not cleaned: %v", entries)
	}
	if _, err := s.Finish(ctxT()); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("Finish after Abort = %v", err)
	}
	if err := s.Abort(ctxT()); err != nil {
		t.Errorf("second Abort = %v", err)
	}
}

func TestRecording_AC2_desktopStartsXvfbAndFfmpeg(t *testing.T) {
	r := newRig(t, fullConfig())
	s := r.session()
	if err := s.Start(ctxT(), KindDesktop); err != nil {
		t.Fatal(err)
	}
	x := r.launcher.byName("Xvfb")
	f := r.launcher.byName("ffmpeg")
	if len(x) != 1 || len(f) != 1 {
		t.Fatalf("started %d Xvfb and %d ffmpeg", len(x), len(f))
	}
	if got := strings.Join(x[0].argv, " "); got != "Xvfb :99 -screen 0 1280x800x24 -nolisten tcp" {
		t.Errorf("Xvfb = %q", got)
	}
	got := strings.Join(f[0].argv, " ")
	for _, want := range []string{"-f x11grab", "-video_size 1280x800", "-framerate 15", "-i :99", "libvpx"} {
		if !strings.Contains(got, want) {
			t.Errorf("ffmpeg %q lacks %q", got, want)
		}
	}
	r.clock.Advance(10 * time.Second)
	r.media.durations["desktop.webm"] = 10 * time.Second
	rec, err := s.Finish(ctxT())
	if err != nil {
		t.Fatal(err)
	}
	if rec.Kind != KindDesktop || rec.DurationMs != 10000 || x[0].stopped == 0 || f[0].stopped == 0 {
		t.Errorf("recording %+v, Xvfb stopped %d, ffmpeg stopped %d", rec, x[0].stopped, f[0].stopped)
	}
	if f[0].stopped > 0 && x[0].stopped > 0 {
		// ffmpeg ends first so the file is complete before the display goes away.
		if r.read(s.Report().Video) != "capture" {
			t.Error("the capture file was not complete at upload")
		}
	}
}

func TestRecording_AC2_ffmpegIsRetriedUntilTheDisplayIsUp(t *testing.T) {
	r := newRig(t, fullConfig())
	r.launcher.exitFirst = 3
	r.opts.Settle = time.Millisecond
	r.opts.Sleep = func(context.Context, time.Duration) error { return nil }
	s := r.session()
	if err := s.Start(ctxT(), KindDesktop); err != nil {
		t.Fatal(err)
	}
	if n := len(r.launcher.byName("ffmpeg")); n != 4 {
		t.Errorf("ffmpeg started %d times, want 4", n)
	}
	_ = s.Abort(ctxT())
}

func TestRecording_AC2_displayThatNeverComesUpFails(t *testing.T) {
	r := newRig(t, fullConfig())
	r.launcher.exitFirst = 1000
	r.opts.Settle = time.Millisecond
	r.opts.Sleep = func(context.Context, time.Duration) error { return nil }
	s := r.session()
	err := s.Start(ctxT(), KindDesktop)
	if err == nil || !strings.Contains(err.Error(), "cannot open display") {
		t.Errorf("Start = %v, want the ffmpeg error", err)
	}
	if x := r.launcher.byName("Xvfb"); len(x) != 1 || x[0].stopped == 0 {
		t.Error("Xvfb left running after a failed start")
	}
	if entries, _ := os.ReadDir(r.opts.WorkDir); len(entries) != 0 {
		t.Errorf("work dir not cleaned: %v", entries)
	}
	if err := s.Mark(ctxT(), "x", "AC-1", "1"); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("a session whose Start failed accepted a mark: %v", err)
	}
}

func TestRecording_AC2_xvfbThatDiesFailsFast(t *testing.T) {
	r := newRig(t, fullConfig())
	r.launcher.exitFirst = 1
	r.launcher.xvfbDies = true
	r.opts.Settle = time.Millisecond
	r.opts.Sleep = func(context.Context, time.Duration) error { return nil }
	s := r.session()
	err := s.Start(ctxT(), KindDesktop)
	if err == nil || !strings.Contains(err.Error(), "Xvfb") {
		t.Errorf("Start = %v, want an Xvfb error", err)
	}
	if n := len(r.launcher.byName("ffmpeg")); n != 1 {
		t.Errorf("ffmpeg retried %d times against a dead display", n)
	}
}

func TestRecording_AC2_hostModeStartsNoXvfb(t *testing.T) {
	cfg := fullConfig()
	cfg.HostMode = true
	r := newRig(t, cfg)
	s := r.session()
	if err := s.Start(ctxT(), KindDesktop); err != nil {
		t.Fatal(err)
	}
	if len(r.launcher.byName("Xvfb")) != 0 || len(r.launcher.byName("ffmpeg")) != 1 {
		t.Error("host mode must capture the existing screen")
	}
	_ = s.Abort(ctxT())
}

func TestRecording_AC2_captureArgsPerPlatform(t *testing.T) {
	cfg := Config{Width: 1280, Height: 800, FPS: 15, Display: ":99"}
	for _, c := range []struct {
		goos string
		host bool
		want []string
	}{
		{"linux", false, []string{"-f", "x11grab", "-video_size", "1280x800", "-framerate", "15", "-i", ":99"}},
		{"linux", true, []string{"-f", "x11grab", "-i", ":99"}},
		{"darwin", true, []string{"-f", "avfoundation", "-framerate", "15", "-i", "1:none", "scale=1280:800"}},
		{"windows", true, []string{"-f", "gdigrab", "-framerate", "15", "-i", "desktop", "scale=1280:800"}},
		{"darwin", false, []string{"-f", "x11grab"}},
	} {
		cfg.HostMode = c.host
		got := strings.Join(captureArgs(c.goos, cfg, "/tmp/out.webm"), " ")
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s host=%v: %q lacks %q", c.goos, c.host, got, w)
			}
		}
		if !strings.HasSuffix(got, "/tmp/out.webm") || !strings.Contains(got, "libvpx") {
			t.Errorf("%s: %q", c.goos, got)
		}
	}
	cfg.HostMode, cfg.Display = true, "3"
	if got := strings.Join(captureArgs("darwin", cfg, "o"), " "); !strings.Contains(got, "-i 3:none") {
		t.Errorf("darwin device = %q", got)
	}
}
