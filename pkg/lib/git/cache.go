package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// EnvRepoCacheDir names the variable that sets the repository cache directory.
const EnvRepoCacheDir = "QA_REPO_CACHE_DIR"

// DefaultCacheMaxBytes is the size above which the least recently used
// repositories are deleted.
const DefaultCacheMaxBytes int64 = 2 << 30

var cacheID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CacheDirFromEnv returns QA_REPO_CACHE_DIR, or a directory under the system
// temp dir when it is unset.
func CacheDirFromEnv(getenv func(string) string) string {
	if v := strings.TrimSpace(getenv(EnvRepoCacheDir)); v != "" {
		return v
	}
	return filepath.Join(os.TempDir(), "forge-qa-repo-cache")
}

// Cache keeps one clone per project and repository, fetches it on demand and
// deletes the least recently used clones when the directory outgrows its size
// limit. A clone handed out by Acquire is never deleted or handed to a second
// caller until it is released.
type Cache struct {
	git      *Client
	root     string
	maxBytes int64
	depth    int
	clock    clock.Clock

	mu    sync.Mutex
	slots map[string]chan struct{}
}

// CacheOption tunes NewCache.
type CacheOption func(*Cache)

// WithMaxBytes sets the size limit of the cache directory.
func WithMaxBytes(n int64) CacheOption { return func(c *Cache) { c.maxBytes = n } }

// WithCloneDepth makes the cached clones shallow. Zero keeps the full history.
func WithCloneDepth(n int) CacheOption { return func(c *Cache) { c.depth = n } }

// WithCacheClock sets the clock that stamps the last use of a clone.
func WithCacheClock(k clock.Clock) CacheOption { return func(c *Cache) { c.clock = k } }

// NewCache returns a cache that stores clones under root and runs git through g.
func NewCache(g *Client, root string, opts ...CacheOption) (*Cache, error) {
	if g == nil || root == "" {
		return nil, invalid("a cache needs a git client and a directory")
	}
	c := &Cache{git: g, root: root, maxBytes: DefaultCacheMaxBytes, clock: clock.Real{}, slots: map[string]chan struct{}{}}
	for _, o := range opts {
		o(c)
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("git: cache dir: %w", err)
	}
	return c, nil
}

// Checkout is a cached clone held by one caller.
type Checkout struct {
	// Dir is the working tree. It is valid until Release.
	Dir string
	// SHA is the commit checked out.
	SHA string

	cache *Cache
	key   string
	meta  string
	url   string
	once  sync.Once
}

type cacheMeta struct {
	URL      string    `json:"url"`
	LastUsed time.Time `json:"lastUsed"`
}

func (c *Cache) paths(projectID, repoURL string) (key, dir, meta string, err error) {
	if !cacheID.MatchString(projectID) {
		return "", "", "", invalid("project id %q is not allowed", projectID)
	}
	if err := validURL(repoURL); err != nil {
		return "", "", "", err
	}
	sum := sha256.Sum256([]byte(repoURL))
	h := hex.EncodeToString(sum[:])[:16]
	return projectID + "/" + h, filepath.Join(c.root, projectID, h), filepath.Join(c.root, projectID, h+".json"), nil
}

func (c *Cache) slot(key string) chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.slots[key]
	if !ok {
		s = make(chan struct{}, 1)
		c.slots[key] = s
	}
	return s
}

// Acquire returns the cached clone of repoURL for projectID, cloning it on
// first use and fetching it afterwards, with ref checked out (empty keeps the
// current checkout). A remote branch name is checked out at its remote head;
// a shallow cache fetches a ref its clone does not hold yet.
// The caller must call Release.
func (c *Cache) Acquire(ctx context.Context, projectID, repoURL, ref string) (*Checkout, error) {
	key, dir, meta, err := c.paths(projectID, repoURL)
	if err != nil {
		return nil, err
	}
	if ref != "" {
		if err := validRev(ref); err != nil {
			return nil, err
		}
	}
	slot := c.slot(key)
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	co, err := c.prepare(ctx, key, dir, meta, repoURL, ref)
	if err != nil {
		<-slot
		return nil, err
	}
	return co, nil
}

