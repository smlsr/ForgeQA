package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type gitCommit struct {
	parent   string
	files    map[string][]byte
	trailers map[string]string
}

type gitRepo struct {
	head     string
	branch   string
	branches map[string]string
	staged   map[string][]byte
}

// Git simulates git against directories. It creates the directory on Clone
// and keeps history in memory; Add reads the file from disk, so a test writes
// real files and sees real commits.
type Git struct {
	base
	repos   map[string]*gitRepo
	commits map[string]*gitCommit
}

var _ ports.Git = (*Git)(nil)

// NewGit returns a Git with no repositories.
func NewGit() *Git {
	return &Git{repos: map[string]*gitRepo{}, commits: map[string]*gitCommit{}}
}

func (f *Git) repo(dir string) (*gitRepo, error) {
	r := f.repos[filepath.Clean(dir)]
	if r == nil {
		return nil, fmt.Errorf("%w: %s is not a git repository", ports.ErrNotFound, dir)
	}
	return r, nil
}

func commitID(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:40]
}

// Clone implements ports.Git. Any url is accepted; two clones of the same url
// start at the same commit.
func (f *Git) Clone(_ context.Context, url, dir, ref string) error {
	unlock, err := f.begin("Clone", url, dir, ref)
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	root := commitID("root", url)
	if _, ok := f.commits[root]; !ok {
		f.commits[root] = &gitCommit{files: map[string][]byte{}}
	}
	f.repos[filepath.Clean(dir)] = &gitRepo{head: root, branch: ref, branches: map[string]string{ref: root}, staged: map[string][]byte{}}
	return nil
}

// Fetch implements ports.Git.
func (f *Git) Fetch(_ context.Context, dir string) error {
	unlock, err := f.begin("Fetch", dir)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = f.repo(dir)
	return err
}

// Checkout implements ports.Git: ref is a branch name or a commit sha.
func (f *Git) Checkout(_ context.Context, dir, ref string) error {
	unlock, err := f.begin("Checkout", dir, ref)
	if err != nil {
		return err
	}
	defer unlock()
	r, err := f.repo(dir)
	if err != nil {
		return err
	}
	if sha, ok := r.branches[ref]; ok {
		r.head, r.branch = sha, ref
		return nil
	}
	if _, ok := f.commits[ref]; ok {
		r.head, r.branch = ref, ""
		return nil
	}
	return fmt.Errorf("%w: ref %s", ports.ErrNotFound, ref)
}

// CreateBranch implements ports.Git.
func (f *Git) CreateBranch(_ context.Context, dir, name string) error {
	unlock, err := f.begin("CreateBranch", dir, name)
	if err != nil {
		return err
	}
	defer unlock()
	r, err := f.repo(dir)
	if err != nil {
		return err
	}
	r.branches[name] = r.head
	r.branch = name
	return nil
}

// Add implements ports.Git: every path must exist under dir.
func (f *Git) Add(_ context.Context, dir string, paths ...string) error {
	unlock, err := f.begin("Add", dir)
	if err != nil {
		return err
	}
	defer unlock()
	r, err := f.repo(dir)
	if err != nil {
		return err
	}
	for _, p := range paths {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			return fmt.Errorf("%w: %s: %v", ports.ErrNotFound, p, err)
		}
		r.staged[p] = b
	}
	return nil
}

// Commit implements ports.Git.
func (f *Git) Commit(_ context.Context, dir, message string, trailers map[string]string) (string, error) {
	unlock, err := f.begin("Commit", dir)
	if err != nil {
		return "", err
	}
	defer unlock()
	r, err := f.repo(dir)
	if err != nil {
		return "", err
	}
	if len(r.staged) == 0 {
		return "", ports.ErrNothingToCommit
	}
	parent := f.commits[r.head]
	files := make(map[string][]byte, len(parent.files)+len(r.staged))
	for p, c := range parent.files {
		files[p] = c
	}
	names := make([]string, 0, len(r.staged))
	for p, c := range r.staged {
		files[p] = c
		names = append(names, p)
	}
	sort.Strings(names)
	parts := append([]string{r.head, message, fmt.Sprint(f.next())}, names...)
	sha := commitID(parts...)
	tr := make(map[string]string, len(trailers))
	for k, v := range trailers {
		tr[k] = v
	}
	f.commits[sha] = &gitCommit{parent: r.head, files: files, trailers: tr}
	r.head = sha
	if r.branch != "" {
		r.branches[r.branch] = sha
	}
	r.staged = map[string][]byte{}
	return sha, nil
}

// Push implements ports.Git.
func (f *Git) Push(_ context.Context, dir, remote, branch string) error {
	unlock, err := f.begin("Push", dir, remote, branch)
	if err != nil {
		return err
	}
	defer unlock()
	r, err := f.repo(dir)
	if err != nil {
		return err
	}
	if _, ok := r.branches[branch]; !ok {
		return fmt.Errorf("%w: branch %s", ports.ErrNotFound, branch)
	}
	return nil
}

// Diff implements ports.Git between two commits of the repository in dir.
func (f *Git) Diff(_ context.Context, dir, base, head string) (common.DiffResult, error) {
	unlock, err := f.begin("Diff", dir, base, head)
	if err != nil {
		return common.DiffResult{}, err
	}
	defer unlock()
	if _, err := f.repo(dir); err != nil {
		return common.DiffResult{}, err
	}
	a, ok := f.commits[base]
	if !ok {
		return common.DiffResult{}, fmt.Errorf("%w: commit %s", ports.ErrNotFound, base)
	}
	b, ok := f.commits[head]
	if !ok {
		return common.DiffResult{}, fmt.Errorf("%w: commit %s", ports.ErrNotFound, head)
	}
	return diffTrees(a.files, b.files), nil
}

// HeadSha implements ports.Git.
func (f *Git) HeadSha(_ context.Context, dir string) (string, error) {
	unlock, err := f.begin("HeadSha", dir)
	if err != nil {
		return "", err
	}
	defer unlock()
	r, err := f.repo(dir)
	if err != nil {
		return "", err
	}
	return r.head, nil
}

// IsSelfCommit implements ports.Git: true when the commit has a Forge-QA-Pass trailer.
func (f *Git) IsSelfCommit(_ context.Context, dir, sha string) (bool, error) {
	unlock, err := f.begin("IsSelfCommit", dir, sha)
	if err != nil {
		return false, err
	}
	defer unlock()
	if _, err := f.repo(dir); err != nil {
		return false, err
	}
	c, ok := f.commits[sha]
	if !ok {
		return false, fmt.Errorf("%w: commit %s", ports.ErrNotFound, sha)
	}
	_, self := c.trailers["Forge-QA-Pass"]
	return self, nil
}
