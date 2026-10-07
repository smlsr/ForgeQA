package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/git"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

func newCache(t testing.TB, max int64, clk clock.Clock) *git.Cache {
	t.Helper()
	cache, err := git.NewCache(git.CacheConfig{Dir: filepath.Join(t.TempDir(), "cache"), MaxBytes: max, Git: newClient(t), Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	return cache
}

func TestGit_CacheDirFromEnv(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if got := git.CacheDirFromEnv(get); got != git.DefaultCacheDir {
		t.Errorf("default = %q", got)
	}
	env["QA_REPO_CACHE_DIR"] = "/data/repos"
	if got := git.CacheDirFromEnv(get); got != "/data/repos" {
		t.Errorf("env = %q", got)
	}
}

func TestGit_CacheAcquireClonesThenFetchesNewCommits(t *testing.T) {
	needGit(t)
	seed := seedRepo(t, "")
	bare := bareRemote(t, seed)
	cache := newCache(t, 0, nil)

	if _, ok := cache.Peek("p1", "org/repo"); ok {
		t.Fatalf("Peek found an entry before the first Acquire")
	}
	l1, err := cache.Acquire(bg, "p1", "org/repo", fileURL(bare), git.Options{Depth: 1})
	if err != nil {
		t.Fatalf("Acquire #1: %v", err)
	}
	defer l1.Release()
	if !strings.HasPrefix(l1.Dir, cache.Dir()) {
		t.Errorf("lease dir %q is outside the cache %q", l1.Dir, cache.Dir())
	}

	write(t, filepath.Join(seed, "new.txt"), "n")
	sh(t, seed, "add", "-A")
	sh(t, seed, "commit", "--quiet", "-m", "more")
	sh(t, seed, "push", "--quiet", bare, "main")

	l2, err := cache.Acquire(bg, "p1", "org/repo", fileURL(bare), git.Options{Depth: 1})
	if err != nil {
		t.Fatalf("Acquire #2: %v", err)
	}
	defer l2.Release()
	if l2.Dir != l1.Dir {
		t.Errorf("second Acquire returned %q, want the same clone %q", l2.Dir, l1.Dir)
	}
	if got := sh(t, l2.Dir, "rev-parse", "origin/main"); got != sh(t, bare, "rev-parse", "main") {
		t.Errorf("origin/main = %s: the second Acquire did not fetch", got)
	}
	if dir, ok := cache.Peek("p1", "org/repo"); !ok || dir != l1.Dir {
		t.Errorf("Peek = %q, %v", dir, ok)
	}
	if _, ok := cache.Peek("p2", "org/repo"); ok {
		t.Errorf("another project shares the entry")
	}
	if err := cache.Refresh(bg, "p1", "org/repo", fileURL(bare), git.Options{Depth: 1}); err != nil {
		t.Errorf("Refresh: %v", err)
	}
}

func TestGit_AC5_CacheEvictsLeastRecentlyUsedBySize(t *testing.T) {
	needGit(t)
	bare := bareRemote(t, seedRepo(t, ""))
	clk := clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))
	cache := newCache(t, 1<<40, clk)
	touch := func(name string) {
		t.Helper()
		l, err := cache.Acquire(bg, "p1", name, fileURL(bare), git.Options{})
		if err != nil {
			t.Fatal(err)
		}
		l.Release()
		clk.Advance(time.Minute)
	}
	for _, n := range []string{"a", "b", "c"} {
		touch(n)
	}
	touch("a") // a is now the most recently used, b the least
	total, err := cache.Size()
	if err != nil || total == 0 {
		t.Fatalf("Size = %d, %v", total, err)
	}

	small, err := git.NewCache(git.CacheConfig{Dir: cache.Dir(), MaxBytes: total * 2 / 3 * 11 / 10, Git: newClient(t), Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	removed, err := small.Evict(bg)
	if err != nil {
		t.Fatalf("Evict: %v", err)
	}
	if len(removed) != 1 {
		t.Fatalf("Evict removed %v, want exactly the least recently used entry", removed)
	}
	for name, want := range map[string]bool{"a": true, "b": false, "c": true} {
		if _, ok := small.Peek("p1", name); ok != want {
			t.Errorf("entry %s present = %v, want %v", name, ok, want)
		}
	}
	if got, _ := small.Size(); got > total*2/3*11/10 {
		t.Errorf("size %d after eviction is above the limit", got)
	}
}

func TestGit_AC5_CacheNeverEvictsALeasedEntry(t *testing.T) {
	needGit(t)
	bare := bareRemote(t, seedRepo(t, ""))
	clk := clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))
	cache := newCache(t, 1, clk)

	held, err := cache.Acquire(bg, "p1", "held", fileURL(bare), git.Options{})
	if err != nil {
		t.Fatalf("Acquire(held) with a 1 byte limit: %v", err)
	}
	clk.Advance(time.Minute)
	other, err := cache.Acquire(bg, "p1", "other", fileURL(bare), git.Options{})
	if err != nil {
		t.Fatalf("Acquire(other): %v", err)
	}
	other.Release()
	if removed, err := cache.Evict(bg); err != nil || len(removed) != 1 || !strings.Contains(removed[0], "other") {
		t.Errorf("Evict with one lease held = %v, %v; want only the released entry removed", removed, err)
	}
	if _, err := os.Stat(held.Dir); err != nil {
		t.Errorf("a leased entry was evicted: %v", err)
	}
	held.Release()
	held.Release() // idempotent
	if removed, err := cache.Evict(bg); err != nil || len(removed) != 1 || !strings.Contains(removed[0], "held") {
		t.Errorf("Evict after release = %v, %v; want the released entry removed", removed, err)
	}
}

func TestGit_CacheRejectsEmptyKeysAndFailedCloneLeavesNothing(t *testing.T) {
	needGit(t)
	cache := newCache(t, 0, nil)
	if _, err := cache.Acquire(bg, "", "r", "file:///nope", git.Options{}); err == nil {
		t.Errorf("Acquire with an empty project succeeded")
	}
	if _, err := cache.Acquire(bg, "p", "r", fileURL(filepath.Join(t.TempDir(), "missing.git")), git.Options{}); err == nil {
		t.Fatalf("Acquire of a missing remote succeeded")
	}
	if _, ok := cache.Peek("p", "r"); ok {
		t.Errorf("a failed clone left a usable entry")
	}
	if n, _ := cache.Size(); n != 0 {
		t.Errorf("failed clone left %d bytes", n)
	}
}
