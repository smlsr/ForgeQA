//go:build integration

package recording

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// Integration tests need ffmpeg, ffprobe and Xvfb on PATH and, for the
// qa_recordings tests, the compose Postgres with db/migrations applied
// (make compose-up schema). A missing tool skips the test that needs it.

func need(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

type probed struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func ffprobe(t *testing.T, path string) (hasVideo, hasAudio bool, dur time.Duration) {
	t.Helper()
	var p probed
	if err := json.Unmarshal([]byte(run(t, "ffprobe", "-v", "error", "-show_entries", "stream=codec_type:format=duration", "-of", "json", path)), &p); err != nil {
		t.Fatal(err)
	}
	for _, s := range p.Streams {
		hasVideo = hasVideo || s.CodecType == "video"
		hasAudio = hasAudio || s.CodecType == "audio"
	}
	sec, err := strconv.ParseFloat(p.Format.Duration, 64)
	if err != nil {
		t.Fatalf("%s has no duration: %q", path, p.Format.Duration)
	}
	return hasVideo, hasAudio, time.Duration(sec * float64(time.Second))
}

// makeClip writes a vp8 webm like Playwright's: live output, so the header has no duration.
func makeClip(t *testing.T, dir, name string, w, h int, secs float64) string {
	t.Helper()
	p := filepath.Join(dir, name)
	cmd := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=%dx%d:rate=25:duration=%v", w, h, secs),
		"-c:v", "libvpx", "-b:v", "500k", "-pix_fmt", "yuv420p", "-f", "webm", "pipe:1")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg clip: %v: %s", err, errb.String())
	}
	if err := os.WriteFile(p, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func makeWAV(t *testing.T, dir, name string, hz int, secs float64) string {
	t.Helper()
	p := filepath.Join(dir, name)
	run(t, "ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=%d:duration=%v:sample_rate=16000", hz, secs), "-ac", "1", p)
	return p
}

func near(t *testing.T, what string, got, want, slack time.Duration) {
	t.Helper()
	if got < want-slack || got > want+slack {
		t.Errorf("%s = %v, want %v ± %v", what, got, want, slack)
	}
}

type realRig struct {
	evidence *fakes.Evidence
	store    *MemoryStore
	opts     Options
}

func newRealRig(t *testing.T, cfg Config) *realRig {
	t.Helper()
	ev, st := fakes.NewEvidence(), &MemoryStore{}
	return &realRig{evidence: ev, store: st, opts: Options{Run: testRun, Config: cfg, Evidence: ev, Store: st, WorkDir: t.TempDir()}}
}

