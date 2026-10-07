package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// RepoSnapshot is the content of .forge/qa/ at one commit of the default branch.
type RepoSnapshot struct {
	// Commit identifies the snapshot. Empty when the source cannot tell.
	Commit string
	// Docs holds the parsed file of every kind the repository has.
	Docs map[Kind]Doc
	// Unreadable maps a kind to why its file was skipped: not YAML, or not an object.
	Unreadable map[Kind]string
}

// RepoSource reads the optional configuration files of a project's repository.
type RepoSource interface {
	// Snapshot returns the files at the head of the default branch. A project
	// without a repository returns ErrNoRepo.
	Snapshot(ctx context.Context, projectID string) (RepoSnapshot, error)
}

// Repo is the repository of one project.
type Repo struct {
	Scm ports.Scm
	// Ref is the default branch.
	Ref string
	// Head returns the commit Ref points at. A source that has it caches the
	// snapshot until the commit changes; without it every call reads the files.
	Head func(ctx context.Context) (string, error)
}

// ScmRepo reads .forge/qa/*.yaml through ports.Scm.
type ScmRepo struct {
	// Resolve returns the repository of a project, or ErrNoRepo.
	Resolve func(ctx context.Context, projectID string) (Repo, error)

	mu    sync.Mutex
	cache map[string]RepoSnapshot
}

var _ RepoSource = (*ScmRepo)(nil)

// Snapshot implements RepoSource.
func (s *ScmRepo) Snapshot(ctx context.Context, projectID string) (RepoSnapshot, error) {
	repo, err := s.Resolve(ctx, projectID)
	if err != nil {
		return RepoSnapshot{}, err
	}
	commit := ""
	if repo.Head != nil {
		if commit, err = repo.Head(ctx); err != nil {
			return RepoSnapshot{}, fmt.Errorf("config: resolve head of %s: %w", repo.Ref, err)
		}
	}
	if commit != "" {
		s.mu.Lock()
		hit, ok := s.cache[projectID]
		s.mu.Unlock()
		if ok && hit.Commit == commit {
			return hit, nil
		}
	}
	snap := RepoSnapshot{Commit: commit, Docs: map[Kind]Doc{}, Unreadable: map[Kind]string{}}
	for _, kind := range Kinds {
		raw, err := repo.Scm.GetFile(ctx, repo.Ref, kind.RepoPath())
		if errors.Is(err, ports.ErrNotFound) {
			continue
		}
		if err != nil {
			return RepoSnapshot{}, fmt.Errorf("config: read %s: %w", kind.RepoPath(), err)
		}
		doc, err := ParseYAML(raw)
		if err != nil {
			snap.Unreadable[kind] = err.Error()
			continue
		}
		snap.Docs[kind] = doc
	}
	if commit != "" {
		s.mu.Lock()
		if s.cache == nil {
			s.cache = map[string]RepoSnapshot{}
		}
		s.cache[projectID] = snap
		s.mu.Unlock()
	}
	return snap, nil
}

// ParseYAML decodes a YAML document into a Doc, with numbers as JSON would
// have them. A document that is not a mapping is an ErrInvalid.
func ParseYAML(raw []byte) (Doc, error) {
	var v any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("%w: not valid YAML", ErrInvalid)
	}
	asJSON, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("%w: keys must be strings", ErrInvalid)
	}
	d, err := decodeDoc(asJSON)
	if err != nil {
		return nil, fmt.Errorf("%w: a config file must be a mapping", ErrInvalid)
	}
	return d, nil
}

// ToYAML encodes a Doc as YAML with sorted keys.
func ToYAML(d Doc) ([]byte, error) { return yaml.Marshal(d) }
