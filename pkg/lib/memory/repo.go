package memory

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// SyncBranch is the branch every MEMORY.md pull request is made from. One
// branch means one open pull request that is updated, not a new one per confirm.
const SyncBranch = "forge-qa/memory-sync"

var (
	// ErrSyncOff is returned when memory.sync of the project does not allow the operation.
	ErrSyncOff = errors.New("memory: repo sync is off for this project")
	// ErrNoRepo is returned when the engine has no Scm or no RepoWriter.
	ErrNoRepo = errors.New("memory: no repository configured")
	// ErrUpToDate is returned by PushToRepo when the repository already holds the rendered file.
	ErrUpToDate = errors.New("memory: repository file is up to date")
	// ErrOutsideFile is returned when the branch to be proposed changes any path but MEMORY.md.
	ErrOutsideFile = errors.New("memory: branch changes files other than MEMORY.md")
)

// RepoWriter commits one file to a branch. ports.Scm has no write for file
// content, so the connector that owns the repository provides this.
type RepoWriter interface {
	// PutFile creates or replaces path on branch with content in one commit.
	PutFile(ctx context.Context, branch, path string, content []byte, message string) error
}

// SyncFromRepo imports .forge/qa/MEMORY.md at ref as proposals. It is called
// by the SCM webhook handler and by the poller; a file whose content has not
// changed since the last call is skipped, and a bullet that is already an entry
// is not proposed again. memory.sync must be repo_file or both. A repository
// without the file imports nothing.
func (e *Engine) SyncFromRepo(ctx context.Context, projectID, ref string) (ImportResult, error) {
	if e.cfg.Scm == nil {
		return ImportResult{}, ErrNoRepo
	}
	if mode, _ := e.settings(ctx, projectID); mode != common.SyncModeRepoFile && mode != common.SyncModeBoth {
		return ImportResult{}, ErrSyncOff
	}
	if ref == "" {
		ref = e.cfg.BaseRef
	}
	content, err := e.cfg.Scm.GetFile(ctx, ref, RepoMemoryPath)
	if errors.Is(err, ports.ErrNotFound) {
		return ImportResult{}, nil
	}
	if err != nil {
		return ImportResult{}, fmt.Errorf("memory: read %s at %s: %w", RepoMemoryPath, ref, err)
	}
	sum := sha256.Sum256(content)
	e.mu.Lock()
	seen := e.lastSeen[projectID] == sum
	e.mu.Unlock()
	if seen {
		return ImportResult{}, nil
	}
	res, err := e.Import(ctx, projectID, string(content), RepoMemoryPath)
	if err != nil {
		return res, err
	}
	e.mu.Lock()
	e.lastSeen[projectID] = sum
	e.mu.Unlock()
	return res, nil
}

// HandleScmEvent reacts to a verified webhook delivery: a push to defaultRef
// imports the repository file. Other events and other branches are ignored,
// and so is a project whose sync is off.
func (e *Engine) HandleScmEvent(ctx context.Context, projectID string, ev common.ScmEvent, defaultRef string) (ImportResult, error) {
	if ev.Kind != "push" || strings.TrimPrefix(ev.Ref, "refs/heads/") != strings.TrimPrefix(defaultRef, "refs/heads/") {
		return ImportResult{}, nil
	}
	res, err := e.SyncFromRepo(ctx, projectID, strings.TrimPrefix(defaultRef, "refs/heads/"))
	if errors.Is(err, ErrSyncOff) {
		return ImportResult{}, nil
	}
	return res, err
}

// PushToRepo renders the active entries and opens (or updates) a pull request
// from SyncBranch into baseRef that changes .forge/qa/MEMORY.md and nothing
// else. memory.sync must be both. ErrUpToDate means the repository already
// holds the same content and no pull request was needed.
func (e *Engine) PushToRepo(ctx context.Context, projectID, baseRef string) (common.PullRequest, error) {
	if e.cfg.Scm == nil || e.cfg.Writer == nil {
		return common.PullRequest{}, ErrNoRepo
	}
	if mode, _ := e.settings(ctx, projectID); mode != common.SyncModeBoth {
		return common.PullRequest{}, ErrSyncOff
	}
	if baseRef == "" {
		baseRef = e.cfg.BaseRef
	}
	e.pushMu.Lock()
	defer e.pushMu.Unlock()
	md, err := e.Render(ctx, projectID)
	if err != nil {
		return common.PullRequest{}, err
	}
	current, err := e.cfg.Scm.GetFile(ctx, baseRef, RepoMemoryPath)
	if err != nil && !errors.Is(err, ports.ErrNotFound) {
		return common.PullRequest{}, fmt.Errorf("memory: read %s at %s: %w", RepoMemoryPath, baseRef, err)
	}
	if err == nil && string(current) == md {
		return common.PullRequest{}, ErrUpToDate
	}
	if err := e.cfg.Scm.CreateBranch(ctx, SyncBranch, baseRef); err != nil {
		return common.PullRequest{}, fmt.Errorf("memory: create branch: %w", err)
	}
	if err := e.cfg.Writer.PutFile(ctx, SyncBranch, RepoMemoryPath, []byte(md), "chore(memory): sync "+RepoMemoryPath); err != nil {
		return common.PullRequest{}, fmt.Errorf("memory: write %s: %w", RepoMemoryPath, err)
	}
	diff, err := e.cfg.Scm.Diff(ctx, baseRef, SyncBranch)
	if err != nil {
		return common.PullRequest{}, fmt.Errorf("memory: diff: %w", err)
	}
	for _, f := range diff.Files {
		if f.Path != RepoMemoryPath {
			return common.PullRequest{}, fmt.Errorf("%w: %s", ErrOutsideFile, f.Path)
		}
	}
	pr, err := e.cfg.Scm.OpenPR(ctx, SyncBranch, baseRef, "chore(memory): sync "+RepoMemoryPath,
		"Rendered by forge-qa from the confirmed memory of project "+projectID+". Changes only `"+RepoMemoryPath+"`.")
	if err != nil {
		return common.PullRequest{}, fmt.Errorf("memory: open pull request: %w", err)
	}
	return pr, nil
}

// syncAfterChange writes the confirmed set back to the repository when the
// project syncs both ways. A failure is logged: the entry change itself has
// already succeeded and the next confirmation tries again.
func (e *Engine) syncAfterChange(ctx context.Context, projectID string) {
	if e.cfg.Scm == nil || e.cfg.Writer == nil {
		return
	}
	if mode, _ := e.settings(ctx, projectID); mode != common.SyncModeBoth {
		return
	}
	pr, err := e.PushToRepo(ctx, projectID, e.cfg.BaseRef)
	switch {
	case err == nil:
		e.log.Info().Str("project_id", projectID).Str("pr", pr.ID).Msg("memory pull request opened")
	case errors.Is(err, ErrUpToDate):
	default:
		e.log.Error().Err(err).Str("project_id", projectID).Msg("memory repo sync failed")
	}
}
