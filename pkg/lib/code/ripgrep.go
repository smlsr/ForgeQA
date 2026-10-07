package code

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Match is one line that matched a search.
type Match struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Runner runs a command in dir and returns its stdout and exit code. A non-zero
// exit code is a result, not an error.
type Runner interface {
	Run(ctx context.Context, dir string, argv []string) (stdout []byte, exit int, err error)
}

// ExecRunner runs commands on the host. The worker image is already the sandbox.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, dir string, argv []string) ([]byte, int, error) {
	if len(argv) == 0 {
		return nil, 0, errors.New("code: empty command")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.Bytes(), ee.ExitCode(), nil
	}
	return out.Bytes(), 0, err
}

// Ripgrep wraps the rg binary.
type Ripgrep struct {
	// Bin is the binary name or path. Empty means "rg".
	Bin string
	// Runner executes it. Nil means [ExecRunner].
	Runner Runner
}

func (r Ripgrep) bin() string {
	if r.Bin == "" {
		return "rg"
	}
	return r.Bin
}

func (r Ripgrep) runner() Runner {
	if r.Runner == nil {
		return ExecRunner{}
	}
	return r.Runner
}

// Available reports whether the binary runs.
func (r Ripgrep) Available(ctx context.Context) bool {
	_, code, err := r.runner().Run(ctx, "", []string{r.bin(), "--version"})
	return err == nil && code == 0
}

// Search returns the lines of the tree under dir that match the regular
// expression pattern, restricted to globs when given. limit caps the matches
// (0 means 1000). No match is an empty result, not an error.
func (r Ripgrep) Search(ctx context.Context, dir, pattern string, globs []string, limit int) ([]Match, error) {
	if limit <= 0 {
		limit = 1000
	}
	argv := []string{r.bin(), "--line-number", "--no-heading", "--with-filename", "--color", "never", "--no-messages", "-e", pattern}
	for _, g := range globs {
		argv = append(argv, "--glob", g)
	}
	argv = append(argv, "--", ".")
	out, code, err := r.runner().Run(ctx, dir, argv)
	if err != nil {
		return nil, fmt.Errorf("code: ripgrep: %w", err)
	}
	if code > 1 {
		return nil, fmt.Errorf("code: ripgrep exited %d", code)
	}
	var res []Match
	for _, l := range strings.Split(string(out), "\n") {
		if l == "" {
			continue
		}
		parts := strings.SplitN(l, ":", 3)
		if len(parts) < 3 {
			continue
		}
		n, perr := strconv.Atoi(parts[1])
		if perr != nil {
			continue
		}
		res = append(res, Match{File: strings.TrimPrefix(parts[0], "./"), Line: n, Text: parts[2]})
		if len(res) >= limit {
			break
		}
	}
	return res, nil
}

// SearchFS is the pure-Go fallback when rg is not installed. It reads every
// text file of fsys under the same ignore rules as the index.
func SearchFS(fsys fs.FS, pattern string, limit int) ([]Match, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("code: search pattern: %w", err)
	}
	if limit <= 0 {
		limit = 1000
	}
	var res []Match
	stop := errors.New("limit")
	werr := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name != "." && defaultIgnoredDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		data, rerr := fs.ReadFile(fsys, name)
		if rerr != nil || len(data) > maxFileBytes || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		for i, l := range strings.Split(string(data), "\n") {
			if re.MatchString(l) {
				res = append(res, Match{File: name, Line: i + 1, Text: l})
				if len(res) >= limit {
					return stop
				}
			}
		}
		return nil
	})
	if werr != nil && !errors.Is(werr, stop) {
		return nil, werr
	}
	return res, nil
}
