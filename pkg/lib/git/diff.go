package git

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Diff implements ports.Git: the patch from base to head and the changed paths
// with rename detection. A renamed file is one entry with Status "renamed" and
// OldPath set. The patch includes binary hunks, so it applies with git apply.
func (c *Client) Diff(ctx context.Context, dir, base, head string) (common.DiffResult, error) {
	if err := validRev(base); err != nil {
		return common.DiffResult{}, err
	}
	if err := validRev(head); err != nil {
		return common.DiffResult{}, err
	}
	if err := c.requireRepo(ctx, dir); err != nil {
		return common.DiffResult{}, err
	}
	for _, rev := range []string{base, head} {
		if _, err := c.RevParse(ctx, dir, rev); err != nil {
			return common.DiffResult{}, err
		}
	}
	flags := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M"}
	names, err := c.exec(ctx, invocation{dir: dir, args: append(append([]string{}, flags...), "--name-status", "-z", base, head, "--")})
	if err != nil {
		return common.DiffResult{}, err
	}
	files, err := parseNameStatus(string(names))
	if err != nil {
		return common.DiffResult{}, err
	}
	patch, err := c.exec(ctx, invocation{dir: dir, args: append(append([]string{}, flags...), "--binary", "--src-prefix=a/", "--dst-prefix=b/", base, head, "--")})
	if err != nil {
		return common.DiffResult{}, err
	}
	return common.DiffResult{Patch: string(patch), Files: files}, nil
}

// parseNameStatus reads the output of git diff --name-status -z.
func parseNameStatus(out string) ([]common.ChangedFile, error) {
	toks := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	if len(toks) == 1 && toks[0] == "" {
		return nil, nil
	}
	var files []common.ChangedFile
	for i := 0; i < len(toks); {
		status := toks[i]
		i++
		if status == "" {
			return nil, fmt.Errorf("git: unexpected diff output")
		}
		switch status[0] {
		case 'R', 'C':
			if i+1 >= len(toks) {
				return nil, fmt.Errorf("git: truncated diff output")
			}
			st := "renamed"
			if status[0] == 'C' {
				st = "added"
			}
			files = append(files, common.ChangedFile{OldPath: toks[i], Path: toks[i+1], Status: st})
			i += 2
		default:
			if i >= len(toks) {
				return nil, fmt.Errorf("git: truncated diff output")
			}
			st := "modified"
			switch status[0] {
			case 'A':
				st = "added"
			case 'D':
				st = "deleted"
			}
			files = append(files, common.ChangedFile{Path: toks[i], Status: st})
			i++
		}
	}
	return files, nil
}
