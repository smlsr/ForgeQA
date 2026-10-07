package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Cache configuration.
const (
	// CacheDirEnv names the directory that holds the repository cache.
	CacheDirEnv = "QA_REPO_CACHE_DIR"
	// DefaultCacheDir is used when CacheDirEnv is unset.
	DefaultCacheDir = "/var/lib/forge-qa/repos"
	// DefaultCacheMaxBytes is the size above which least recently used clones are evicted.
	DefaultCacheMaxBytes int64 = 5 << 30
)

const (
	cacheRepoDir  = "repo"
	cacheUsedFile = "used"
)

// CacheDirFromEnv returns QA_REPO_CACHE_DIR, or DefaultCacheDir when it is unset.
func CacheDirFromEnv(getenv func(string) string) string {
	if v := getenv(CacheDirEnv); v != "" {
		return v
	}
	return DefaultCacheDir
}

// CacheConfig builds a Cache.
type CacheConfig struct {
	// Dir is the cache root; empty means DefaultCacheDir.
	Dir string
	// MaxBytes is the size limit; 0 means DefaultCacheMaxBytes.
	MaxBytes int64
	// Git runs the clones and fetches; nil means a Client with the defaults.
	Git *Client
	// Clock stamps the last use of an entry; nil means the wall clock.
	Clock clock.Clock
}

// Cache keeps one clone per project and repository under one directory. Acquire
// clones or fetches and hands the clone out with a lease; Evict removes the
// least recently used entries that nobody holds until the directory is within
// MaxBytes. One process owns a cache directory.
type Cache struct {
	dir   string
	max   int64
	git   *Client
	clock clock.Clock

	mu    sync.Mutex
	pins  map[string]int
	locks map[string]*sync.Mutex
}

// NewCache creates the cache directory if needed.
func NewCache(cfg CacheConfig) (*Cache, error) {
	c := &Cache{
		dir: cfg.Dir, max: cfg.MaxBytes, git: cfg.Git, clock: cfg.Clock,
		pins: map[string]int{}, locks: map[string]*sync.Mutex{},
	}
	if c.dir == "" {
		c.dir = DefaultCacheDir
	}
	if c.max <= 0 {
		c.max = DefaultCacheMaxBytes
	}
	if c.git == nil {
		c.git = New(Config{})
	}
	if c.clock == nil {
		c.clock = clock.Real{}
	}
	abs, err := filepath.Abs(c.dir)
	if err != nil {
		return nil, fmt.Errorf("git cache: %w", err)
	}
	c.dir = abs
	if err := os.MkdirAll(c.dir, 0o750); err != nil {
		return nil, fmt.Errorf("git cache: %w", err)
	}
	return c, nil
}

// Dir returns the cache root.
func (c *Cache) Dir() string { return c.dir }

// Lease is a held cache entry. Dir stays valid until Release is called.
type Lease struct {
	Dir     string
	release func()
	once    sync.Once
}

// Release lets the cache evict the entry again. It is safe to call twice.
func (l *Lease) Release() { l.once.Do(l.release) }

// entry returns the entry directory of a project and repository.
func (c *Cache) entry(projectID, repo string) (string, error) {
	if projectID == "" || repo == "" {
		return "", fmt.Errorf("%w: project and repository are required", ports.ErrInvalid)
	}
	return filepath.Join(c.dir, entryName(projectID), entryName(repo)), nil
}

// entryName is a readable, unique, path-safe name: the value with unsafe
// characters replaced, plus a short hash of the original.
func entryName(s string) string {
	safe := make([]byte, 0, len(s))
	for i := 0; i < len(s) && len(safe) < 48; i++ {
		ch := s[i]
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_' {
			safe = append(safe, ch)
		} else {
			safe = append(safe, '_')
		}
	}
	sum := sha256.Sum256([]byte(s))
	return string(safe) + "-" + hex.EncodeToString(sum[:4])
}

func (c *Cache) lockFor(entry string) *sync.Mutex {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.locks[entry]
	if l == nil {
		l = &sync.Mutex{}
		c.locks[entry] = l
	}
	return l
}

func (c *Cache) pin(entry string) {
	c.mu.Lock()
	c.pins[entry]++
	c.mu.Unlock()
}

func (c *Cache) unpin(entry string) {
	c.mu.Lock()
	if c.pins[entry]--; c.pins[entry] <= 0 {
		delete(c.pins, entry)
	}
	c.mu.Unlock()
}

// Acquire returns the clone of url for the project, cloning it on first use and
// fetching it on every later one, and holds it against eviction until the lease
// is released. o carries the clone depth and the short-lived token.
func (c *Cache) Acquire(ctx context.Context, projectID, repo, url string, o Options) (*Lease, error) {
	entry, err := c.entry(projectID, repo)
	if err != nil {
		return nil, err
	}
	c.pin(entry)
	lease := &Lease{Dir: filepath.Join(entry, cacheRepoDir), release: func() { c.unpin(entry) }}
	if err := c.sync(ctx, entry, url, o); err != nil {
		lease.Release()
		return nil, err
	}
	if _, err := c.Evict(ctx); err != nil {
		l := log.FromCtx(ctx)
		l.Warn().Str("module", "git").Err(err).Msg("repo_cache_evict_failed")
	}
	return lease, nil
}

