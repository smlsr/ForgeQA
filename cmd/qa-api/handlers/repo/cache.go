package repo

import (
	"sync"
	"time"
)

const (
	cacheMaxEntries = 512
	cacheMaxBytes   = 32 << 20
)

type cacheEntry struct {
	body    []byte
	expires time.Time
	project string
}

// cache holds encoded 200 responses for CacheTTL. It is bounded by entry count
// and by bytes; an entry too large to share the budget is not kept.
type cache struct {
	now   func() time.Time
	mu    sync.Mutex
	items map[string]cacheEntry
	bytes int
}

func newCache(now func() time.Time) *cache {
	return &cache{now: now, items: map[string]cacheEntry{}}
}

func (c *cache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok {
		return nil, false
	}
	if !c.now().Before(e.expires) {
		c.drop(key)
		return nil, false
	}
	return e.body, true
}

func (c *cache) put(project, key string, body []byte) {
	if len(body) > cacheMaxBytes/4 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.drop(key)
	now := c.now()
	for k, e := range c.items {
		if !now.Before(e.expires) {
			c.drop(k)
		}
	}
	for len(c.items) >= cacheMaxEntries || c.bytes+len(body) > cacheMaxBytes {
		oldest, found := "", false
		var at time.Time
		for k, e := range c.items {
			if !found || e.expires.Before(at) {
				oldest, at, found = k, e.expires, true
			}
		}
		if !found {
			break
		}
		c.drop(oldest)
	}
	c.items[key] = cacheEntry{body: body, expires: now.Add(CacheTTL), project: project}
	c.bytes += len(body)
}

// forget drops every entry of project, after a write that changes what the
// reads would show.
func (c *cache) forget(project string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.items {
		if e.project == project {
			c.drop(k)
		}
	}
}

func (c *cache) drop(key string) {
	if e, ok := c.items[key]; ok {
		c.bytes -= len(e.body)
		delete(c.items, key)
	}
}
