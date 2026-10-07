package bitbucket

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const maxSearchResults = 200

// Runner runs a program in dir and returns its standard output. A non-zero exit
// is an *exec.ExitError.
type Runner func(ctx context.Context, dir, name string, args ...string) ([]byte, error)

func execRunner(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.Bytes(), err
}

// searcher is the local clone search Data Center falls back to.
type searcher struct {
	dir string
	run Runner
}

func (s searcher) search(ctx context.Context, query string) ([]common.RepoFile, error) {
	if s.dir == "" {
		return nil, fmt.Errorf("%w: Data Center has no code search API and the connector has no localCloneDir", ErrSearchUnavailable)
	}
	run := s.run
	if run == nil {
		run = execRunner
	}
	out, err := run(ctx, s.dir, "rg", "--files-with-matches", "--fixed-strings", "--no-messages", "--color", "never", "-e", query, ".")
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return nil, nil
	case errors.Is(err, exec.ErrNotFound):
		return nil, fmt.Errorf("%w: ripgrep (rg) is not installed", ErrSearchUnavailable)
	default:
		return nil, fmt.Errorf("bitbucket: local search: %w", err)
	}
	var files []common.RepoFile
	for _, line := range strings.Split(string(out), "\n") {
		p := strings.TrimPrefix(strings.TrimSpace(line), "./")
		if p != "" {
			files = append(files, common.RepoFile{Path: p})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if len(files) > maxSearchResults {
		files = files[:maxSearchResults]
	}
	return files, nil
}
