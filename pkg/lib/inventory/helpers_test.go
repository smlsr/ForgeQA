package inventory_test

import (
	"context"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

var project = inventory.Project{ID: "p-hos", TenantID: "t-ttec"}

// mapSource is a repository held in memory. Every ref reads the same files, so
// a test edits them between two builds to play a new commit.
type mapSource struct{ files map[string]string }

func (m *mapSource) List(_ context.Context, _, dir string) ([]common.RepoFile, error) {
	seen := map[string]common.RepoFile{}
	for p := range m.files {
		rest := p
		if dir != "" {
			if !strings.HasPrefix(p, dir+"/") {
				continue
			}
			rest = strings.TrimPrefix(p, dir+"/")
		}
		first, _, nested := strings.Cut(rest, "/")
		child := first
		if dir != "" {
			child = dir + "/" + first
		}
		seen[child] = common.RepoFile{Path: child, IsDir: nested}
	}
	out := make([]common.RepoFile, 0, len(seen))
	for _, f := range seen {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (m *mapSource) Get(_ context.Context, _, file string) ([]byte, error) {
	s, ok := m.files[file]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return []byte(s), nil
}

// load copies a folder of testdata into a mapSource; sub selects a subfolder.
func load(t testing.TB, root, sub string) *mapSource {
	t.Helper()
	fsys := os.DirFS(root)
	if sub != "" {
		var err error
		if fsys, err = fs.Sub(fsys, sub); err != nil {
			t.Fatal(err)
		}
	}
	m := &mapSource{files: map[string]string{}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		m.files[path.Clean(p)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// countingParser counts how many files reach the parser.
type countingParser struct {
	inner inventory.Parser
	calls atomic.Int64
	files []string
}

func newCounting() *countingParser { return &countingParser{inner: inventory.NewParser()} }

func (c *countingParser) Parse(file string, src []byte) (inventory.Parsed, error) {
	c.calls.Add(1)
	c.files = append(c.files, file)
	return c.inner.Parse(file, src)
}

type rig struct {
	b     *inventory.Builder
	store *inventory.MemStore
	cache *fakes.ObjectStore
	clock *clock.Fake
}

func newRig(t testing.TB, cfg inventory.Config) *rig {
	t.Helper()
	r := &rig{store: inventory.NewMemStore(), cache: fakes.NewObjectStore(), clock: clock.NewFake(time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC))}
	cfg.Store, cfg.Clock = r.store, r.clock
	if cfg.Logger == nil {
		quiet := zerolog.Nop()
		cfg.Logger = &quiet
	}
	if cfg.Cache == nil {
		cfg.Cache = r.cache
	}
	b, err := inventory.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.b = b
	return r
}

func byName(t testing.TB, idx inventory.Index, file, name string) inventory.Entry {
	t.Helper()
	for _, e := range idx.Entries {
		if e.File == file && e.Name == name {
			return e
		}
	}
	t.Fatalf("no entry %s in %s; entries: %v", name, file, ids(idx))
	return inventory.Entry{}
}

func ids(idx inventory.Index) []string {
	out := make([]string, 0, len(idx.Entries))
	for _, e := range idx.Entries {
		out = append(out, e.ID)
	}
	return out
}

func filesOf(idx inventory.Index) []string {
	set := map[string]bool{}
	for _, e := range idx.Entries {
		set[e.File] = true
	}
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}