func (r *realRig) download(t *testing.T, ref common.ArtifactRef, name string) string {
	t.Helper()
	rc, err := r.evidence.Open(context.Background(), ref)
	if err != nil {
		t.Fatalf("open %s: %v", ref.Key, err)
	}
	defer rc.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(rc); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRecording_AC1_browserConcatAgainstRealFfmpegAndPostgres(t *testing.T) {
	need(t, "ffmpeg", "ffprobe")
	e := dbtest.New(t)
	dir := t.TempDir()
	e.Admin(func(tx *gorm.DB) {
		if err := tx.Create(&models.Run{ID: testRun.ID, ProjectID: testRun.ProjectID, TicketRef: "HOS-1", Pass: 1, Mode: "full", Status: "running", Trigger: "manual"}).Error; err != nil {
			t.Fatal(err)
		}
	})

	r := newRealRig(t, fullConfig())
	r.opts.Store = DBStore{DB: e.DB}
	s, err := New(r.opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Start(ctx, KindBrowser); err != nil {
		t.Fatal(err)
	}
	// Three tests of the web-app fixture, each with its own video of a different size, as Playwright writes them.
	sizes := []struct {
		id   string
		ac   string
		w, h int
		secs float64
	}{{"web-app-home", "AC-1", 800, 600, 1.2}, {"web-app-form", "AC-2", 1280, 720, 2}, {"web-app-nav", "AC-3", 640, 480, 1.4}}
	var want time.Duration
	for _, c := range sizes {
		_ = s.Mark(ctx, "open "+c.id, c.ac, "1")
		time.Sleep(20 * time.Millisecond)
		clip := makeClip(t, dir, c.id+".webm", c.w, c.h, c.secs)
		if err := s.AddClip(ctx, Clip{TestID: c.id, Path: clip}); err != nil {
			t.Fatal(err)
		}
		want += time.Duration(c.secs * float64(time.Second))
	}
	rec, err := s.Finish(ctx)
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	rep := s.Report()

	video := r.download(t, rep.Video, "run.webm")
	hasVideo, _, dur := ffprobe(t, video)
	if !hasVideo {
		t.Error("run.webm has no video stream")
	}
	near(t, "run.webm duration", dur, want, 500*time.Millisecond)
	if rec.DurationMs <= 0 {
		t.Errorf("duration_ms = %d", rec.DurationMs)
	}

	vtt, err := os.ReadFile(r.download(t, *rep.Chapters, "chapters.vtt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(vtt), "WEBVTT") || strings.Count(string(vtt), " --> ") < 3 {
		t.Errorf("chapters.vtt = %q", vtt)
	}
	if len(rep.Cues) < 3 {
		t.Fatalf("cues = %d", len(rep.Cues))
	}
	prev := time.Duration(-1)
	for i, ac := range []string{"AC-1", "AC-2", "AC-3"} {
		c := rep.Cues[i]
		if !strings.Contains(c.Text, ac) || c.Start <= prev || c.End > dur+time.Millisecond {
			t.Errorf("cue %d = %+v in a %v video", i, c, dur)
		}
		prev = c.Start
	}

	var row models.Recording
	if err := e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		return tx.Where("run_id = ?", testRun.ID).Take(&row).Error
	}); err != nil {
		t.Fatalf("qa_recordings: %v", err)
	}
	if row.Kind != "browser" || row.DurationMs == nil || *row.DurationMs <= 0 || row.ObjectKey != rep.Video.Key ||
		row.ChaptersKey == nil || *row.ChaptersKey != rep.Chapters.Key || row.Bytes == nil || *row.Bytes != rep.Video.Bytes {
		t.Errorf("qa_recordings row = %+v", row)
	}
	if entries, _ := os.ReadDir(r.opts.WorkDir); len(entries) != 0 {
		t.Errorf("work dir not cleaned: %v", entries)
	}
}

func TestRecording_AC5_dbStoreIsTenantScoped(t *testing.T) {
	e := dbtest.New(t)
	e.Admin(func(tx *gorm.DB) {
		for _, run := range []models.Run{
			{ID: "run-hos", ProjectID: dbtest.ProjectHOS, TicketRef: "H-1", Pass: 1, Mode: "full", Status: "running", Trigger: "manual"},
			{ID: "run-other", ProjectID: dbtest.ProjectOther, TicketRef: "O-1", Pass: 1, Mode: "full", Status: "running", Trigger: "manual"},
		} {
			if err := tx.Create(&run).Error; err != nil {
				t.Fatal(err)
			}
		}
	})
	st := DBStore{DB: e.DB}
	ctx := context.Background()
	rec := common.Recording{ID: "rec-1", Kind: KindDesktop, ObjectKey: "qa/t/p/H-1/pass1/recording/run.webm", DurationMs: 1234}
	if err := st.Insert(ctx, common.Run{ID: "run-hos", ProjectID: dbtest.ProjectHOS}, rec, 99); err != nil {
		t.Fatalf("Insert: %v", err)
	}
	count := func(tenant string) (n int64) {
		if err := e.WithTenant(ctx, dbtest.Claims(tenant, ""), func(tx *gorm.DB) error {
			return tx.Model(&models.Recording{}).Count(&n).Error
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(dbtest.TenantOne) != 1 || count(dbtest.TenantTwo) != 0 {
		t.Errorf("tenant one sees %d rows, tenant two sees %d, want 1 and 0", count(dbtest.TenantOne), count(dbtest.TenantTwo))
	}
	rec2 := rec
	rec2.ID = "rec-2"
	if err := st.Insert(ctx, common.Run{ID: "run-other", ProjectID: "no-such-project"}, rec2, 1); err == nil {
		t.Error("Insert for an unknown project must fail")
	}
	rec3 := rec
	rec3.ID = "rec-3"
	if err := st.Insert(ctx, common.Run{ID: "run-hos", ProjectID: dbtest.ProjectHOS}, rec3, 5); err != nil {
		t.Fatalf("second Insert (no chapters): %v", err)
	}
}

// display returns a free X display number for a test.
func display(t *testing.T) string {
	t.Helper()
	for n := 60; n < 90; n++ {
		if _, err := os.Stat(fmt.Sprintf("/tmp/.X%d-lock", n)); err != nil {
			return fmt.Sprintf(":%d", n)
		}
	}
	t.Skip("no free X display")
	return ""
}

// trackingLauncher remembers every process so a test can check none is left.
type trackingLauncher struct {
	ExecLauncher
	procs []Proc
}

func (l *trackingLauncher) Start(ctx context.Context, c Cmd) (Proc, error) {
	p, err := l.ExecLauncher.Start(ctx, c)
	if err == nil {
		l.procs = append(l.procs, p)
	}
	return p, err
}

func (l *trackingLauncher) assertNoneRunning(t *testing.T) {
	t.Helper()
	for i, p := range l.procs {
		if !p.Exited() {
			t.Errorf("process %d is still running", i)
		}
	}
}

// drawWindows opens windows and changes the root colour on the display, so the video has motion.
func drawWindows(t *testing.T, disp string, d time.Duration) {
	t.Helper()
	script := fmt.Sprintf(`
export DISPLAY=%s
end=$(( $(date +%%s) + %d ))
xmessage -geometry 400x200+100+100 "window one" &
w1=$!
i=0
while [ $(date +%%s) -lt $end ]; do
  for c in red green blue yellow; do xsetroot -solid $c; sleep 0.25; done
  i=$((i+1))
  if [ $i -eq 1 ]; then xmessage -geometry 300x150+600+300 "window two" & w2=$!; fi
done
kill $w1 $w2 2>/dev/null
wait
`, disp, int(d.Seconds()))
	cmd := exec.Command("sh", "-c", script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Logf("draw script: %v: %s", err, out)
	}
}

func TestRecording_AC2_desktopXvfbCapture(t *testing.T) {
	need(t, "ffmpeg", "ffprobe", "Xvfb", "xmessage", "xsetroot")
	cfg := fullConfig()
	cfg.Display = display(t)
	r := newRealRig(t, cfg)
	l := &trackingLauncher{}
	r.opts.Launcher = l
	s, err := New(r.opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Start(ctx, KindDesktop); err != nil {
		t.Fatalf("Start: %v", err)
	}
	began := time.Now()
	_ = s.Mark(ctx, "windows open", "AC-2", "1")
	drawWindows(t, cfg.Display, 10*time.Second)
	if rest := 10*time.Second - time.Since(began); rest > 0 {
		time.Sleep(rest)
	}
	_ = s.Mark(ctx, "windows closed", "AC-2", "2")
	rec, err := s.Finish(ctx)
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	l.assertNoneRunning(t)
	if len(l.procs) < 2 {
		t.Errorf("started %d processes, want Xvfb and ffmpeg", len(l.procs))
	}

	rep := s.Report()
	video := r.download(t, rep.Video, "run.webm")
	hasVideo, _, dur := ffprobe(t, video)
	if !hasVideo {
		t.Error("run.webm has no video stream")
	}
	near(t, "duration", dur, 10*time.Second, time.Second+500*time.Millisecond)
	if rec.Kind != KindDesktop || rec.DurationMs < 8000 {
		t.Errorf("recording = %+v", rec)
	}
	size := run(t, "ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", video)
	if strings.TrimSpace(size) != "1280,800" {
		t.Errorf("video size = %q, want 1280,800", strings.TrimSpace(size))
	}
	if len(rep.Cues) != 2 || rep.Cues[1].Start < 8*time.Second || rep.Cues[1].End > dur+time.Millisecond {
		t.Errorf("cues = %+v", rep.Cues)
	}
	if _, err := os.Stat(fmt.Sprintf("/tmp/.X11-unix/X%s", strings.TrimPrefix(cfg.Display, ":"))); err == nil {
		t.Error("the X socket is still there after Finish")
	}
}

func TestRecording_AC4_realCaptureStopsAtTheCap(t *testing.T) {
	need(t, "ffmpeg", "ffprobe", "Xvfb", "xsetroot")
	cfg := fullConfig()
	cfg.Display = display(t)
	cfg.MaxDuration = 2 * time.Second
	r := newRealRig(t, cfg)
	l := &trackingLauncher{}
	r.opts.Launcher = l
	s, err := New(r.opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Start(ctx, KindDesktop); err != nil {
		t.Fatal(err)
	}
	_ = s.Mark(ctx, "early", "AC-1", "1")
	go drawWindows(t, cfg.Display, 3*time.Second)
	time.Sleep(3500 * time.Millisecond)
	_ = s.Mark(ctx, "late", "AC-2", "1")
	rec, err := s.Finish(ctx)
	if err != nil {
		t.Fatal(err)
	}
	l.assertNoneRunning(t)
	rep := s.Report()
	if !rep.Truncated || len(rep.Notes) != 1 || rep.Notes[0] != NoteTruncated {
		t.Errorf("report = %+v", rep)
	}
	_, _, dur := ffprobe(t, r.download(t, rep.Video, "run.webm"))
	near(t, "capture length", dur, 2*time.Second, 800*time.Millisecond)
	if dur > 3*time.Second || rec.DurationMs <= 0 {
		t.Errorf("the capture ran past the cap: %v", dur)
	}
	if len(rep.Cues) != 1 || rep.DroppedMarks != 1 {
		t.Errorf("cues %+v dropped %d", rep.Cues, rep.DroppedMarks)
	}
	if len(r.store.Rows()) != 1 {
		t.Error("no qa_recordings row for a truncated recording")
	}
}

func TestRecording_AC5_voiceWaveformAgainstRealFfmpeg(t *testing.T) {
	need(t, "ffmpeg", "ffprobe")
	dir := t.TempDir()
	in, out := makeWAV(t, dir, "in.wav", 440, 2), makeWAV(t, dir, "out.wav", 880, 3)
	r := newRealRig(t, fullConfig())
	s, err := New(r.opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Start(ctx, KindVoice); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAudio(ctx, in, out); err != nil {
		t.Fatal(err)
	}
	_ = s.MarkAt(ctx, 500*time.Millisecond, "caller speaks", "AC-1", "1")
	_ = s.MarkAt(ctx, 2200*time.Millisecond, "callee answers", "AC-1", "2")
	rec, err := s.Finish(ctx)
	if err != nil {
		t.Fatal(err)
	}
	hasVideo, hasAudio, dur := ffprobe(t, r.download(t, s.Report().Video, "run.webm"))
	if !hasVideo || !hasAudio {
		t.Errorf("video=%v audio=%v, want both", hasVideo, hasAudio)
	}
	near(t, "voice recording length", dur, 3*time.Second, 400*time.Millisecond)
	if rec.Kind != KindVoice || len(s.Report().Cues) != 2 {
		t.Errorf("recording %+v cues %+v", rec, s.Report().Cues)
	}
}

func TestRecording_AC5_ffmpegProbeFallsBackToDecodeForLiveWebm(t *testing.T) {
	need(t, "ffmpeg", "ffprobe")
	p := makeClip(t, t.TempDir(), "live.webm", 640, 480, 1.5)
	info, err := FFmpeg{}.Probe(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "probed duration", info.Duration, 1500*time.Millisecond, 200*time.Millisecond)
	if !info.HasVideo || info.HasAudio {
		t.Errorf("info = %+v", info)
	}
	if _, err := (FFmpeg{}).Probe(context.Background(), "/nonexistent.webm"); err == nil {
		t.Error("a missing file must fail")
	}
}
