package git_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/git"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

func smallRemote(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	sh(t, root, "init", "--quiet", "-b", "main", work)
	write(t, work, "README.md", name)
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", name)
	bare := filepath.Join(root, name+".git")
	sh(t, root, "clone", "--quiet", "--bare", work, bare)
	return fileURL(bare)
}

func TestCache_DirFromEnv(t *testing.T) {
	if got := git.CacheDirFromEnv(func(k string) string {
		if k == "QA_REPO_CACHE_DIR" {
			return " /srv/qa-cache "
		}
		return ""
	}); got != "/srv/qa-cache" {
		t.Errorf("CacheDirFromEnv = %q", got)
	}
	if got := git.CacheDirFromEnv(func(string) string { return "" }); got == "" {
		t.Errorf("CacheDirFromEnv without the variable is empty")
	}
}

func TestCache_AC5_HitFetchesAndMissClones(t *testing.T) {
	hermetic(t)
	url := smallRemote(t, "one")
	c, err := git.NewCache(newClient(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.Acquire(ctx(), "HOS", url, "main")
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	dir, sha := first.Dir, first.SHA
	first.Release()
	first.Release()

	bare := filepath.Clean(url[len("file://"):])
	pusher := filepath.Join(t.TempDir(), "p")
	sh(t, t.TempDir(), "clone", "--quiet", bare, pusher)
	write(t, pusher, "more.txt", "m")
	sh(t, pusher, "add", "-A")
	sh(t, pusher, "commit", "--quiet", "-m", "more")
	sh(t, pusher, "push", "--quiet", "origin", "main")

	second, err := c.Acquire(ctx(), "HOS", url, "main")
	if err != nil {
		t.Fatalf("second Acquire: %v", err)
	}
	defer second.Release()
	if second.Dir != dir {
		t.Errorf("a second Acquire cloned again: %s vs %s", second.Dir, dir)
	}
	if second.SHA == sha || second.SHA != sh(t, bare, "rev-parse", "main") {
		t.Errorf("second Acquire at %s, want the new remote head", second.SHA)
	}
}

func TestCache_AC5_LeastRecentlyUsedGoesFirstAndHeldClonesStay(t *testing.T) {
	hermetic(t)
	root := t.TempDir()
	urls := []string{smallRemote(t, "a"), smallRemote(t, "b"), smallRemote(t, "c")}
	clk := clock.NewFake(time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC))

	probe, err := git.NewCache(newClient(t), root, git.WithCacheClock(clk), git.WithMaxBytes(1<<40))
	if err != nil {
		t.Fatal(err)
	}
	dirs := make([]string, len(urls))
	for i, u := range urls {
		co, err := probe.Acquire(ctx(), "P", u, "main")
		if err != nil {
			t.Fatal(err)
		}
		dirs[i] = co.Dir
		co.Release()
		clk.Advance(time.Minute)
	}
	total, err := probe.Size()
	if err != nil {
		t.Fatal(err)
	}

	limit := total * 3 / 4
	small, err := git.NewCache(newClient(t), root, git.WithCacheClock(clk), git.WithMaxBytes(limit))
	if err != nil {
		t.Fatal(err)
	}
	held, err := small.Acquire(ctx(), "P", urls[0], "main")
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance(time.Minute)
	// a is the oldest but is held, so b goes first; c is the newest and stays.
	if err := small.Evict(ctx()); err != nil {
		t.Fatal(err)
	}
	if !exists(dirs[0]) {
		t.Errorf("a held clone was evicted")
	}
	if exists(dirs[1]) {
		t.Errorf("the least recently used free clone survived")
	}
	held.Release()
	if size, _ := small.Size(); size > limit {
		t.Errorf("cache is %d bytes, over its limit of %d", size, limit)
	}
	if !exists(dirs[0]) || !exists(dirs[2]) {
		t.Errorf("the two most recently used clones must stay")
	}
	again, err := small.Acquire(ctx(), "P", urls[1], "main")
	if err != nil {
		t.Fatalf("an evicted clone cannot be fetched again: %v", err)
	}
	again.Release()
}

func TestCache_AcquireWaitsForTheHolder(t *testing.T) {
	hermetic(t)
	url := smallRemote(t, "w")
	c, err := git.NewCache(newClient(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	co, err := c.Acquire(ctx(), "P", url, "main")
	if err != nil {
		t.Fatal(err)
	}
	waitCtx, cancel := context.WithTimeout(ctx(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.Acquire(waitCtx, "P", url, "main"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Acquire of a held clone = %v, want the context deadline", err)
	}
	co.Release()
	next, err := c.Acquire(ctx(), "P", url, "main")
	if err != nil {
		t.Fatalf("Acquire after Release: %v", err)
	}
	next.Release()
}

func TestCache_RejectsBadProjectAndURL(t *testing.T) {
	hermetic(t)
	c, err := git.NewCache(newClient(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Acquire(ctx(), "../escape", "file:///x", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("project ../escape = %v, want ErrInvalid", err)
	}
	if _, err := c.Acquire(ctx(), "P", "--upload-pack=x", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("option-like url = %v, want ErrInvalid", err)
	}
	if _, err := c.Acquire(ctx(), "P", fileURL(filepath.Join(t.TempDir(), "none.git")), "main"); err == nil {
		t.Errorf("Acquire of a missing repository succeeded")
	}
	if _, err := git.NewCache(nil, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("NewCache(nil) = %v, want ErrInvalid", err)
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestCache_AC5_ShallowCacheChecksOutRequestedRefOnFirstAcquire(t *testing.T) {
	hermetic(t)
	url := smallRemote(t, "shallow")
	bare := filepath.Clean(url[len("file://"):])
	pusher := filepath.Join(t.TempDir(), "p")
	sh(t, t.TempDir(), "clone", "--quiet", bare, pusher)
	sh(t, pusher, "checkout", "--quiet", "-b", "qa/run-1")
	write(t, pusher, "qa.txt", "qa")
	sh(t, pusher, "add", "-A")
	sh(t, pusher, "commit", "--quiet", "-m", "qa one")
	write(t, pusher, "qa2.txt", "qa2")
	sh(t, pusher, "add", "-A")
	sh(t, pusher, "commit", "--quiet", "-m", "qa two")
	sh(t, pusher, "tag", "v1")
	sh(t, pusher, "push", "--quiet", "origin", "qa/run-1", "v1")
	want := sh(t, bare, "rev-parse", "qa/run-1")

	c, err := git.NewCache(newClient(t), t.TempDir(), git.WithCloneDepth(1))
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.Acquire(ctx(), "HOS", url, "qa/run-1")
	if err != nil {
		t.Fatalf("first Acquire of a branch on a shallow cache: %v", err)
	}
	if first.SHA != want {
		t.Errorf("checked out %s, want the head of qa/run-1 %s", first.SHA, want)
	}
	if _, err := os.Stat(filepath.Join(first.Dir, "qa2.txt")); err != nil {
		t.Errorf("branch content missing: %v", err)
	}
	first.Release()

	second, err := c.Acquire(ctx(), "HOS", url, "main")
	if err != nil {
		t.Fatalf("Acquire of the default branch: %v", err)
	}
	second.Release()

	tag, err := c.Acquire(ctx(), "HOS", url, "v1")
	if err != nil {
		t.Fatalf("Acquire of a tag on a shallow cache: %v", err)
	}
	defer tag.Release()
	if tag.SHA != want {
		t.Errorf("tag checked out %s, want %s", tag.SHA, want)
	}
}