// Refresh fetches the cached clone, or clones it when absent, without holding it.
// Webhook and poll handlers call it when a repository changed.
func (c *Cache) Refresh(ctx context.Context, projectID, repo, url string, o Options) error {
	l, err := c.Acquire(ctx, projectID, repo, url, o)
	if err != nil {
		return err
	}
	l.Release()
	return nil
}

// Peek returns the directory of a cached clone without touching the network or the last-use time.
func (c *Cache) Peek(projectID, repo string) (string, bool) {
	entry, err := c.entry(projectID, repo)
	if err != nil {
		return "", false
	}
	dir := filepath.Join(entry, cacheRepoDir)
	if st, err := os.Stat(filepath.Join(dir, ".git")); err != nil || !st.IsDir() {
		return "", false
	}
	return dir, true
}

func (c *Cache) sync(ctx context.Context, entry, url string, o Options) error {
	lock := c.lockFor(entry)
	lock.Lock()
	defer lock.Unlock()

	if err := os.MkdirAll(entry, 0o750); err != nil {
		return fmt.Errorf("git cache: %w", err)
	}
	repoDir := filepath.Join(entry, cacheRepoDir)
	if _, err := os.Stat(filepath.Join(repoDir, ".git")); err == nil {
		if err := c.git.FetchOpts(ctx, repoDir, o); err != nil {
			return err
		}
	} else {
		// A clone that died halfway leaves a directory without .git/HEAD behind: start clean.
		_ = os.RemoveAll(repoDir)
		tmp, err := os.MkdirTemp(entry, "clone-")
		if err != nil {
			return fmt.Errorf("git cache: %w", err)
		}
		work := filepath.Join(tmp, cacheRepoDir)
		if err := c.git.CloneOpts(ctx, url, work, "", o); err != nil {
			_ = os.RemoveAll(tmp)
			return err
		}
		if err := os.Rename(work, repoDir); err != nil {
			_ = os.RemoveAll(tmp)
			return fmt.Errorf("git cache: %w", err)
		}
		_ = os.RemoveAll(tmp)
	}
	return c.touch(entry)
}

func (c *Cache) touch(entry string) error {
	used := filepath.Join(entry, cacheUsedFile)
	if err := os.WriteFile(used, nil, 0o600); err != nil {
		return fmt.Errorf("git cache: %w", err)
	}
	now := c.clock.Now()
	if err := os.Chtimes(used, now, now); err != nil {
		return fmt.Errorf("git cache: %w", err)
	}
	return nil
}

type cacheEntry struct {
	dir  string
	used time.Time
	size int64
}

// Size returns the bytes the cache occupies.
func (c *Cache) Size() (int64, error) {
	entries, err := c.entries()
	var total int64
	for _, e := range entries {
		total += e.size
	}
	return total, err
}

func (c *Cache) entries() ([]cacheEntry, error) {
	var out []cacheEntry
	projects, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, fmt.Errorf("git cache: %w", err)
	}
	for _, p := range projects {
		if !p.IsDir() {
			continue
		}
		repos, err := os.ReadDir(filepath.Join(c.dir, p.Name()))
		if err != nil {
			return out, fmt.Errorf("git cache: %w", err)
		}
		for _, r := range repos {
			if !r.IsDir() {
				continue
			}
			dir := filepath.Join(c.dir, p.Name(), r.Name())
			e := cacheEntry{dir: dir, size: dirSize(dir)}
			if st, err := os.Stat(filepath.Join(dir, cacheUsedFile)); err == nil {
				e.used = st.ModTime()
			}
			out = append(out, e)
		}
	}
	return out, nil
}

func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			n += info.Size()
		}
		return nil
	})
	return n
}

// Evict removes entries, least recently used first, until the cache is within
// MaxBytes. Entries with an unreleased lease are kept. It returns the entry
// directories it removed.
func (c *Cache) Evict(ctx context.Context) ([]string, error) {
	entries, err := c.entries()
	if err != nil {
		return nil, err
	}
	var total int64
	for _, e := range entries {
		total += e.size
	}
	if total <= c.max {
		return nil, nil
	}
	sort.Slice(entries, func(i, j int) bool {
		if !entries[i].used.Equal(entries[j].used) {
			return entries[i].used.Before(entries[j].used)
		}
		return entries[i].dir < entries[j].dir
	})
	var removed []string
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range entries {
		if total <= c.max {
			break
		}
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		if c.pins[e.dir] > 0 {
			continue
		}
		if err := os.RemoveAll(e.dir); err != nil {
			return removed, fmt.Errorf("git cache: evict %s: %w", filepath.Base(e.dir), err)
		}
		_ = os.Remove(filepath.Dir(e.dir))
		total -= e.size
		removed = append(removed, e.dir)
	}
	return removed, nil
}
