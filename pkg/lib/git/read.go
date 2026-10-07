package git

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// The helpers below read a repository without touching its working tree, so
// they also work on bare repositories.

// RevParse resolves rev to a commit sha. An unknown revision returns ports.ErrNotFound.
func (c *Client) RevParse(ctx context.Context, dir, rev string) (string, error) {
	if err := validRev(rev); err != nil {
		return "", err
	}
	sha, err := c.out(ctx, dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		if exitCode(err) == 1 {
			return "", fmt.Errorf("%w: git: revision %s", ports.ErrNotFound, rev)
		}
		return "", err
	}
	return sha, nil
}

// EnsureBranch creates branch name at from and reports whether it did. An
// existing branch is left as it is. An unknown from returns ports.ErrNotFound.
func (c *Client) EnsureBranch(ctx context.Context, dir, name, from string) (bool, error) {
	if err := validBranch(name); err != nil {
		return false, err
	}
	if err := c.requireRepo(ctx, dir); err != nil {
		return false, err
	}
	if c.hasBranch(ctx, dir, name) {
		return false, nil
	}
	sha, err := c.RevParse(ctx, dir, from)
	if err != nil {
		return false, err
	}
	_, err = c.out(ctx, dir, "branch", "--quiet", name, sha)
	return err == nil, err
}

// HasBranch reports whether refs/heads/name exists.
func (c *Client) HasBranch(ctx context.Context, dir, name string) bool {
	return validBranch(name) == nil && c.hasBranch(ctx, dir, name)
}

func cleanPath(p string) (string, error) {
	if strings.ContainsAny(p, "\x00\r\n") {
		return "", invalid("path %q is not allowed", p)
	}
	p = strings.Trim(p, "/")
	if p == "" || p == "." {
		return "", nil
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return "", invalid("path %q leaves the repository", p)
		}
	}
	return path.Clean(p), nil
}

// object names the git object at rev:path after checking the revision exists.
func (c *Client) object(ctx context.Context, dir, rev, p string) (obj, kind string, err error) {
	if err := c.requireRepo(ctx, dir); err != nil {
		return "", "", err
	}
	sha, err := c.RevParse(ctx, dir, rev)
	if err != nil {
		return "", "", err
	}
	clean, err := cleanPath(p)
	if err != nil {
		return "", "", err
	}
	obj = sha + ":" + clean
	if clean == "" {
		obj = sha + "^{tree}"
	}
	kind, err = c.out(ctx, dir, "cat-file", "-t", obj)
	if err != nil {
		if exitCode(err) == 128 {
			return "", "", fmt.Errorf("%w: git: %s at %s", ports.ErrNotFound, p, rev)
		}
		return "", "", err
	}
	return obj, kind, nil
}

// ListTree lists the entries directly under p at rev, as repository-relative
// paths. A path that names a file returns that one file. A missing path
// returns ports.ErrNotFound.
func (c *Client) ListTree(ctx context.Context, dir, rev, p string) ([]common.RepoFile, error) {
	obj, kind, err := c.object(ctx, dir, rev, p)
	if err != nil {
		return nil, err
	}
	clean, _ := cleanPath(p)
	if kind == "blob" {
		size, err := c.out(ctx, dir, "cat-file", "-s", obj)
		if err != nil {
			return nil, err
		}
		n, _ := strconv.ParseInt(size, 10, 64)
		return []common.RepoFile{{Path: clean, Size: n}}, nil
	}
	raw, err := c.exec(ctx, invocation{dir: dir, args: []string{"ls-tree", "-z", "-l", obj}})
	if err != nil {
		return nil, err
	}
	var files []common.RepoFile
	for _, rec := range strings.Split(string(raw), "\x00") {
		if rec == "" {
			continue
		}
		meta, name, ok := strings.Cut(rec, "\t")
		if !ok {
			return nil, fmt.Errorf("git: unexpected ls-tree output")
		}
		f := strings.Fields(meta)
		if len(f) < 4 {
			return nil, fmt.Errorf("git: unexpected ls-tree output")
		}
		entry := common.RepoFile{Path: path.Join(clean, name), IsDir: f[1] != "blob"}
		if f[1] == "blob" {
			entry.Size, _ = strconv.ParseInt(f[3], 10, 64)
		}
		files = append(files, entry)
	}
	return files, nil
}

// ShowFile returns the content of the file p at rev. A missing path, or a
// directory, returns ports.ErrNotFound.
func (c *Client) ShowFile(ctx context.Context, dir, rev, p string) ([]byte, error) {
	obj, kind, err := c.object(ctx, dir, rev, p)
	if err != nil {
		return nil, err
	}
	if kind != "blob" {
		return nil, fmt.Errorf("%w: git: %s at %s is not a file", ports.ErrNotFound, p, rev)
	}
	return c.exec(ctx, invocation{dir: dir, args: []string{"cat-file", "blob", obj}})
}

var blameHeader = regexp.MustCompile(`^([0-9a-f]{40,64}) \d+ (\d+)`)

// Blame attributes each line of the file p at rev to its author and commit.
func (c *Client) Blame(ctx context.Context, dir, rev, p string) ([]common.BlameLine, error) {
	_, kind, err := c.object(ctx, dir, rev, p)
	if err != nil {
		return nil, err
	}
	if kind != "blob" {
		return nil, fmt.Errorf("%w: git: %s at %s is not a file", ports.ErrNotFound, p, rev)
	}
	clean, _ := cleanPath(p)
	sha, err := c.RevParse(ctx, dir, rev)
	if err != nil {
		return nil, err
	}
	raw, err := c.exec(ctx, invocation{dir: dir, args: []string{"blame", "--line-porcelain", sha, "--", clean}})
	if err != nil {
		return nil, err
	}
	var (
		lines []common.BlameLine
		cur   common.BlameLine
	)
	for _, l := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(l, "\t"):
			lines = append(lines, cur)
		case blameHeader.MatchString(l):
			m := blameHeader.FindStringSubmatch(l)
			n, _ := strconv.Atoi(m[2])
			cur = common.BlameLine{Line: n, Commit: m[1]}
		case strings.HasPrefix(l, "author "):
			cur.Author = strings.TrimPrefix(l, "author ")
		}
	}
	return lines, nil
}

// Grep returns the files at rev that contain query as a literal, case-insensitively.
func (c *Client) Grep(ctx context.Context, dir, rev, query string) ([]common.RepoFile, error) {
	if query == "" || strings.ContainsAny(query, "\x00\r\n") {
		return nil, invalid("search query is empty or multi-line")
	}
	if err := c.requireRepo(ctx, dir); err != nil {
		return nil, err
	}
	sha, err := c.RevParse(ctx, dir, rev)
	if err != nil {
		return nil, err
	}
	raw, err := c.exec(ctx, invocation{dir: dir, args: []string{"grep", "-I", "-i", "-l", "-z", "--fixed-strings", "-e", query, sha, "--"}})
	if err != nil {
		if exitCode(err) == 1 {
			return nil, nil
		}
		return nil, err
	}
	var files []common.RepoFile
	for _, rec := range strings.Split(string(raw), "\x00") {
		if p := strings.TrimPrefix(rec, sha+":"); rec != "" {
			files = append(files, common.RepoFile{Path: p})
		}
	}
	return files, nil
}

// IsBare reports whether dir is the root of a bare repository. It returns
// ports.ErrNotFound when dir is not a repository root.
func (c *Client) IsBare(ctx context.Context, dir string) (bool, error) {
	return c.repoState(ctx, dir)
}
