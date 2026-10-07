package pipeline

import (
	"context"
	"sync"
)

// Limiter bounds how many runs execute at once (QA_WORKER_CONCURRENCY) and
// shares those slots fairly between projects: a freed slot goes to the project
// that was served least recently among those waiting, so a project that queues
// fifty runs cannot starve one that queues a single run.
type Limiter struct {
	mu      sync.Mutex
	limit   int
	active  int
	waiters map[string][]*waiter // project -> FIFO of waiting acquirers
	ring    []string             // projects with waiters, least recently served first
}

type waiter struct {
	ch   chan struct{}
	gone bool
}

// NewLimiter returns a limiter of n slots; n below 1 means 1.
func NewLimiter(n int) *Limiter {
	return &Limiter{limit: max(n, 1), waiters: map[string][]*waiter{}}
}

// Acquire waits for a slot for projectID. It returns the function that gives the
// slot back, or ctx.Err() when ctx ends first.
func (l *Limiter) Acquire(ctx context.Context, projectID string) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.mu.Lock()
	if l.active < l.limit && len(l.ring) == 0 {
		l.active++
		l.mu.Unlock()
		return l.once(), nil
	}
	w := &waiter{ch: make(chan struct{})}
	if len(l.waiters[projectID]) == 0 {
		l.ring = append(l.ring, projectID)
	}
	l.waiters[projectID] = append(l.waiters[projectID], w)
	l.mu.Unlock()

	select {
	case <-w.ch:
		return l.once(), nil
	case <-ctx.Done():
		l.mu.Lock()
		select {
		case <-w.ch:
			l.mu.Unlock()
			l.release()
		default:
			w.gone = true
			l.mu.Unlock()
		}
		return nil, ctx.Err()
	}
}

func (l *Limiter) once() func() {
	var o sync.Once
	return func() { o.Do(l.release) }
}

func (l *Limiter) release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.active--
	l.grant()
}

// grant hands free slots to waiters, one project at a time in ring order.
func (l *Limiter) grant() {
	for l.active < l.limit && len(l.ring) > 0 {
		project := l.ring[0]
		l.ring = l.ring[1:]
		queue := l.waiters[project]
		var next *waiter
		for len(queue) > 0 {
			w := queue[0]
			queue = queue[1:]
			if !w.gone {
				next = w
				break
			}
		}
		if len(queue) > 0 {
			l.waiters[project] = queue
			l.ring = append(l.ring, project)
		} else {
			delete(l.waiters, project)
		}
		if next != nil {
			l.active++
			close(next.ch)
		}
	}
}

// Active returns how many slots are in use.
func (l *Limiter) Active() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.active
}
