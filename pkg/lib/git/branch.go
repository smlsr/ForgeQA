package git

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

var branchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

// validBranch accepts the conservative subset of ref names FORGE-QA creates.
func validBranch(name string) error {
	if !branchName.MatchString(name) || strings.Contains(name, "..") || strings.Contains(name, "//") ||
		strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock") ||
		strings.Contains(name, "/.") {
		return invalid("branch name %q is not allowed", name)
	}
	return nil
}

func isProtected(name string) bool {
	switch strings.ToLower(name) {
	case "main", "master", "head":
		return true
	}
	return false
}

func hasWritablePrefix(name string) bool {
	return strings.HasPrefix(name, "qa/") || strings.HasPrefix(name, "feature/")
}

// checkPushable returns the short branch name when Push may write it.
func (c *Client) checkPushable(branch string) (string, error) {
	name := strings.TrimPrefix(branch, "refs/heads/")
	if err := validBranch(name); err != nil {
		return "", err
	}
	if isProtected(name) {
		return "", fmt.Errorf("%w: %s may not be pushed", ErrProtectedBranch, name)
	}
	if !hasWritablePrefix(name) && !c.allowAny {
		return "", fmt.Errorf("%w: %s is outside qa/ and feature/", ErrProtectedBranch, name)
	}
	return name, nil
}

func (c *Client) hasBranch(ctx context.Context, dir, name string) bool {
	_, err := c.exec(ctx, invocation{dir: dir, args: []string{"show-ref", "--verify", "--quiet", "refs/heads/" + name}})
	return err == nil
}
