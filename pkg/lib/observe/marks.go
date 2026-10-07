package observe

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Marks records named instants. The test action records "before" and "after"
// marks around itself; assertions refer to them in their Window.
type Marks struct {
	mu sync.Mutex
	at map[string]time.Time
}

// NewMarks returns an empty set of marks.
func NewMarks() *Marks { return &Marks{at: map[string]time.Time{}} }

// Set records name at t, replacing an earlier mark of that name.
func (m *Marks) Set(name string, t time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.at[name] = t
}

// Get returns the time of a mark.
func (m *Marks) Get(name string) (time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.at[name]
	return t, ok
}

// resolve turns a mark name or an RFC 3339 time into an instant.
func (m *Marks) resolve(name string) (time.Time, error) {
	if t, ok := m.Get(name); ok {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(name)); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("mark %q was never recorded", name)
}

// window resolves an assertion window. since is the start used when FromMark is empty.
func (m *Marks) window(w Window, since time.Time) (from, to time.Time, err error) {
	from = since
	if w.FromMark != "" {
		if from, err = m.resolve(w.FromMark); err != nil {
			return time.Time{}, time.Time{}, err
		}
	}
	if w.ToMark != "" {
		if to, err = m.resolve(w.ToMark); err != nil {
			return time.Time{}, time.Time{}, err
		}
	}
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return time.Time{}, time.Time{}, fmt.Errorf("window ends (%s) before it starts (%s)", w.ToMark, w.FromMark)
	}
	return from, to, nil
}
