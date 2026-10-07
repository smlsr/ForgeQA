package scout_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/scout"
)

// fixtureNames are the six systems under test, mirroring FORGEQA/spec/FIXTURES.md.
var fixtureNames = []string{"web-app", "api-service", "go-service", "logger-service", "voice-mock", "python-service"}

func fixtureRepo(t testing.TB, name string) scout.Repo {
	t.Helper()
	dir := filepath.Join("testdata", "fixtures", name)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return scout.Repo{Name: name, SCM: common.ScmLocalFs, FS: os.DirFS(dir)}
}

func scanFixture(t testing.TB, name string, opts scout.Options) scout.Report {
	t.Helper()
	rep, err := scout.Scan(context.Background(), "p-test", []scout.Repo{fixtureRepo(t, name)}, opts)
	if err != nil {
		t.Fatalf("scan %s: %v", name, err)
	}
	return rep
}

func scanMap(t testing.TB, files map[string]string, opts scout.Options) scout.Report {
	t.Helper()
	m := fstest.MapFS{}
	for p, c := range files {
		m[p] = &fstest.MapFile{Data: []byte(c)}
	}
	rep, err := scout.Scan(context.Background(), "p-test", []scout.Repo{{Name: "mem", FS: m}}, opts)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	return rep
}

func proposal(rep scout.Report, kind, section, body string) (common.ScoutProposal, bool) {
	for _, p := range rep.Proposals {
		if p.Kind == kind && p.Section == section && p.Body == body {
			return p, true
		}
	}
	return common.ScoutProposal{}, false
}

func proposalWithPrefix(rep scout.Report, kind, prefix string) bool {
	for _, p := range rep.Proposals {
		if p.Kind == kind && len(p.Body) >= len(prefix) && p.Body[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

func hasSkill(rep scout.Report, key string) bool {
	_, ok := proposal(rep, "skill", "", key)
	return ok
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func diffEntry(rep scout.Report, kind, section string) (scout.DiffEntry, bool) {
	for _, d := range rep.Diff {
		if d.Kind == kind && d.Section == section {
			return d, true
		}
	}
	return scout.DiffEntry{}, false
}

// tickClock advances one step every time it is read, so a budget counts reads.
type tickClock struct {
	mu   sync.Mutex
	now  time.Time
	step time.Duration
}

func newTickClock(step time.Duration) *tickClock {
	return &tickClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: step}
}

func (c *tickClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.now
	c.now = c.now.Add(c.step)
	return t
}

func (c *tickClock) Sleep(context.Context, time.Duration) error { return nil }

func (c *tickClock) elapsed() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now.Sub(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
}

// slowFS delays every directory read, to model a connector or a cold disk.
type slowFS struct {
	fs.FS
	delay time.Duration
}

func (s slowFS) ReadDir(name string) ([]fs.DirEntry, error) {
	time.Sleep(s.delay)
	return fs.ReadDir(s.FS, name)
}

// bigTree is a repository with dirs x filesPer files, all unremarkable.
func bigTree(dirs, filesPer int) fstest.MapFS {
	m := fstest.MapFS{"go.mod": &fstest.MapFile{Data: []byte("module example.com/big\n\ngo 1.23\n")}}
	for d := 0; d < dirs; d++ {
		for f := 0; f < filesPer; f++ {
			m[fmt.Sprintf("pkg/p%d/f%d.go", d, f)] = &fstest.MapFile{Data: []byte("package p\n")}
		}
	}
	return m
}
