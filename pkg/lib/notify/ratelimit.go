package notify

import (
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Default rate limit: 60 notifications per project per minute.
const (
	DefaultRateLimit  = 60
	DefaultRateWindow = time.Minute
)

// window is one project's fixed rate-limit window.
type window struct {
	start   time.Time
	count   int
	dropped int
	// targets are the subscriptions that lost a message, keyed by channel and
	// target_ref; the summary goes to exactly these.
	targets map[string]Subscription
}

// summary is what a closed window owes its project.
type summary struct {
	projectID string
	start     time.Time
	dropped   int
	targets   []Subscription
}

// limiter is a per-project fixed-window rate limiter that remembers what it
// dropped.
type limiter struct {
	clock clock.Clock
	limit int
	every time.Duration

	mu       sync.Mutex
	projects map[string]*window
}

func newLimiter(clk clock.Clock, limit int, every time.Duration) *limiter {
	return &limiter{clock: clk, limit: limit, every: every, projects: map[string]*window{}}
}

// admit counts one notification for the project. It reports whether the
// notification may go out and, when this call opened a new window after a
// window that dropped messages, the summary owed for the old one.
func (l *limiter) admit(projectID string, subs []Subscription) (bool, *summary) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.Now()
	var owed *summary
	w := l.projects[projectID]
	if w == nil || !now.Before(w.start.Add(l.every)) {
		owed = closeWindow(projectID, w)
		w = &window{start: now, targets: map[string]Subscription{}}
		l.projects[projectID] = w
	}
	if w.count >= l.limit {
		w.dropped++
		for _, s := range subs {
			w.targets[s.Channel+"\x00"+s.TargetRef] = s
		}
		return false, owed
	}
	w.count++
	return true, owed
}

// flush returns the summaries of every window that has ended and dropped
// messages, and forgets those windows.
func (l *limiter) flush() []*summary {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.Now()
	var out []*summary
	for id, w := range l.projects {
		if now.Before(w.start.Add(l.every)) {
			continue
		}
		if s := closeWindow(id, w); s != nil {
			out = append(out, s)
		}
		delete(l.projects, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].projectID < out[j].projectID })
	return out
}

func closeWindow(projectID string, w *window) *summary {
	if w == nil || w.dropped == 0 {
		return nil
	}
	s := &summary{projectID: projectID, start: w.start, dropped: w.dropped}
	keys := make([]string, 0, len(w.targets))
	for k := range w.targets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s.targets = append(s.targets, w.targets[k])
	}
	return s
}