func (c *Cache) prepare(ctx context.Context, key, dir, meta, repoURL, ref string) (*Checkout, error) {
	logger := log.FromCtx(ctx).With().Str("module", "git").Logger()
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		if err := c.git.Fetch(ctx, dir); err != nil {
			return nil, err
		}
		if err := c.git.Reset(ctx, dir); err != nil {
			return nil, err
		}
		logger.Debug().Msg("repo_cache_hit")
	} else {
		if err := os.RemoveAll(dir); err != nil {
			return nil, fmt.Errorf("git: cache clean: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0o750); err != nil {
			return nil, fmt.Errorf("git: cache dir: %w", err)
		}
		if err := c.git.CloneWith(ctx, repoURL, dir, "", CloneOptions{Depth: c.depth}); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		logger.Debug().Msg("repo_cache_miss")
	}
	if ref != "" {
		target := ref
		if sha, err := c.git.RevParse(ctx, dir, "origin/"+ref); err == nil {
			target = sha
		} else if c.depth > 0 {
			sha, err := c.git.FetchRef(ctx, dir, ref, c.depth)
			if err != nil {
				return nil, err
			}
			target = sha
		}
		if err := c.git.Checkout(ctx, dir, target); err != nil {
			return nil, err
		}
	}
	sha, err := c.git.HeadSha(ctx, dir)
	if err != nil {
		return nil, err
	}
	if err := c.touch(meta, repoURL); err != nil {
		return nil, err
	}
	return &Checkout{Dir: dir, SHA: sha, cache: c, key: key, meta: meta, url: repoURL}, nil
}

func (c *Cache) touch(meta, repoURL string) error {
	b, err := json.Marshal(cacheMeta{URL: repoURL, LastUsed: c.clock.Now().UTC()})
	if err != nil {
		return err
	}
	return fsx.AtomicWrite(meta, b, 0o600)
}

// Refresh fetches the cached clone, for a webhook or a poll that saw new commits.
func (c *Cache) Refresh(ctx context.Context, projectID, repoURL string) error {
	co, err := c.Acquire(ctx, projectID, repoURL, "")
	if err != nil {
		return err
	}
	co.Release()
	return nil
}

// Release hands the clone back and trims the cache. It is safe to call twice.
func (co *Checkout) Release() {
	co.once.Do(func() {
		_ = co.cache.touch(co.meta, co.url)
		<-co.cache.slot(co.key)
		_ = co.cache.Evict(context.Background())
	})
}

type cacheEntry struct {
	key  string
	dir  string
	meta string
	size int64
	used time.Time
}

// Evict deletes the least recently used clones, skipping any that is held,
// until the cache fits its size limit.
func (c *Cache) Evict(_ context.Context) error {
	metas, err := filepath.Glob(filepath.Join(c.root, "*", "*.json"))
	if err != nil {
		return err
	}
	var (
		entries []cacheEntry
		total   int64
	)
	for _, m := range metas {
		b, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		var cm cacheMeta
		if json.Unmarshal(b, &cm) != nil {
			continue
		}
		dir := strings.TrimSuffix(m, ".json")
		size, err := dirSize(dir)
		if err != nil {
			continue
		}
		key := filepath.Base(filepath.Dir(m)) + "/" + filepath.Base(dir)
		entries = append(entries, cacheEntry{key: key, dir: dir, meta: m, size: size, used: cm.LastUsed})
		total += size
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].used.Before(entries[j].used) })
	for _, e := range entries {
		if total <= c.maxBytes {
			break
		}
		slot := c.slot(e.key)
		select {
		case slot <- struct{}{}:
		default:
			continue
		}
		err := os.RemoveAll(e.dir)
		if err == nil {
			err = os.Remove(e.meta)
		}
		<-slot
		if err != nil {
			return fmt.Errorf("git: cache evict: %w", err)
		}
		total -= e.size
	}
	return nil
}

// Size returns the bytes the cached clones occupy.
func (c *Cache) Size() (int64, error) { return dirSize(c.root) }

func dirSize(dir string) (int64, error) {
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			n += info.Size()
		}
		return nil
	})
	return n, err
}
