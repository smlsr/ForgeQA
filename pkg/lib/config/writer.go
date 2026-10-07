package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// RepoWriter proposes configuration files to a project's repository.
type RepoWriter interface {
	// Propose puts files on a new branch and opens a pull request for it. Every
	// path is relative to the repository root and lies under .forge/qa/. When
	// the files equal what the base branch has, it returns changed=false and
	// opens nothing. A project without a repository returns ErrNoRepo.
	Propose(ctx context.Context, projectID string, files map[string][]byte, title, body string) (pr common.PullRequest, changed bool, err error)
}

// GitTarget is where one project's pull request goes.
type GitTarget struct {
	Git ports.Git
	Scm ports.Scm
	// URL is the clone url; credentials are the Git port's business.
	URL string
	// Base is the default branch.
	Base string
}

// GitWriter implements RepoWriter with ports.Git (clone, branch, commit, push)
// and ports.Scm (open the pull request).
type GitWriter struct {
	// Resolve returns the target of a project, or ErrNoRepo.
	Resolve func(ctx context.Context, projectID string) (GitTarget, error)
	// Now stamps the branch name; nil means time.Now.
	Now func() time.Time
	// TempDir is where working copies are made; empty means os.TempDir.
	TempDir string
}

var _ RepoWriter = GitWriter{}

// checkScope refuses a path outside .forge/qa/.
func checkScope(p string) error {
	clean := path.Clean(p)
	if clean != p || !strings.HasPrefix(clean, RepoDir+"/") || strings.Contains(clean, "..") {
		return fmt.Errorf("%w: %q is outside %s/", ErrInvalid, p, RepoDir)
	}
	return nil
}

// Propose implements RepoWriter.
func (w GitWriter) Propose(ctx context.Context, projectID string, files map[string][]byte, title, body string) (common.PullRequest, bool, error) {
	for p := range files {
		if err := checkScope(p); err != nil {
			return common.PullRequest{}, false, err
		}
	}
	t, err := w.Resolve(ctx, projectID)
	if err != nil {
		return common.PullRequest{}, false, err
	}
	now := time.Now
	if w.Now != nil {
		now = w.Now
	}
	dir, err := os.MkdirTemp(w.TempDir, "forge-qa-config-")
	if err != nil {
		return common.PullRequest{}, false, fmt.Errorf("config: working copy: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	branch := "forge-qa/config-" + now().UTC().Format("20060102-150405")
	if err := t.Git.Clone(ctx, t.URL, dir, t.Base); err != nil {
		return common.PullRequest{}, false, fmt.Errorf("config: clone: %w", err)
	}
	if err := t.Git.CreateBranch(ctx, dir, branch); err != nil {
		return common.PullRequest{}, false, fmt.Errorf("config: create branch: %w", err)
	}
	for p, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			return common.PullRequest{}, false, fmt.Errorf("config: write %s: %w", p, err)
		}
		if err := os.WriteFile(full, content, 0o600); err != nil {
			return common.PullRequest{}, false, fmt.Errorf("config: write %s: %w", p, err)
		}
		if err := t.Git.Add(ctx, dir, filepath.FromSlash(p)); err != nil {
			return common.PullRequest{}, false, fmt.Errorf("config: stage %s: %w", p, err)
		}
	}
	if _, err := t.Git.Commit(ctx, dir, title, map[string]string{"Forge-QA-Config": "sync"}); err != nil {
		if errors.Is(err, ports.ErrNothingToCommit) {
			return common.PullRequest{}, false, nil
		}
		return common.PullRequest{}, false, fmt.Errorf("config: commit: %w", err)
	}
	if err := t.Git.Push(ctx, dir, "origin", branch); err != nil {
		return common.PullRequest{}, false, fmt.Errorf("config: push: %w", err)
	}
	pr, err := t.Scm.OpenPR(ctx, branch, t.Base, title, body)
	if err != nil {
		return common.PullRequest{}, false, fmt.Errorf("config: open pull request: %w", err)
	}
	return pr, true, nil
}
