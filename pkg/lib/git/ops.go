package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Trailer keys FORGE-QA writes on its commits.
const (
	TrailerTicket = "Forge-Ticket"
	TrailerPass   = "Forge-QA-Pass"
	TrailerSkill  = "Forge-Skill"
)

// ErrProtectedBranch is returned by Push for a branch FORGE-QA may not write. It
// also matches ports.ErrPolicyDenied.
var ErrProtectedBranch = fmt.Errorf("git: protected branch: %w", ports.ErrPolicyDenied)

var (
	pushableRE   = regexp.MustCompile(`^(qa|feature)/.+`)
	trailerKeyRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)
	trailerRE    = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9-]*):[ \t]*(.*)$`)
)

// Clone clones url into dir and checks out ref (a branch, a tag or a sha; empty
// means the default branch) with the client's default Options.
func (c *Client) Clone(ctx context.Context, url, dir, ref string) error {
	return c.CloneOpts(ctx, url, dir, ref, c.cfg.Options)
}

// CloneOpts is Clone with explicit Options: a shallow depth and a token.
func (c *Client) CloneOpts(ctx context.Context, url, dir, ref string, o Options) error {
	if err := checkURL(url); err != nil {
		return err
	}
	if err := checkDir(dir); err != nil {
		return err
	}
	if ref != "" {
		if err := checkRev(ref); err != nil {
			return err
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("%w: %v", ports.ErrInvalid, err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		return fmt.Errorf("git: create parent of clone dir: %w", err)
	}
	creds, err := c.newCredentials(o.Token, o.TokenUser, []string{url})
	if err != nil {
		return err
	}
	defer creds.remove()

	clone := func(branch string) error {
		args := []string{"clone", "--quiet", "--no-tags"}
		if o.Depth > 0 {
			args = append(args, "--depth", strconv.Itoa(o.Depth))
		}
		if branch != "" {
			args = append(args, "--branch", branch)
		}
		args = append(args, "--", url, abs)
		_, err := c.run(ctx, call{op: "clone", dir: filepath.Dir(abs), args: args, creds: creds, secret: o.Token})
		return err
	}
	err = clone(ref)
	if err != nil && ref != "" && errors.Is(err, ports.ErrNotFound) {
		// --branch takes a branch or a tag, not a sha: clone the default branch, then reach ref.
		_ = os.RemoveAll(abs)
		if err = clone(""); err != nil {
			return err
		}
		return c.CheckoutOpts(ctx, abs, ref, o)
	}
	return err
}

// Fetch fetches every remote of the repository in dir with the client's default Options.
func (c *Client) Fetch(ctx context.Context, dir string) error {
	return c.FetchOpts(ctx, dir, c.cfg.Options)
}

// FetchOpts is Fetch with explicit Options (the token).
func (c *Client) FetchOpts(ctx context.Context, dir string, o Options) error {
	if err := checkDir(dir); err != nil {
		return err
	}
	creds, err := c.newCredentials(o.Token, o.TokenUser, c.remoteURLs(ctx, dir))
	if err != nil {
		return err
	}
	defer creds.remove()
	_, err = c.run(ctx, call{op: "fetch", dir: dir, args: []string{"fetch", "--quiet", "--all", "--prune", "--no-tags"}, creds: creds, secret: o.Token})
	return err
}

// Checkout switches the working tree in dir to ref with the client's default Options.
func (c *Client) Checkout(ctx context.Context, dir, ref string) error {
	return c.CheckoutOpts(ctx, dir, ref, c.cfg.Options)
}

// CheckoutOpts is Checkout with explicit Options. A ref the clone does not have,
// which is the usual case in a shallow clone, is fetched from origin first.
func (c *Client) CheckoutOpts(ctx context.Context, dir, ref string, o Options) error {
	if err := checkDir(dir); err != nil {
		return err
	}
	if err := checkRev(ref); err != nil {
		return err
	}
	_, err := c.run(ctx, call{op: "checkout", dir: dir, args: []string{"checkout", "--quiet", ref, "--"}})
	if err == nil || !errors.Is(err, ports.ErrNotFound) {
		return err
	}
	creds, cerr := c.newCredentials(o.Token, o.TokenUser, c.remoteURLs(ctx, dir))
	if cerr != nil {
		return cerr
	}
	defer creds.remove()
	fetch := []string{"fetch", "--quiet", "--no-tags"}
	if o.Depth > 0 {
		fetch = append(fetch, "--depth", strconv.Itoa(o.Depth))
	}
	fetch = append(fetch, "origin", ref)
	if _, ferr := c.run(ctx, call{op: "fetch", dir: dir, args: fetch, creds: creds, secret: o.Token}); ferr != nil {
		return err
	}
	_, err = c.run(ctx, call{op: "checkout", dir: dir, args: []string{"checkout", "--quiet", "--detach", "FETCH_HEAD", "--"}})
	return err
}

// CreateBranch creates branch name at HEAD and switches to it. An existing
// branch is ports.ErrConflict.
func (c *Client) CreateBranch(ctx context.Context, dir, name string) error {
	if err := checkDir(dir); err != nil {
		return err
	}
	if err := checkBranch(name); err != nil {
		return err
	}
	if _, err := c.run(ctx, call{op: "rev-parse", dir: dir, args: []string{"rev-parse", "--verify", "--quiet", "refs/heads/" + name}}); err == nil {
		return fmt.Errorf("%w: branch %s exists", ports.ErrConflict, name)
	} else if exitCode(err) != 1 {
		return err
	}
	_, err := c.run(ctx, call{op: "checkout", dir: dir, args: []string{"checkout", "--quiet", "-b", name}})
	return err
}

// Add stages paths, taken literally (no pathspec magic). A path git does not know is ports.ErrNotFound.
func (c *Client) Add(ctx context.Context, dir string, paths ...string) error {
	if err := checkDir(dir); err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("%w: no paths to add", ports.ErrInvalid)
	}
	_, err := c.run(ctx, call{op: "add", dir: dir, args: append([]string{"add", "--"}, paths...)})
	return err
}

// Commit commits the staged changes with message and trailers and returns the new
// sha. The author is the client's identity. Nothing staged is ports.ErrNothingToCommit.
func (c *Client) Commit(ctx context.Context, dir, message string, trailers map[string]string) (string, error) {
	if err := checkDir(dir); err != nil {
		return "", err
	}
	full, err := FormatMessage(message, trailers)
	if err != nil {
		return "", err
	}
	if _, err := c.run(ctx, call{op: "diff", dir: dir, args: []string{"diff", "--cached", "--quiet"}}); err == nil {
		return "", ports.ErrNothingToCommit
	} else if exitCode(err) != 1 {
		return "", err
	}
	args := []string{"commit", "--quiet", "--no-verify", "--no-gpg-sign", "--cleanup=whitespace", "-F", "-"}
	if _, err := c.run(ctx, call{op: "commit", dir: dir, args: args, stdin: full}); err != nil {
		return "", err
	}
	return c.HeadSha(ctx, dir)
}

// FormatMessage appends trailers to message, one per line after a blank line:
// Forge-Ticket, Forge-QA-Pass and Forge-Skill first, the rest sorted by key.
func FormatMessage(message string, trailers map[string]string) (string, error) {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return "", fmt.Errorf("%w: empty commit message", ports.ErrInvalid)
	}
	if strings.ContainsRune(msg, 0) {
		return "", fmt.Errorf("%w: commit message contains NUL", ports.ErrInvalid)
	}
	keys := make([]string, 0, len(trailers))
	for k, v := range trailers {
		if !trailerKeyRE.MatchString(k) {
			return "", fmt.Errorf("%w: invalid trailer key %q", ports.ErrInvalid, k)
		}
		if strings.ContainsAny(v, "\r\n") || strings.TrimSpace(v) == "" {
			return "", fmt.Errorf("%w: trailer %s needs a single-line value", ports.ErrInvalid, k)
		}
		keys = append(keys, k)
	}
	rank := map[string]int{TrailerTicket: 0, TrailerPass: 1, TrailerSkill: 2}
	sort.Slice(keys, func(i, j int) bool {
		ri, iok := rank[keys[i]]
		rj, jok := rank[keys[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		}
		return keys[i] < keys[j]
	})
	var b strings.Builder
	b.WriteString(msg)
	b.WriteString("\n")
	if len(keys) > 0 {
		b.WriteString("\n")
		for _, k := range keys {
			b.WriteString(k + ": " + strings.TrimSpace(trailers[k]) + "\n")
		}
	}
	return b.String(), nil
}

// Push pushes branch to remote with the client's default Options.
func (c *Client) Push(ctx context.Context, dir, remote, branch string) error {
	return c.PushOpts(ctx, dir, remote, branch, c.cfg.Options)
}

// PushOpts pushes branch to remote. Only qa/* and feature/* branches go out
// unless o.AllowAny is set; main and master never do. The check runs before git
// is started, so a refused push makes no network call. Pushes are never forced.
func (c *Client) PushOpts(ctx context.Context, dir, remote, branch string, o Options) error {
	if err := checkDir(dir); err != nil {
		return err
	}
	name := strings.TrimPrefix(branch, "refs/heads/")
	if strings.EqualFold(name, "main") || strings.EqualFold(name, "master") || strings.EqualFold(name, "HEAD") {
		return fmt.Errorf("%w: %s", ErrProtectedBranch, name)
	}
	if err := checkBranch(name); err != nil {
		return err
	}
	if !o.AllowAny && !pushableRE.MatchString(name) {
		return fmt.Errorf("%w: %s is neither qa/* nor feature/*", ErrProtectedBranch, name)
	}
	if err := checkURL(remote); err != nil {
		return err
	}
	urls := append(c.remoteURLs(ctx, dir), remote)
	creds, err := c.newCredentials(o.Token, o.TokenUser, urls)
	if err != nil {
		return err
	}
	defer creds.remove()
	spec := "refs/heads/" + name + ":refs/heads/" + name
	_, err = c.run(ctx, call{op: "push", dir: dir, args: []string{"push", "--quiet", "--", remote, spec}, creds: creds, secret: o.Token})
	return err
}

// Diff returns the patch from base to head and the paths it touches, with
// renames detected. The patch applies with `git apply` to the tree of base.
func (c *Client) Diff(ctx context.Context, dir, base, head string) (common.DiffResult, error) {
	if err := checkDir(dir); err != nil {
		return common.DiffResult{}, err
	}
	if err := checkRev(base); err != nil {
		return common.DiffResult{}, err
	}
	if err := checkRev(head); err != nil {
		return common.DiffResult{}, err
	}
	flags := []string{"--find-renames", "--no-ext-diff", "--no-textconv"}
	names, err := c.run(ctx, call{op: "diff", dir: dir, args: append(append([]string{"diff", "--name-status", "-z"}, flags...), base, head, "--")})
	if err != nil {
		return common.DiffResult{}, err
	}
	patch, err := c.run(ctx, call{op: "diff", dir: dir, args: append(append([]string{"diff", "--no-color", "--binary", "--full-index"}, flags...), base, head, "--")})
	if err != nil {
		return common.DiffResult{}, err
	}
	files, err := parseNameStatus(names.stdout)
	if err != nil {
		return common.DiffResult{}, err
	}
	return common.DiffResult{Patch: string(patch.stdout), Files: files}, nil
}

// HeadSha returns the sha of HEAD.
func (c *Client) HeadSha(ctx context.Context, dir string) (string, error) {
	if err := checkDir(dir); err != nil {
		return "", err
	}
	res, err := c.run(ctx, call{op: "rev-parse", dir: dir, args: []string{"rev-parse", "--verify", "HEAD"}})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(res.stdout)), nil
}

// Commit is one entry of Log.
type Commit struct {
	SHA      string
	Author   string
	Email    string
	Time     time.Time
	Subject  string
	Message  string
	Trailers map[string]string
}

// Log returns up to limit commits reachable from ref, newest first. A limit of 0 means 100.
func (c *Client) Log(ctx context.Context, dir, ref string, limit int) ([]Commit, error) {
	if err := checkDir(dir); err != nil {
		return nil, err
	}
	if ref == "" {
		ref = "HEAD"
	}
	if err := checkRev(ref); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	const format = "%H%x1f%an%x1f%ae%x1f%aI%x1f%B%x1e"
	res, err := c.run(ctx, call{op: "log", dir: dir, args: []string{"log", "--max-count=" + strconv.Itoa(limit), "--format=" + format, ref, "--"}})
	if err != nil {
		return nil, err
	}
	var out []Commit
	for _, rec := range strings.Split(string(res.stdout), "\x1e") {
		rec = strings.TrimLeft(rec, "\n")
		if strings.TrimSpace(rec) == "" {
			continue
		}
		f := strings.SplitN(rec, "\x1f", 5)
		if len(f) != 5 {
			return nil, fmt.Errorf("git: unexpected log record")
		}
		when, _ := time.Parse(time.RFC3339, f[3])
		msg := strings.TrimSpace(f[4])
		subject, _, _ := strings.Cut(msg, "\n")
		out = append(out, Commit{SHA: f[0], Author: f[1], Email: f[2], Time: when, Subject: subject, Message: msg, Trailers: ParseTrailers(msg)})
	}
	return out, nil
}

// IsSelfCommit reports whether sha carries the Forge-QA-Pass trailer, which is
// what the self-push guard looks for.
func (c *Client) IsSelfCommit(ctx context.Context, dir, sha string) (bool, error) {
	if err := checkDir(dir); err != nil {
		return false, err
	}
	if err := checkRev(sha); err != nil {
		return false, err
	}
	res, err := c.run(ctx, call{op: "log", dir: dir, args: []string{"log", "-1", "--format=%B", sha, "--"}})
	if err != nil {
		return false, err
	}
	_, ok := ParseTrailers(string(res.stdout))[TrailerPass]
	return ok, nil
}

// ParseTrailers returns the trailer block at the end of a commit message: the
// last paragraph when every line of it is "Key: value". A later duplicate key wins.
func ParseTrailers(message string) map[string]string {
	paras := strings.Split(strings.TrimSpace(strings.ReplaceAll(message, "\r\n", "\n")), "\n\n")
	if len(paras) < 2 {
		return map[string]string{}
	}
	out := map[string]string{}
	for _, line := range strings.Split(paras[len(paras)-1], "\n") {
		m := trailerRE.FindStringSubmatch(line)
		if m == nil {
			return map[string]string{}
		}
		out[m[1]] = strings.TrimSpace(m[2])
	}
	return out
}
