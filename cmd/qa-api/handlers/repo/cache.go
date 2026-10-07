package repo

import (
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// CacheTTL is how long a read is served from memory.
const CacheTTL = 60 * time.Second

const maxCacheEntries = 2048

type cacheEntry struct {
	value   any
	expires time.Time
}

// cache keeps successful reads for CacheTTL, keyed by project, repo, operation,
// ref and path. Errors are never stored.
type cache struct {
	mu    sync.Mutex
	clock clock.Clock
	ttl   time.Duration
	m     map[string]cacheEntry
}

func newCache(c clock.Clock, ttl time.Duration) *cache {
	return &cache{clock: c, ttl: ttl, m: map[string]cacheEntry{}}
}

func cacheKey(project, repo string, parts ...string) string {
	return project + "\x00" + repo + "\x00" + strings.Join(parts, "\x00")
}

func (c *cache) get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok {
		return nil, false
	}
	if !c.clock.Now().Before(e.expires) {
		delete(c.m, key)
		return nil, false
	}
	return e.value, true
}

func (c *cache) set(key string, v any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock.Now()
	if len(c.m) >= maxCacheEntries {
		for k, e := range c.m {
			if !now.Before(e.expires) {
				delete(c.m, k)
			}
		}
		if len(c.m) >= maxCacheEntries {
			c.m = map[string]cacheEntry{}
		}
	}
	c.m[key] = cacheEntry{value: v, expires: now.Add(c.ttl)}
}

// invalidate drops every entry of one repository of one project.
func (c *cache) invalidate(project, repo string) {
	prefix := cacheKey(project, repo)
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if strings.HasPrefix(k, prefix) {
			delete(c.m, k)
		}
	}
}

// cached returns the stored value for key or loads, stores and returns it.
func cached[T any](c *cache, key string, load func() (T, error)) (T, error) {
	if v, ok := c.get(key); ok {
		if t, ok := v.(T); ok {
			return t, nil
		}
	}
	v, err := load()
	if err != nil {
		var zero T
		return zero, err
	}
	c.set(key, v)
	return v, nil
}
