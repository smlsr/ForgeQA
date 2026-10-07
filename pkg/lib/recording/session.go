package recording

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Options wires a Session.
type Options struct {
	// Run is the run being recorded; its project, ticket and pass decide the evidence keys.
	Run common.Run
	// Config switches recording on and sizes it.
	Config Config
	// Evidence receives run.webm, chapters.vtt and the per-test clips.
	Evidence ports.Evidence
	// Store inserts the qa_recordings row.
	Store Store
	// Bundle, when set, receives a recording.linked event naming the files.
	Bundle ports.BundleWriter
	// Media runs ffmpeg and ffprobe. Default FFmpeg{}.
	Media Media
	// Launcher starts Xvfb and the desktop capture. Default ExecLauncher{}.
	Launcher Launcher
	// Clock is the time source. Default is the wall clock.
	Clock Clock
	// WorkDir is the parent of the session's temporary directory. Default os.TempDir().
	WorkDir string
	// Settle is how long a new desktop capture must stay up before Start
	// returns. Zero means 300 ms; negative means no wait.
	Settle time.Duration
	// Sleep waits for Settle. Default is a context-aware sleep.
	Sleep func(ctx context.Context, d time.Duration) error
}

type state int

const (
	idle state = iota
	running
	finished
)

type rawMark struct {
	wall   time.Time
	offset time.Duration
	hasOff bool
	text   string
}

type clipEntry struct {
	Clip
	attachedAt time.Time
	duration   time.Duration
}

// Session records one run. It implements ports.Recording; Report returns what
// the port's return value cannot carry. A Session is single use.
type Session struct {
	opts Options
	cfg  Config

	mu        sync.Mutex
	state     state
	kind      string
	disabled  bool
	dir       string
	startedAt time.Time
	timer     Timer
	truncated bool
	capture   *capture
	marks     []rawMark
	dropped   int
	clips     []clipEntry
	audioIn   string
	audioOut  string
	report    Report
}

var _ ports.Recording = (*Session)(nil)

// New returns a Session.
func New(opts Options) (*Session, error) {
	cfg := opts.Config.withDefaults()
	if cfg.Enabled {
		switch {
		case opts.Evidence == nil:
			return nil, fmt.Errorf("%w: recording needs an Evidence", ports.ErrInvalid)
		case opts.Store == nil:
			return nil, fmt.Errorf("%w: recording needs a Store", ports.ErrInvalid)
		case opts.Run.ID == "":
			return nil, fmt.Errorf("%w: recording needs a run", ports.ErrInvalid)
		}
	}
	if opts.Media == nil {
		opts.Media = FFmpeg{}
	}
	if opts.Launcher == nil {
		opts.Launcher = ExecLauncher{}
	}
	if opts.Clock == nil {
		opts.Clock = realClock{}
	}
	if opts.Sleep == nil {
		opts.Sleep = sleepCtx
	}
	switch {
	case opts.Settle == 0:
		opts.Settle = defaultSettle
	case opts.Settle < 0:
		opts.Settle = 0
	}
	return &Session{opts: opts, cfg: cfg}, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Start implements ports.Recording. kind is browser, desktop or voice. With
// recording disabled it launches nothing and Finish reports recording_disabled.
func (s *Session) Start(ctx context.Context, kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.state {
	case running:
		return fmt.Errorf("%w: recording already started", ports.ErrInvalidState)
	case finished:
		return fmt.Errorf("%w: recording finished", ports.ErrClosed)
	}
	switch kind {
	case KindBrowser, KindDesktop, KindVoice:
	default:
		return fmt.Errorf("%w: recording kind %q is not browser, desktop or voice", ports.ErrInvalid, kind)
	}
	if !s.cfg.Enabled {
		s.state, s.kind, s.disabled = running, kind, true
		return nil
	}
	dir, err := os.MkdirTemp(s.opts.WorkDir, "forge-qa-recording-")
	if err != nil {
		return fmt.Errorf("recording: work dir: %w", err)
	}
	if kind == KindBrowser {
		if err := os.MkdirAll(filepath.Join(dir, "clips"), 0o755); err != nil {
			_ = os.RemoveAll(dir)
			return fmt.Errorf("recording: work dir: %w", err)
		}
	}
	s.dir = dir
	s.startedAt = s.opts.Clock.Now()
	if kind == KindDesktop {
		c, err := startCapture(ctx, s.opts.Launcher, s.opts.Clock, s.opts.Sleep, s.cfg, s.opts.Settle, dir)
		if err != nil {
			_ = os.RemoveAll(dir)
			s.dir = ""
			return err
		}
		s.capture = c
	}
	s.state, s.kind = running, kind
	if kind == KindDesktop {
		s.timer = s.opts.Clock.AfterFunc(s.cfg.MaxDuration, s.onCap)
	}
	return nil
}

// onCap runs when a desktop capture reaches MaxDuration: the capture stops
// there, so the file ends at the cap. Finish stops it again, which returns the
// same result. Browser and voice recordings are cut to the cap in Finish.
func (s *Session) onCap() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != running || s.capture == nil {
		return
	}
	s.truncated = true
	_ = s.capture.stop(context.Background())
}

