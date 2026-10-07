package bitbucket

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ripgrep lists the files under dir that contain query as a fixed string. Data
// Center has no code search API, so the connector reads the local clone.
func ripgrep(ctx context.Context, dir, query string) ([]common.RepoFile, error) {
	if dir == "" {
		return nil, fmt.Errorf("%w: bitbucket_dc search needs cloneDir in the connector config", ports.ErrInvalid)
	}
	cmd := exec.CommandContext(ctx, "rg", "--files-with-matches", "--fixed-strings", "--no-messages", "--sort", "path", "-e", query, "--", ".")
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("bitbucket_dc: local search: %w", err)
	}
	var out []common.RepoFile
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		if line = strings.TrimPrefix(line, "./"); line != "" {
			out = append(out, common.RepoFile{Path: line})
		}
	}
	return out, nil
}
