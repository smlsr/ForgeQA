package code

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

type countingParser struct {
	Parser
	version string
	parsed  int
}

func (c *countingParser) Version() string { return c.version }
func (c *countingParser) Parse(l Language, p string, src []byte) (FileIndex, error) {
	c.parsed++
	return c.Parser.Parse(l, p, src)
}

func TestCode_AC6_indexIsCachedPerCommit(t *testing.T) {
	ctx := context.Background()
	store := fakes.NewObjectStore()
	files := mapFS(map[string]string{"a.go": "package a\nfunc A() { B() }\nfunc B() {}\n", "go.mod": "module example.com/a\n"})
	p := &countingParser{Parser: DefaultParser(), version: "v1"}
	x := &Indexer{Parser: p, Store: store, Namespace: "proj1"}

	cold, err := x.Load(ctx, "abc123", files)
	if err != nil || cold.Cached || cold.CacheErr != nil {
		t.Fatalf("cold = %+v, %v", cold, err)
	}
	if p.parsed != 1 {
		t.Fatalf("cold parsed %d files", p.parsed)
	}
	warm, err := x.Load(ctx, "abc123", files)
	if err != nil || !warm.Cached {
		t.Fatalf("warm = %+v, %v", warm, err)
	}
	if p.parsed != 1 {
		t.Errorf("a warm load parsed %d more files", p.parsed-1)
	}
	if got := names(warm.Index.Callers("B")); !equalStrings(got, []string{"A"}) {
		t.Errorf("warm index callers of B = %v", got)
	}
	if m := warm.Index.Modules(); m["."] != "example.com/a" {
		t.Errorf("modules = %v", m)
	}

	other, _ := x.Load(ctx, "def456", files)
	if other.Cached {
		t.Error("another commit must not hit the cache")
	}
	p.version = "v2"
	bumped, _ := x.Load(ctx, "abc123", files)
	if bumped.Cached {
		t.Error("a new parser version must not hit the old cache")
	}
	if key := x.CacheKey("abc123"); !strings.HasPrefix(key, "code-index/proj1/") || strings.Contains(key, "abc123") {
		t.Errorf("cache key %q must be a hash under the namespace", key)
	}
}

func TestCode_cacheSkippedWithoutCommitOrStore(t *testing.T) {
	ctx := context.Background()
	files := mapFS(map[string]string{"a.go": "package a\n"})
	store := fakes.NewObjectStore()
	if r, _ := (&Indexer{Store: store}).Load(ctx, "", files); r.Cached {
		t.Error("an empty commit is never cached")
	}
	if page, _ := store.List(ctx, "code-index/", ""); len(page.Items) != 0 {
		t.Errorf("an empty commit wrote %v", page.Items)
	}
	if r, err := (&Indexer{}).Load(ctx, "abc", files); err != nil || r.Cached {
		t.Errorf("no store: %+v, %v", r, err)
	}
}

type brokenStore struct{ ports.ObjectStore }

func (*brokenStore) Get(context.Context, string) (io.ReadCloser, common.ObjectInfo, error) {
	return nil, common.ObjectInfo{}, errors.New("store down")
}

func TestCode_cacheErrorNeverFailsTheLoad(t *testing.T) {
	store := &brokenStore{ObjectStore: fakes.NewObjectStore()}
	r, err := (&Indexer{Store: store}).Load(context.Background(), "abc", mapFS(map[string]string{"a.go": "package a\nfunc A() {}\n"}))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if r.CacheErr == nil || r.Index == nil || len(r.Index.Symbols()) != 1 {
		t.Errorf("result = %+v", r)
	}
}

func TestCode_corruptCacheEntryIsRebuilt(t *testing.T) {
	ctx := context.Background()
	store := fakes.NewObjectStore()
	x := &Indexer{Store: store}
	raw, _ := json.Marshal(map[string]any{"commit": "abc", "files": "oops"})
	if _, err := store.Put(ctx, x.CacheKey("abc"), strings.NewReader(string(raw)), int64(len(raw)), "application/json"); err != nil {
		t.Fatal(err)
	}
	r, err := x.Load(ctx, "abc", mapFS(map[string]string{"a.go": "package a\nfunc A() {}\n"}))
	if err != nil || r.Cached || r.CacheErr == nil {
		t.Errorf("corrupt entry: %+v, %v", r, err)
	}
}