// Env returns the environment variables the playwright-ui runner needs to
// record: video and trace on, and the folder for the videos. It is empty unless
// a browser recording is running.
func (s *Session) Env() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != running || s.kind != KindBrowser || s.disabled {
		return nil
	}
	return map[string]string{
		EnvRecording: "on",
		EnvVideo:     "on",
		EnvTrace:     "on",
		EnvOutputDir: filepath.Join(s.dir, "clips"),
	}
}

// OutputDir is the folder the runner writes per-test videos to, empty unless a
// browser recording is running.
func (s *Session) OutputDir() string { return s.Env()[EnvOutputDir] }

// AddClip attaches the video of one finished test to a browser recording. Clips
// are joined in the order they are added.
func (s *Session) AddClip(_ context.Context, c Clip) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.activeLocked(KindBrowser); err != nil {
		return err
	}
	if s.disabled {
		return nil
	}
	if c.TestID == "" || c.Path == "" {
		return fmt.Errorf("%w: a clip needs a test id and a path", ports.ErrInvalid)
	}
	if st, err := os.Stat(c.Path); err != nil || st.IsDir() {
		return fmt.Errorf("%w: clip %s is not a file", ports.ErrInvalid, c.Path)
	}
	s.clips = append(s.clips, clipEntry{Clip: c, attachedAt: s.opts.Clock.Now()})
	return nil
}

// SetAudio gives a voice recording its two sides: the audio sent (in) and the
// audio received (out). Either may be empty.
func (s *Session) SetAudio(_ context.Context, inWAV, outWAV string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.activeLocked(KindVoice); err != nil {
		return err
	}
	if s.disabled {
		return nil
	}
	for _, p := range []string{inWAV, outWAV} {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return fmt.Errorf("%w: audio %s is not a file", ports.ErrInvalid, p)
		}
	}
	s.audioIn, s.audioOut = inWAV, outWAV
	return nil
}

func (s *Session) activeLocked(kind string) error {
	switch {
	case s.state == finished:
		return fmt.Errorf("%w: recording finished", ports.ErrClosed)
	case s.state != running:
		return fmt.Errorf("%w: not started", ports.ErrInvalidState)
	case s.kind != kind:
		return fmt.Errorf("%w: this is a %s recording", ports.ErrInvalidState, s.kind)
	}
	return nil
}

// Mark implements ports.Recording: a chapter at the current time.
func (s *Session) Mark(_ context.Context, label, acID, stepID string) error {
	return s.mark(label, acID, stepID, 0, false)
}

// MarkAt adds a chapter at an explicit time on the recording, for sources that
// know their own timeline (a voice replay).
func (s *Session) MarkAt(_ context.Context, offset time.Duration, label, acID, stepID string) error {
	return s.mark(label, acID, stepID, offset, true)
}

