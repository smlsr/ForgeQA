package scout

import (
	"context"
	"io"
	"io/fs"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Reasons a scan is truncated.
const (
	truncTime  = "time_budget"
	truncFiles = "file_limit"
	truncDepth = "depth"
)

// budget is the shared time and truncation state of one scan.
type budget struct {
	clk      clock.Clock
	deadline time.Time
	why      string
}

func (b *budget) expired() bool {
	if b.why == truncTime {
		return true
	}
	if b.clk.Now().After(b.deadline) {
		b.why = truncTime
		return true
	}
	return false
}

// mark records a truncation reason; the first time reason wins over limits.
func (b *budget) mark(why string) {
	if b.why == "" || why == truncTime {
		b.why = why
	}
}

// limits are the walker caps.
type limits struct {
	files int
	depth int
}

// tree is the file listing of one repository.
type tree struct {
	repo   Repo
	files  []string
	dirs   []string
	fileOf map[string]bool
	dirOf  map[string]bool
}

func (t *tree) hasFile(p string) bool { return t.fileOf[p] }

// walk lists the repository, skipping ignored directories and symlinks. It stops
// at the time budget or a limit and records why; what was listed so far is kept.
func walk(ctx context.Context, repo Repo, tb *Tables, b *budget, lim limits) (*tree, error) {
	t := &tree{repo: repo, fileOf: map[string]bool{}, dirOf: map[string]bool{}}
	err := fs.WalkDir(repo.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if b.expired() {
			return fs.SkipAll
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == "." {
			return nil
		}
		if d.IsDir() {
			if tb.ignored(d.Name()) {
				return fs.SkipDir
			}
			if strings.Count(p, "/") >= lim.depth {
				b.mark(truncDepth)
				return fs.SkipDir
			}
			t.dirs = append(t.dirs, p)
			t.dirOf[p] = true
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if len(t.files) >= lim.files {
			b.mark(truncFiles)
			return fs.SkipAll
		}
		t.files = append(t.files, p)
		t.fileOf[p] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(t.files)
	sort.Strings(t.dirs)
	return t, nil
}

// read returns the head of a file, at most maxReadBytes, or false when the
// budget is spent or the file cannot be read.
func (t *tree) read(b *budget, p string) ([]byte, bool) {
	if b.expired() {
		return nil, false
	}
	f, err := t.repo.FS.Open(p)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxReadBytes))
	if err != nil {
		return nil, false
	}
	return data, true
}
