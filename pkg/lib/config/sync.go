package config

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Sync directions.
const (
	// SyncPull imports the repository files as revisions.
	SyncPull = "pull"
	// SyncPush opens a pull request that writes the store to .forge/qa/.
	SyncPush = "push"
)

// SyncResult is the outcome of Sync.
type SyncResult struct {
	Direction string `json:"direction"`
	// Revisions are the revisions a pull created.
	Revisions []RevisionView `json:"revisions,omitempty"`
	// Unchanged lists the kinds that needed no write.
	Unchanged []Kind `json:"unchanged,omitempty"`
	// Skipped maps a kind to why its file was not imported.
	Skipped map[Kind]string `json:"skipped,omitempty"`
	// Files are the repository paths a push proposed.
	Files []string `json:"files,omitempty"`
	// PullRequest is the pull request a push opened.
	PullRequest *common.PullRequest `json:"pullRequest,omitempty"`
}

// Sync moves configuration between the store and the repository. Pull writes
// one revision per file under .forge/qa/ that differs from the store; a file
// that does not pass its schema is skipped and named in Skipped. Push writes the
// latest revision of every kind to .forge/qa/<kind>.yaml on a new branch and
// opens a pull request; it touches no other path.
func (e *Engine) Sync(ctx context.Context, projectID, direction, actor string) (SyncResult, error) {
	if err := e.store.CheckProject(ctx, projectID); err != nil {
		return SyncResult{}, err
	}
	switch direction {
	case SyncPull:
		return e.pull(ctx, projectID, actor)
	case SyncPush:
		return e.push(ctx, projectID)
	default:
		return SyncResult{}, fmt.Errorf("%w: direction must be %s or %s", ErrInvalid, SyncPull, SyncPush)
	}
}

func (e *Engine) pull(ctx context.Context, projectID, actor string) (SyncResult, error) {
	res := SyncResult{Direction: SyncPull}
	if e.repo == nil {
		return res, ErrNoRepo
	}
	snap, err := e.repo.Snapshot(ctx, projectID)
	if err != nil {
		return res, err
	}
	res.Skipped = map[Kind]string{}
	for k, why := range snap.Unreadable {
		res.Skipped[k] = why
	}
	for _, k := range Kinds {
		doc, ok := snap.Docs[k]
		if !ok {
			continue
		}
		out, err := e.Put(ctx, projectID, k, canonical(doc), actor)
		var ve *ValidationError
		switch {
		case errors.As(err, &ve):
			res.Skipped[k] = ve.Error()
		case err != nil:
			return res, err
		case out.Created:
			res.Revisions = append(res.Revisions, out.Revision)
		default:
			res.Unchanged = append(res.Unchanged, k)
		}
	}
	if len(res.Skipped) == 0 {
		res.Skipped = nil
	}
	return res, nil
}

func (e *Engine) push(ctx context.Context, projectID string) (SyncResult, error) {
	res := SyncResult{Direction: SyncPush}
	if e.writer == nil {
		return res, ErrNoRepo
	}
	files := map[string][]byte{}
	var kinds []string
	for _, k := range Kinds {
		rev, ok, err := e.store.Latest(ctx, projectID, k)
		if err != nil {
			return res, fmt.Errorf("config: read %s revision: %w", k, err)
		}
		if !ok {
			continue
		}
		y, err := ToYAML(decodeBody(rev))
		if err != nil {
			return res, fmt.Errorf("config: encode %s: %w", k, err)
		}
		files[k.RepoPath()] = y
		kinds = append(kinds, string(k))
	}
	if len(files) == 0 {
		return res, nil
	}
	for p := range files {
		res.Files = append(res.Files, p)
	}
	sort.Strings(res.Files)
	title := "FORGE-QA: sync project configuration from the store"
	body := "Writes " + strings.Join(kinds, ", ") + " to `" + RepoDir + "/`. Only files under that folder change."
	pr, changed, err := e.writer.Propose(ctx, projectID, files, title, body)
	if err != nil {
		return res, err
	}
	if !changed {
		res.Files = nil
		for _, k := range kinds {
			res.Unchanged = append(res.Unchanged, Kind(k))
		}
		return res, nil
	}
	res.PullRequest = &pr
	return res, nil
}