func (s *Session) mark(label, acID, stepID string, offset time.Duration, explicit bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.state {
	case finished:
		return fmt.Errorf("%w: recording finished", ports.ErrClosed)
	case idle:
		return fmt.Errorf("%w: Mark before Start", ports.ErrInvalidState)
	}
	if s.disabled {
		return nil
	}
	text := CueText(label, acID, stepID)
	if text == "" {
		return fmt.Errorf("%w: a mark needs a label, an AC or a step", ports.ErrInvalid)
	}
	now := s.opts.Clock.Now()
	at := offset
	if !explicit {
		at = now.Sub(s.startedAt)
	}
	if s.kind == KindDesktop && (s.truncated || at > s.cfg.MaxDuration) {
		s.dropped++
		return nil
	}
	s.marks = append(s.marks, rawMark{wall: now, offset: offset, hasOff: explicit, text: text})
	return nil
}

// Report returns the result of a finished session. Before Finish it is empty.
func (s *Session) Report() Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.report
}

// Abort ends the session without producing anything: it stops the capture and
// removes the temporary files. Use it when the run fails before Finish.
func (s *Session) Abort(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == finished {
		return nil
	}
	s.state = finished
	return s.releaseLocked(ctx)
}

func (s *Session) releaseLocked(ctx context.Context) error {
	if s.timer != nil {
		s.timer.Stop()
	}
	var err error
	if s.capture != nil {
		err = s.capture.stop(context.WithoutCancel(ctx))
		s.capture = nil
	}
	if s.dir != "" {
		_ = os.RemoveAll(s.dir)
		s.dir = ""
	}
	return err
}

// produced is run.webm and what is known about it.
type produced struct {
	path     string
	duration time.Duration
	// timeline gives the time on run.webm of a mark.
	at func(rawMark) time.Duration
}

// Finish implements ports.Recording: it ends the capture, writes chapters.vtt,
// uploads run.webm and the chapters, inserts the qa_recordings row and links
// the files in the bundle. A second call returns ErrClosed.
func (s *Session) Finish(ctx context.Context) (common.Recording, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.state {
	case finished:
		return common.Recording{}, fmt.Errorf("%w: recording finished", ports.ErrClosed)
	case idle:
		return common.Recording{}, fmt.Errorf("%w: Finish before Start", ports.ErrInvalidState)
	}
	s.state = finished
	if s.disabled {
		s.report = Report{Kind: s.kind, Disabled: true, Notes: []string{NoteDisabled}}
		return common.Recording{}, nil
	}
	defer func() { _ = s.releaseLocked(ctx) }()
	if s.timer != nil {
		s.timer.Stop()
	}

	var (
		p   produced
		err error
	)
	switch s.kind {
	case KindDesktop:
		p, err = s.finishDesktop(ctx)
	case KindBrowser:
		p, err = s.finishBrowser(ctx)
	default:
		p, err = s.finishVoice(ctx)
	}
	if err != nil {
		return common.Recording{}, err
	}
	return s.publish(ctx, p)
}

func (s *Session) finishDesktop(ctx context.Context) (produced, error) {
	if err := s.capture.stop(ctx); err != nil {
		return produced{}, err
	}
	info, err := s.opts.Media.Probe(ctx, s.capture.out)
	if err != nil {
		return produced{}, err
	}
	if !info.HasVideo {
		return produced{}, fmt.Errorf("recording: capture %s has no video stream", s.capture.out)
	}
	origin := s.capture.startedAt
	return produced{path: s.capture.out, duration: info.Duration, at: func(m rawMark) time.Duration {
		if m.hasOff {
			return m.offset
		}
		return m.wall.Sub(origin)
	}}, nil
}

func (s *Session) finishVoice(ctx context.Context) (produced, error) {
	if s.audioIn == "" && s.audioOut == "" {
		return produced{}, fmt.Errorf("%w: a voice recording needs audio: call SetAudio", ports.ErrInvalid)
	}
	var longest time.Duration
	for _, a := range []string{s.audioIn, s.audioOut} {
		if a == "" {
			continue
		}
		info, err := s.opts.Media.Probe(ctx, a)
		if err != nil {
			return produced{}, err
		}
		if !info.HasAudio {
			return produced{}, fmt.Errorf("%w: %s has no audio stream", ports.ErrInvalid, a)
		}
		longest = max(longest, info.Duration)
	}
	length := longest
	if length > s.cfg.MaxDuration {
		length, s.truncated = s.cfg.MaxDuration, true
	}
	out := filepath.Join(s.dir, "run.webm")
	if err := s.opts.Media.Waveform(ctx, s.audioIn, s.audioOut, out, s.size(), length); err != nil {
		return produced{}, err
	}
	info, err := s.opts.Media.Probe(ctx, out)
	if err != nil {
		return produced{}, err
	}
	origin := s.startedAt
	return produced{path: out, duration: info.Duration, at: func(m rawMark) time.Duration {
		if m.hasOff {
			return m.offset
		}
		return m.wall.Sub(origin)
	}}, nil
}

