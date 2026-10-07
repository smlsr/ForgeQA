package git

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// CloneOptions overrides the Client defaults for one clone. A zero field keeps
// the Client's value.
type CloneOptions struct {
	// Depth makes the clone shallow.
	Depth int
	// Token is presented to an http(s) remote for this clone only.
	Token string
}

// Clone implements ports.Git: it clones url into dir and checks out ref (a
// branch, a tag or a full commit sha; empty keeps the remote's default branch).
func (c *Client) Clone(ctx context.Context, url, dir, ref string) error {
	return c.CloneWith(ctx, url, dir, ref, CloneOptions{})
}

// CloneWith clones like Clone with per-call depth and token.
func (c *Client) CloneWith(ctx context.Context, url, dir, ref string, opts CloneOptions) error {
	if err := validURL(url); err != nil {
		return err
	}
	if dir == "" || strings.HasPrefix(dir, "-") {
		return invalid("clone target %q is not allowed", dir)
	}
	if ref != "" {
		if err := validRev(ref); err != nil {
			return err
		}
	}
	depth, token := c.depth, c.token
	if opts.Depth > 0 {
		depth = opts.Depth
	}
	if opts.Token != "" {
		token = opts.Token
	}
	byCommit := hexRev.MatchString(ref)
	args := []string{"clone", "--quiet"}
	if depth > 0 {
		args = append(args, "--depth", strconv.Itoa(depth))
	}
	if ref != "" && !byCommit {
		args = append(args, "--branch", ref)
	}
	args = append(args, "--", url, dir)
	if err := c.network(ctx, "", token, args...); err != nil {
		return err
	}
	if !byCommit {
		return nil
	}
	if depth > 0 {
		if err := c.network(ctx, dir, token, "fetch", "--quiet", "--depth", strconv.Itoa(depth), "origin", ref); err != nil {
			return err
		}
	}
	_, err := c.out(ctx, dir, "checkout", "--quiet", "--detach", ref)
	return err
}

// Fetch implements ports.Git: it fetches every remote and prunes deleted branches.
func (c *Client) Fetch(ctx context.Context, dir string) error {
	if err := c.requireRepo(ctx, dir); err != nil {
		return err
	}
	return c.network(ctx, dir, c.token, "fetch", "--quiet", "--all", "--prune")
}

// FetchRef fetches one ref from origin into a clone that does not have it, for
// a shallow clone that only holds the default branch. A branch is stored as
// origin/<ref>; a tag or a commit sha is fetched on its own. It returns the
// commit sha the ref points at. A zero depth fetches the full history.
func (c *Client) FetchRef(ctx context.Context, dir, ref string, depth int) (string, error) {
	if err := validRev(ref); err != nil {
		return "", err
	}
	if err := c.requireRepo(ctx, dir); err != nil {
		return "", err
	}
	args := []string{"fetch", "--quiet"}
	if depth > 0 {
		args = append(args, "--depth", strconv.Itoa(depth))
	}
	if !hexRev.MatchString(ref) {
		branch := append(append([]string{}, args...), "origin", "+refs/heads/"+ref+":refs/remotes/origin/"+ref)
		if err := c.network(ctx, dir, c.token, branch...); err == nil {
			return c.RevParse(ctx, dir, "origin/"+ref)
		}
	}
	if err := c.network(ctx, dir, c.token, append(args, "origin", ref)...); err != nil {
		return "", err
	}
	return c.RevParse(ctx, dir, "FETCH_HEAD")
}

// Checkout implements ports.Git.
func (c *Client) Checkout(ctx context.Context, dir, ref string) error {
	if err := validRev(ref); err != nil {
		return err
	}
	if err := c.requireWorkTree(ctx, dir); err != nil {
		return err
	}
	_, err := c.out(ctx, dir, "checkout", "--quiet", ref, "--")
	return err
}

// CreateBranch implements ports.Git. An existing branch returns ports.ErrConflict.
func (c *Client) CreateBranch(ctx context.Context, dir, name string) error {
	if err := validBranch(name); err != nil {
		return err
	}
	if err := c.requireWorkTree(ctx, dir); err != nil {
		return err
	}
	if c.hasBranch(ctx, dir, name) {
		return fmt.Errorf("%w: git: branch %s exists", ports.ErrConflict, name)
	}
	_, err := c.out(ctx, dir, "checkout", "--quiet", "-b", name)
	return err
}

// Add implements ports.Git.
func (c *Client) Add(ctx context.Context, dir string, paths ...string) error {
	if len(paths) == 0 {
		return invalid("nothing to add")
	}
	for _, p := range paths {
		if p == "" || strings.ContainsAny(p, "\x00\r\n") {
			return invalid("path %q is not allowed", p)
		}
	}
	if err := c.requireWorkTree(ctx, dir); err != nil {
		return err
	}
	args := append([]string{"add", "--"}, paths...)
	_, err := c.out(ctx, dir, args...)
	return err
}

