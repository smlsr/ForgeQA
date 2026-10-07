package git

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// maxGrepHits bounds the paths one Grep returns.
const maxGrepHits = 500

var (
	blameHeaderRE = regexp.MustCompile(`^[0-9a-f]{40} \d+ (\d+)`)
)

// ErrNotAFile is returned when a file was asked for and the path is a directory.
// It matches ports.ErrInvalid.
var ErrNotAFile = fmt.Errorf("%w: not a file", ports.ErrInvalid)

// RepoInfo describes a repository found at a directory.
type RepoInfo struct {
	// GitDir is the absolute path of the git directory.
	GitDir string
	// Bare is true for a repository without a working tree.
	Bare bool
}

// Inspect reports whether dir is the root of a repository (a working tree or a
// bare one). It returns ports.ErrNotFound when it is not.
func (c *Client) Inspect(ctx context.Context, dir string) (RepoInfo, error) {
	if err := checkDir(dir); err != nil {
		return RepoInfo{}, err
	}
	res, err := c.run(ctx, call{op: "rev-parse", dir: dir, args: []string{"rev-parse", "--absolute-git-dir", "--is-bare-repository"}})
	if err != nil {
		return RepoInfo{}, err
	}
	lines := strings.Fields(string(res.stdout))
	if len(lines) != 2 {
		return RepoInfo{}, fmt.Errorf("git: unexpected rev-parse output")
	}
	return RepoInfo{GitDir: lines[0], Bare: lines[1] == "true"}, nil
}

// ResolveRef returns the commit sha ref points to. An unknown ref is ports.ErrNotFound.
func (c *Client) ResolveRef(ctx context.Context, dir, ref string) (string, error) {
	if err := checkDir(dir); err != nil {
		return "", err
	}
	if err := checkRev(ref); err != nil {
		return "", err
	}
	res, err := c.run(ctx, call{op: "rev-parse", dir: dir, args: []string{"rev-parse", "--verify", "--quiet", ref + "^{commit}"}})
	if err != nil {
		if exitCode(err) == 1 {
			return "", fmt.Errorf("%w: ref %s", ports.ErrNotFound, ref)
		}
		return "", err
	}
	return strings.TrimSpace(string(res.stdout)), nil
}

// cleanPath turns a repository path into the form git expects: slash separated
// and relative. Cleaning it as a rooted path drops . and .. elements, so a path
// cannot climb out of the tree. "" and "." mean the root.
func cleanPath(p string) (string, error) {
	if strings.ContainsRune(p, 0) || strings.Contains(p, "\\") {
		return "", fmt.Errorf("%w: invalid path", ports.ErrInvalid)
	}
	p = path.Clean("/" + p)
	if p == "/" {
		return "", nil
	}
	return strings.TrimPrefix(p, "/"), nil
}

// objectType returns blob or tree for path at ref. The ref is resolved to a sha
// first so a ref and a path can never be confused.
func (c *Client) objectType(ctx context.Context, dir, ref, p string) (string, string, error) {
	sha, err := c.ResolveRef(ctx, dir, ref)
	if err != nil {
		return "", "", err
	}
	spec := sha + ":" + p
	res, err := c.run(ctx, call{op: "cat-file", dir: dir, args: []string{"cat-file", "-t", spec}})
	if err != nil {
		return "", "", fmt.Errorf("%w: %s at %s", ports.ErrNotFound, displayPath(p), ref)
	}
	return strings.TrimSpace(string(res.stdout)), spec, nil
}

func displayPath(p string) string {
	if p == "" {
		return "/"
	}
	return p
}

// ReadBlob returns the content of the file p at ref. A missing path is
// ports.ErrNotFound; a directory is ports.ErrInvalid.
func (c *Client) ReadBlob(ctx context.Context, dir, ref, p string) ([]byte, error) {
	p, err := cleanPath(p)
	if err != nil {
		return nil, err
	}
	if p == "" {
		return nil, fmt.Errorf("%w: /", ErrNotAFile)
	}
	typ, spec, err := c.objectType(ctx, dir, ref, p)
	if err != nil {
		return nil, err
	}
	if typ != "blob" {
		return nil, fmt.Errorf("%w: %s", ErrNotAFile, p)
	}
	res, err := c.run(ctx, call{op: "cat-file", dir: dir, args: []string{"cat-file", "blob", spec}})
	if err != nil {
		return nil, err
	}
	return res.stdout, nil
}

