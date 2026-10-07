package config

import (
	"context"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// DefaultCacheTTL is how long Loader keeps a project's configuration.
const DefaultCacheTTL = 30 * time.Second

type loaded struct {
	cfg     Config
	sources Sources
	at      time.Time
}

// Loader is the worker's read path: Effective with a cache. An entry lives for
// TTL or until com.forgeqa.config.revised names its project.
type Loader struct {
	Engine *Engine
	// TTL is the cache lifetime; zero means DefaultCacheTTL.
	TTL time.Duration
	// Clock is the time source; nil means the real clock.
	Clock clock.Clock

	mu      sync.Mutex
	entries map[string]loaded
	// generation counts invalidations per project, so a load that raced with
	// one is not cached.
	generation map[string]int
}

func (l *Loader) now() time.Time {
	if l.Clock != nil {
		return l.Clock.Now()
	}
	return time.Now()
}

func (l *Loader) ttl() time.Duration {
	if l.TTL > 0 {
		return l.TTL
	}
	return DefaultCacheTTL
}

// Load returns the effective configuration of projectID.
func (l *Loader) Load(ctx context.Context, projectID string) (Config, Sources, error) {
	l.mu.Lock()
	if e, ok := l.entries[projectID]; ok && l.now().Sub(e.at) < l.ttl() {
		l.mu.Unlock()
		return e.cfg, e.sources, nil
	}
	gen := l.generation[projectID]
	l.mu.Unlock()

	cfg, sources, err := l.Engine.Effective(ctx, projectID)
	if err != nil {
		return Config{}, nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.generation[projectID] == gen {
		if l.entries == nil {
			l.entries = map[string]loaded{}
		}
		l.entries[projectID] = loaded{cfg: cfg, sources: sources, at: l.now()}
	}
	return cfg, sources, nil
}

// Invalidate drops the cached configuration of projectID.
func (l *Loader) Invalidate(projectID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, projectID)
	if l.generation == nil {
		l.generation = map[string]int{}
	}
	l.generation[projectID]++
}

// Subscriber is the part of bus.Subscriber that Subscribe uses.
type Subscriber interface {
	Handle(eventType string, h bus.Handler) error
}

// Subscribe makes com.forgeqa.config.revised invalidate the project it names.
func (l *Loader) Subscribe(s Subscriber) error {
	return s.Handle(bus.TypeConfigRevised, func(_ context.Context, evt bus.CloudEvent) error {
		var d struct {
			ProjectID string `json:"projectId"`
		}
		if err := evt.DecodeData(&d); err != nil {
			return err
		}
		l.Invalidate(d.ProjectID)
		return nil
	})
}
