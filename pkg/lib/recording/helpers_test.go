package recording

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

var testRun = common.Run{ID: "01RUN00000000000000000000A", ProjectID: "p-hos", TicketRef: "HOS-1", Pass: 1}

// fakeClock is driven by hand. AfterFunc timers fire inside Advance.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	at      time.Time
	f       func()
	stopped bool
	fired   bool
}

func (t *fakeTimer) Stop() bool {
	was := !t.stopped && !t.fired
	t.stopped = true
	return was
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) AfterFunc(d time.Duration, f func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{at: c.now.Add(d), f: f}
	c.timers = append(c.timers, t)
	return t
}

// Advance moves time forward and runs the timers that came due, in order.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	target := c.now.Add(d)
	c.mu.Unlock()
	for {
		c.mu.Lock()
		var next *fakeTimer
		for _, t := range c.timers {
			if !t.stopped && !t.fired && !t.at.After(target) && (next == nil || t.at.Before(next.at)) {
				next = t
			}
		}
		if next == nil {
			c.now = target
			c.mu.Unlock()
			return
		}
		next.fired = true
		if next.at.After(c.now) {
			c.now = next.at
		}
		c.mu.Unlock()
		next.f()
	}
}

// fakeMedia stands in for ffmpeg: it writes small files and reports the
// durations a test sets.
type fakeMedia struct {
	mu        sync.Mutex
	durations map[string]time.Duration
	probed    []string
	concats   [][]string
	limits    []time.Duration
	waves     []string
	waveLen   time.Duration
	noVideo   map[string]bool
}

func newFakeMedia() *fakeMedia {
	return &fakeMedia{durations: map[string]time.Duration{}, noVideo: map[string]bool{}}
}

func (m *fakeMedia) Probe(_ context.Context, path string) (MediaInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.probed = append(m.probed, path)
	d, ok := m.durations[path]
	if !ok {
		d, ok = m.durations[filepath.Base(path)]
	}
	if !ok {
		return MediaInfo{}, fmt.Errorf("fakeMedia: no duration for %s", path)
	}
	isAudio := strings.HasSuffix(path, ".wav")
	return MediaInfo{Duration: d, HasVideo: !isAudio && !m.noVideo[path], HasAudio: isAudio}, nil
}

func (m *fakeMedia) Concat(_ context.Context, clips []string, out string, _ Size, limit time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.concats = append(m.concats, append([]string(nil), clips...))
	m.limits = append(m.limits, limit)
	var sum time.Duration
	for _, c := range clips {
		sum += m.durations[c]
	}
	if limit > 0 && sum > limit {
		sum = limit
	}
	m.durations[out] = sum
	return os.WriteFile(out, []byte("concat:"+strings.Join(clips, "+")), 0o600)
}

func (m *fakeMedia) Waveform(_ context.Context, inWAV, outWAV, out string, _ Size, length time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.waves = append(m.waves, inWAV+"|"+outWAV)
	m.waveLen = length
	m.durations[out] = length
	return os.WriteFile(out, []byte("waveform"), 0o600)
}

// fakeProc is a process that records how it was stopped.
type fakeProc struct {
	argv    []string
	onStop  func()
	exited  bool
	stopped int
	stderr  string
	err     error
}

func (p *fakeProc) Exited() bool { return p.exited }

func (p *fakeProc) Stop(context.Context) (string, error) {
	if p.stopped == 0 && p.onStop != nil {
		p.onStop()
	}
	p.stopped++
	p.exited = true
	return p.stderr, p.err
}

// fakeLauncher hands out fakeProcs. exitFirst makes the first n ffmpeg
// starts end at once, like ffmpeg does while the display is not up yet.
type fakeLauncher struct {
	mu        sync.Mutex
	procs     []*fakeProc
	media     *fakeMedia
	exitFirst int
	xvfbDies  bool
	startErr  error
}

func (l *fakeLauncher) Start(_ context.Context, c Cmd) (Proc, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.startErr != nil {
		return nil, l.startErr
	}
	p := &fakeProc{argv: c.Argv}
	switch filepath.Base(c.Argv[0]) {
	case "Xvfb":
		p.exited = l.xvfbDies
		p.stderr = "Xvfb: display in use"
	case "ffmpeg":
		out := c.Argv[len(c.Argv)-1]
		if l.exitFirst > 0 {
			l.exitFirst--
			p.exited, p.stderr = true, "cannot open display"
			break
		}
		p.onStop = func() { _ = os.WriteFile(out, []byte("capture"), 0o600) }
	}
	l.procs = append(l.procs, p)
	return p, nil
}

func (l *fakeLauncher) byName(name string) []*fakeProc {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []*fakeProc
	for _, p := range l.procs {
		if filepath.Base(p.argv[0]) == name {
			out = append(out, p)
		}
	}
	return out
}

type rig struct {
	t        *testing.T
	clock    *fakeClock
	media    *fakeMedia
	launcher *fakeLauncher
	evidence *fakes.Evidence
	bundle   *fakes.BundleWriter
	store    *MemoryStore
	opts     Options
}

func newRig(t *testing.T, cfg Config) *rig {
	t.Helper()
	r := &rig{
		t: t, clock: newFakeClock(), media: newFakeMedia(), evidence: fakes.NewEvidence(),
		bundle: fakes.NewBundleWriter(), store: &MemoryStore{},
	}
	r.launcher = &fakeLauncher{media: r.media}
	r.opts = Options{
		Run: testRun, Config: cfg, Evidence: r.evidence, Store: r.store, Bundle: r.bundle,
		Media: r.media, Launcher: r.launcher, Clock: r.clock, WorkDir: t.TempDir(), Settle: -1,
	}
	return r
}

func (r *rig) session() *Session {
	r.t.Helper()
	s, err := New(r.opts)
	if err != nil {
		r.t.Fatalf("New: %v", err)
	}
	return s
}

func (r *rig) clipFile(name string, d time.Duration) string {
	r.t.Helper()
	p := filepath.Join(r.t.TempDir(), name)
	if err := os.WriteFile(p, []byte("clip "+name), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.media.durations[p] = d
	return p
}

func (r *rig) read(ref common.ArtifactRef) string {
	r.t.Helper()
	rc, err := r.evidence.Open(context.Background(), ref)
	if err != nil {
		r.t.Fatalf("Open %s: %v", ref.Key, err)
	}
	defer rc.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := rc.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return sb.String()
}

func (r *rig) savedNames() []string {
	var names []string
	for _, c := range r.evidence.CallsTo("Save") {
		names = append(names, c.Args[len(c.Args)-1])
	}
	sort.Strings(names)
	return names
}

func fullConfig() Config { return Config{Enabled: true, Chapters: true} }

func ctxT() context.Context { return log.WithCtx(context.Background(), zerolog.Nop()) }
