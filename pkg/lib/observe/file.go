package observe

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxFileBytes = 16 << 20

// File answers log assertions from log files collected from the sandbox. Lines
// carry their own timestamp when they have one (JSON "time", "ts" or
// "timestamp", logfmt time=, or an RFC 3339 first token); a line without one
// belongs to every window and only the marker can tell it apart.
type File struct {
	dir      string
	patterns []string
}

var _ ObservationAdapter = (*File)(nil)

// NewFile returns the adapter for the file source. Patterns are globs relative
// to dir (default "*.log"); a match whose real path leaves dir is skipped.
func NewFile(dir string, patterns ...string) *File {
	if len(patterns) == 0 {
		patterns = []string{"*.log"}
	}
	return &File{dir: dir, patterns: patterns}
}

// Source implements ObservationAdapter.
func (*File) Source() Source { return SourceFile }

// Fetch implements ObservationAdapter.
func (f *File) Fetch(ctx context.Context, req Request) (Result, error) {
	match, err := lineMatcher(req.Query)
	if err != nil {
		return Result{}, err
	}
	root, err := filepath.EvalSymlinks(f.dir)
	if err != nil {
		return Result{}, fmt.Errorf("%w: file: log directory is not readable: %v", ErrUnreachable, err)
	}
	var res Result
	seen := map[string]bool{}
	for _, pat := range f.patterns {
		if filepath.IsAbs(pat) || strings.Contains(pat, "..") {
			return Result{}, fmt.Errorf("%w: file pattern %q must stay inside the log directory", ErrRejected, pat)
		}
		paths, err := filepath.Glob(filepath.Join(root, pat))
		if err != nil {
			return Result{}, fmt.Errorf("%w: file pattern %q: %v", ErrRejected, pat, err)
		}
		for _, p := range paths {
			real, err := filepath.EvalSymlinks(p)
			if err != nil || seen[real] || !within(root, real) {
				continue
			}
			seen[real] = true
			lines, err := readLines(ctx, real, match)
			if err != nil {
				return Result{}, err
			}
			res.Lines = append(res.Lines, lines...)
		}
	}
	return res, nil
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func readLines(ctx context.Context, path string, match func(string) bool) ([]LogLine, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%w: file: %v", ErrUnreachable, err)
	}
	defer fh.Close()
	if st, err := fh.Stat(); err == nil && st.Size() > maxFileBytes {
		if _, err := fh.Seek(st.Size()-maxFileBytes, 0); err != nil {
			return nil, fmt.Errorf("%w: file: %v", ErrUnreachable, err)
		}
	}
	var out []LogLine
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 64<<10), maxLineBytes*4)
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if text := sc.Text(); match(text) {
			out = append(out, newLine(text, time.Time{}))
		}
	}
	return out, nil
}