// ListTree lists the entries of the directory p at ref, or the single entry when p is a file.
func (c *Client) ListTree(ctx context.Context, dir, ref, p string) ([]common.RepoFile, error) {
	p, err := cleanPath(p)
	if err != nil {
		return nil, err
	}
	typ, spec, err := c.objectType(ctx, dir, ref, p)
	if err != nil {
		return nil, err
	}
	if typ == "blob" {
		res, err := c.run(ctx, call{op: "cat-file", dir: dir, args: []string{"cat-file", "-s", spec}})
		if err != nil {
			return nil, err
		}
		n, _ := strconv.ParseInt(strings.TrimSpace(string(res.stdout)), 10, 64)
		return []common.RepoFile{{Path: p, Size: n}}, nil
	}
	res, err := c.run(ctx, call{op: "ls-tree", dir: dir, args: []string{"ls-tree", "-l", "-z", spec}})
	if err != nil {
		return nil, err
	}
	var out []common.RepoFile
	for _, rec := range bytes.Split(res.stdout, []byte{0}) {
		meta, name, ok := strings.Cut(string(rec), "\t")
		if !ok {
			continue
		}
		f := strings.Fields(meta)
		if len(f) < 4 {
			continue
		}
		entry := common.RepoFile{Path: path.Join(p, name), IsDir: f[1] != "blob"}
		if !entry.IsDir {
			entry.Size, _ = strconv.ParseInt(f[3], 10, 64)
		}
		out = append(out, entry)
	}
	return out, nil
}

// Blame attributes each line of the file p at ref to its author and commit.
func (c *Client) Blame(ctx context.Context, dir, ref, p string) ([]common.BlameLine, error) {
	p, err := cleanPath(p)
	if err != nil {
		return nil, err
	}
	if p == "" {
		return nil, fmt.Errorf("%w: /", ErrNotAFile)
	}
	typ, _, err := c.objectType(ctx, dir, ref, p)
	if err != nil {
		return nil, err
	}
	if typ != "blob" {
		return nil, fmt.Errorf("%w: %s", ErrNotAFile, p)
	}
	res, err := c.run(ctx, call{op: "blame", dir: dir, args: []string{"blame", "--line-porcelain", ref, "--", p}})
	if err != nil {
		return nil, err
	}
	var (
		out    []common.BlameLine
		commit string
		author string
		line   int
	)
	for _, l := range strings.Split(string(res.stdout), "\n") {
		switch {
		case strings.HasPrefix(l, "\t"):
			out = append(out, common.BlameLine{Line: line, Author: author, Commit: commit})
		case blameHeaderRE.MatchString(l):
			f := strings.Fields(l)
			commit = f[0]
			line, _ = strconv.Atoi(f[2])
		case strings.HasPrefix(l, "author "):
			author = strings.TrimPrefix(l, "author ")
		}
	}
	return out, nil
}

// Grep returns the paths of files at ref that contain query as a literal string.
// Binary files are skipped and at most 500 paths are returned.
func (c *Client) Grep(ctx context.Context, dir, ref, query string) ([]common.RepoFile, error) {
	if query == "" || strings.ContainsRune(query, 0) {
		return nil, fmt.Errorf("%w: empty search query", ports.ErrInvalid)
	}
	sha, err := c.ResolveRef(ctx, dir, ref)
	if err != nil {
		return nil, err
	}
	res, err := c.run(ctx, call{op: "grep", dir: dir, args: []string{"grep", "--fixed-strings", "--files-with-matches", "-z", "-I", "-e", query, sha, "--"}})
	if err != nil {
		if exitCode(err) == 1 {
			return nil, nil
		}
		return nil, err
	}
	var out []common.RepoFile
	for _, rec := range bytes.Split(res.stdout, []byte{0}) {
		name := strings.TrimPrefix(string(rec), sha+":")
		if name == "" || len(out) >= maxGrepHits {
			continue
		}
		out = append(out, common.RepoFile{Path: name})
	}
	return out, nil
}

// CreateBranchAt creates branch name at from without switching to it. An
// existing branch is left as is and reported with created = false. An unknown
// from is ports.ErrNotFound.
func (c *Client) CreateBranchAt(ctx context.Context, dir, name, from string) (bool, error) {
	if err := checkBranch(name); err != nil {
		return false, err
	}
	if exists, err := c.BranchExists(ctx, dir, name); err != nil || exists {
		return false, err
	}
	sha, err := c.ResolveRef(ctx, dir, from)
	if err != nil {
		return false, err
	}
	if _, err := c.run(ctx, call{op: "branch", dir: dir, args: []string{"branch", "--no-track", name, sha}}); err != nil {
		return false, err
	}
	return true, nil
}

// BranchExists reports whether refs/heads/name exists.
func (c *Client) BranchExists(ctx context.Context, dir, name string) (bool, error) {
	if err := checkDir(dir); err != nil {
		return false, err
	}
	if err := checkBranch(name); err != nil {
		return false, err
	}
	_, err := c.run(ctx, call{op: "rev-parse", dir: dir, args: []string{"rev-parse", "--verify", "--quiet", "refs/heads/" + name}})
	switch {
	case err == nil:
		return true, nil
	case exitCode(err) == 1:
		return false, nil
	}
	return false, err
}