// Commit implements ports.Git. The author and committer are the Client's
// identity. Trailers are appended as a trailer block, Forge-Ticket,
// Forge-QA-Pass and Forge-Skill first, the others sorted.
func (c *Client) Commit(ctx context.Context, dir, message string, trailers map[string]string) (string, error) {
	msg, err := composeMessage(message, trailers)
	if err != nil {
		return "", err
	}
	if err := c.requireWorkTree(ctx, dir); err != nil {
		return "", err
	}
	if _, err := c.exec(ctx, invocation{dir: dir, args: []string{"diff", "--cached", "--quiet"}}); err == nil {
		return "", ports.ErrNothingToCommit
	} else if exitCode(err) != 1 {
		return "", err
	}
	env := []string{
		"GIT_AUTHOR_NAME=" + c.authorName, "GIT_AUTHOR_EMAIL=" + c.authorEmail,
		"GIT_COMMITTER_NAME=" + c.authorName, "GIT_COMMITTER_EMAIL=" + c.authorEmail,
	}
	if _, err := c.exec(ctx, invocation{dir: dir, args: []string{"commit", "--quiet", "--no-verify", "--cleanup=whitespace", "-F", "-"}, stdin: strings.NewReader(msg), env: env}); err != nil {
		return "", err
	}
	return c.HeadSha(ctx, dir)
}

var trailerOrder = []string{TrailerTicket, TrailerPass, TrailerSkill}

func composeMessage(message string, trailers map[string]string) (string, error) {
	body := strings.TrimRight(message, " \t\r\n")
	if body == "" {
		return "", invalid("empty commit message")
	}
	if strings.Contains(body, "\x00") {
		return "", invalid("commit message contains NUL")
	}
	if len(trailers) == 0 {
		return body + "\n", nil
	}
	for k, v := range trailers {
		if !validTrailerKey(k) {
			return "", invalid("trailer key %q is not allowed", k)
		}
		if strings.ContainsAny(v, "\r\n\x00") || strings.TrimSpace(v) == "" {
			return "", invalid("trailer %s has an empty or multi-line value", k)
		}
	}
	keys := make([]string, 0, len(trailers))
	seen := map[string]bool{}
	for _, k := range trailerOrder {
		if _, ok := trailers[k]; ok {
			keys = append(keys, k)
			seen[k] = true
		}
	}
	var rest []string
	for k := range trailers {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	keys = append(keys, rest...)
	var b strings.Builder
	b.WriteString(body)
	b.WriteString("\n\n")
	for _, k := range keys {
		b.WriteString(k + ": " + strings.TrimSpace(trailers[k]) + "\n")
	}
	return b.String(), nil
}

func validTrailerKey(k string) bool {
	if k == "" || !isAlpha(k[0]) {
		return false
	}
	for i := 0; i < len(k); i++ {
		if !isAlpha(k[i]) && !(k[i] >= '0' && k[i] <= '9') && k[i] != '-' {
			return false
		}
	}
	return true
}

func isAlpha(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// HeadSha implements ports.Git.
func (c *Client) HeadSha(ctx context.Context, dir string) (string, error) {
	if err := c.requireRepo(ctx, dir); err != nil {
		return "", err
	}
	return c.out(ctx, dir, "rev-parse", "--verify", "HEAD^{commit}")
}

// IsSelfCommit implements ports.Git: a commit carrying the Forge-QA-Pass
// trailer was authored by FORGE-QA, so a push webhook for it must not start a run.
func (c *Client) IsSelfCommit(ctx context.Context, dir, sha string) (bool, error) {
	if err := validRev(sha); err != nil {
		return false, err
	}
	if err := c.requireRepo(ctx, dir); err != nil {
		return false, err
	}
	if _, err := c.RevParse(ctx, dir, sha); err != nil {
		return false, err
	}
	out, err := c.out(ctx, dir, "log", "-1", "--format=%(trailers:key="+TrailerPass+",valueonly,unfold)", sha, "--")
	if err != nil {
		return false, err
	}
	return out != "", nil
}

// Push implements ports.Git. Only qa/* and feature/* branches may be pushed,
// other names need WithAllowAny, and main and master never. A refused push
// starts no git process. The push is never forced.
func (c *Client) Push(ctx context.Context, dir, remote, branch string) error {
	name, err := c.checkPushable(branch)
	if err != nil {
		return err
	}
	if remote == "" || strings.HasPrefix(remote, "-") {
		return invalid("remote %q is not allowed", remote)
	}
	if err := validURL(remote); err != nil {
		return err
	}
	if err := c.requireRepo(ctx, dir); err != nil {
		return err
	}
	ref := "refs/heads/" + name
	return c.network(ctx, dir, c.token, "push", "--quiet", "--", remote, ref+":"+ref)
}

// Reset discards every local change in dir and removes untracked files, the
// state a cached clone must be in before the next user.
func (c *Client) Reset(ctx context.Context, dir string) error {
	if err := c.requireWorkTree(ctx, dir); err != nil {
		return err
	}
	if _, err := c.out(ctx, dir, "reset", "--quiet", "--hard"); err != nil {
		return err
	}
	_, err := c.out(ctx, dir, "clean", "--quiet", "-fdx")
	return err
}