func (s *Session) size() Size { return Size{s.cfg.Width, s.cfg.Height, s.cfg.FPS} }

// finishBrowser joins the clips and places every mark on the joined video: a
// mark belongs to the first clip attached at or after it, and sits at the
// clip's offset plus the time since the clip started.
func (s *Session) finishBrowser(ctx context.Context) (produced, error) {
	if len(s.clips) == 0 {
		return produced{}, fmt.Errorf("%w: a browser recording needs at least one clip", ports.ErrInvalid)
	}
	paths := make([]string, len(s.clips))
	var sum time.Duration
	offsets := make([]time.Duration, len(s.clips))
	for i := range s.clips {
		info, err := s.opts.Media.Probe(ctx, s.clips[i].Path)
		if err != nil {
			return produced{}, err
		}
		if !info.HasVideo {
			return produced{}, fmt.Errorf("%w: clip %s has no video stream", ports.ErrInvalid, s.clips[i].Path)
		}
		s.clips[i].duration = info.Duration
		offsets[i] = sum
		sum += info.Duration
		paths[i] = s.clips[i].Path
	}
	var limit time.Duration
	if sum > s.cfg.MaxDuration {
		limit, s.truncated = s.cfg.MaxDuration, true
	}
	out := filepath.Join(s.dir, "run.webm")
	if err := s.opts.Media.Concat(ctx, paths, out, s.size(), limit); err != nil {
		return produced{}, err
	}
	info, err := s.opts.Media.Probe(ctx, out)
	if err != nil {
		return produced{}, err
	}
	starts := make([]time.Time, len(s.clips))
	prev := s.startedAt
	for i, c := range s.clips {
		starts[i] = c.StartedAt
		if starts[i].IsZero() {
			starts[i] = prev
		}
		prev = c.attachedAt
	}
	return produced{path: out, duration: info.Duration, at: func(m rawMark) time.Duration {
		if m.hasOff {
			return m.offset
		}
		i := sort.Search(len(s.clips), func(i int) bool { return !s.clips[i].attachedAt.Before(m.wall) })
		if i == len(s.clips) {
			return sum
		}
		within := m.wall.Sub(starts[i])
		within = min(max(within, 0), s.clips[i].duration)
		return offsets[i] + within
	}}, nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func clipName(testID string, taken map[string]bool) string {
	base := strings.Trim(unsafeName.ReplaceAllString(testID, "-"), "-.")
	if base == "" {
		base = "clip"
	}
	name, n := base, 1
	for taken[name] {
		n++
		name = fmt.Sprintf("%s-%d", base, n)
	}
	taken[name] = true
	return clipDir + name + ".webm"
}

// publish writes the chapters, uploads the files, inserts the row and links the bundle.
func (s *Session) publish(ctx context.Context, p produced) (common.Recording, error) {
	run := s.opts.Run
	ctx = log.WithReq(ctx, "", "", run.ProjectID, run.ID, "")
	lg := log.FromCtx(ctx)

	cues := make([]mark, 0, len(s.marks))
	for _, m := range s.marks {
		at := p.at(m)
		if s.truncated && p.duration > 0 && at >= p.duration {
			s.dropped++
			continue
		}
		cues = append(cues, mark{at: at, text: m.text})
	}
	var rep Report
	rep.Kind, rep.Truncated = s.kind, s.truncated
	if s.cfg.Chapters {
		rep.Cues = buildCues(cues, p.duration)
	}
	if s.truncated {
		rep.Notes = append(rep.Notes, NoteTruncated)
	}

	rep.DroppedMarks = s.dropped

	video, err := s.upload(ctx, EvidenceVideo, VideoName, p.path)
	if err != nil {
		return common.Recording{}, err
	}
	rep.Video = video
	rec := common.Recording{
		ID: ids.New(), RunID: run.ID, Kind: s.kind, ObjectKey: video.Key,
		DurationMs: p.duration.Milliseconds(),
	}
	if s.cfg.Chapters {
		var buf bytes.Buffer
		if err := WriteVTT(&buf, rep.Cues); err != nil {
			return common.Recording{}, err
		}
		ref, err := s.opts.Evidence.Save(ctx, run, EvidenceChapters, ChaptersName, &buf)
		if err != nil {
			return common.Recording{}, fmt.Errorf("recording: upload chapters: %w", err)
		}
		rep.Chapters, rec.ChaptersKey = &ref, ref.Key
	}
	taken := map[string]bool{}
	for _, c := range s.clips {
		ref, err := s.upload(ctx, EvidenceVideo, clipName(c.TestID, taken), c.Path)
		if err != nil {
			return common.Recording{}, err
		}
		rep.Clips = append(rep.Clips, ClipRef{TestID: c.TestID, Artifact: ref})
	}
	if err := s.opts.Store.Insert(ctx, run, rec, video.Bytes); err != nil {
		return common.Recording{}, err
	}
	if err := s.link(ctx, rec, rep); err != nil {
		return common.Recording{}, err
	}
	s.report = rep
	lg.Info().Str("kind", s.kind).Int64("duration_ms", rec.DurationMs).Int("cues", len(rep.Cues)).
		Int("clips", len(rep.Clips)).Bool("truncated", s.truncated).Msg("recording finished")
	return rec, nil
}

func (s *Session) upload(ctx context.Context, kind, name, path string) (common.ArtifactRef, error) {
	f, err := os.Open(path)
	if err != nil {
		return common.ArtifactRef{}, fmt.Errorf("recording: open %s: %w", name, err)
	}
	defer f.Close()
	ref, err := s.opts.Evidence.Save(ctx, s.opts.Run, kind, name, f)
	if err != nil {
		return common.ArtifactRef{}, fmt.Errorf("recording: upload %s: %w", name, err)
	}
	return ref, nil
}

func (s *Session) link(ctx context.Context, rec common.Recording, rep Report) error {
	if s.opts.Bundle == nil {
		return nil
	}
	data := map[string]any{
		"recordingId": rec.ID, "kind": rec.Kind, "objectKey": rec.ObjectKey,
		"durationMs": rec.DurationMs, "chapterCount": len(rep.Cues),
	}
	if rec.ChaptersKey != "" {
		data["chaptersKey"] = rec.ChaptersKey
	}
	if len(rep.Notes) > 0 {
		data["notes"] = rep.Notes
	}
	if len(rep.Clips) > 0 {
		clips := make(map[string]string, len(rep.Clips))
		for _, c := range rep.Clips {
			clips[c.TestID] = c.Artifact.Key
		}
		data["clips"] = clips
	}
	at := common.NewTimestamp(s.opts.Clock.Now())
	if err := s.opts.Bundle.AppendEvent(ctx, s.opts.Run.ID, common.BundleEvent{Type: "recording.linked", Data: data, At: &at}); err != nil {
		return fmt.Errorf("recording: link bundle: %w", err)
	}
	return nil
}

// ClipsFromDir lists the per-test videos Playwright wrote under dir
// (<dir>/<test>/video.webm), oldest first, so they join in the order the tests
// finished. The test id is the folder name.
func ClipsFromDir(dir string) ([]Clip, error) {
	matches, err := filepath.Glob(filepath.Join(dir, "*", "video.webm"))
	if err != nil {
		return nil, err
	}
	type entry struct {
		clip Clip
		mod  time.Time
	}
	entries := make([]entry, 0, len(matches))
	for _, m := range matches {
		st, err := os.Stat(m)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		entries = append(entries, entry{Clip{TestID: filepath.Base(filepath.Dir(m)), Path: m}, st.ModTime()})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if !entries[i].mod.Equal(entries[j].mod) {
			return entries[i].mod.Before(entries[j].mod)
		}
		return entries[i].clip.Path < entries[j].clip.Path
	})
	out := make([]Clip, len(entries))
	for i, e := range entries {
		out[i] = e.clip
	}
	return out, nil
}
