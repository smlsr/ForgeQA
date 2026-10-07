package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Trailer keys FORGE-QA writes into the commits it authors.
const (
	TrailerTicket = "Forge-Ticket"
	TrailerPass   = "Forge-QA-Pass"
	TrailerSkill  = "Forge-Skill"
)

// Identity the commits are authored with unless WithAuthor overrides it.
const (
	DefaultAuthorName  = "Forge QA"
	DefaultAuthorEmail = "forge-qa@forge-qa.local"
	defaultTokenUser   = "x-access-token"
)

// ErrProtectedBranch means Push refused a branch that FORGE-QA may not write.
var ErrProtectedBranch = errors.New("git: protected branch")

// Error is a git command that failed. Stderr has the token removed.
type Error struct {
	Op       string
	ExitCode int
	Stderr   string
	Err      error
}

// Error implements error.
func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" && e.Err != nil {
		msg = e.Err.Error()
	}
	return fmt.Sprintf("git %s: exit %d: %s", e.Op, e.ExitCode, msg)
}

// Unwrap returns the underlying process error.
func (e *Error) Unwrap() error { return e.Err }

// Client runs git. It is safe for concurrent use; each call is its own process.
type Client struct {
	bin         string
	authorName  string
	authorEmail string
	depth       int
	token       string
	tokenUser   string
	allowAny    bool
	tmpDir      string
	env         []string
}

var _ ports.Git = (*Client)(nil)

// Option tunes New.
type Option func(*Client)

// WithBinary sets the git executable, default "git" from PATH.
func WithBinary(path string) Option { return func(c *Client) { c.bin = path } }

// WithAuthor sets the author and committer of the commits Commit creates.
func WithAuthor(name, email string) Option {
	return func(c *Client) { c.authorName, c.authorEmail = name, email }
}

// WithDepth makes Clone shallow. Zero clones the full history.
func WithDepth(n int) Option { return func(c *Client) { c.depth = n } }

// WithToken sets the token Clone, Fetch and Push present to an http(s) remote.
// It is written to a 0600 file for the length of one command and never reaches
// an argument list or .git/config.
func WithToken(token string) Option { return func(c *Client) { c.token = token } }

// WithTokenUser sets the user name that goes with the token, default x-access-token.
func WithTokenUser(user string) Option { return func(c *Client) { c.tokenUser = user } }

// WithAllowAny lets Push write branches outside qa/ and feature/. main and
// master stay protected.
func WithAllowAny(allow bool) Option { return func(c *Client) { c.allowAny = allow } }

// WithTempDir sets where the credential directory is created, default os.TempDir.
func WithTempDir(dir string) Option { return func(c *Client) { c.tmpDir = dir } }

// WithEnv adds KEY=value entries to the environment of every git process.
func WithEnv(env ...string) Option { return func(c *Client) { c.env = append(c.env, env...) } }

// New returns a Client.
func New(opts ...Option) *Client {
	c := &Client{bin: "git", authorName: DefaultAuthorName, authorEmail: DefaultAuthorEmail, tokenUser: defaultTokenUser}
	for _, o := range opts {
		o(c)
	}
	return c
}

type invocation struct {
	dir     string
	args    []string
	stdin   io.Reader
	env     []string
	secrets []string
}

// baseConfig is applied to every process: no hooks from the repository under
// test, no ext:: transport, no pager.
var baseConfig = []string{
	"-c", "core.hooksPath=" + os.DevNull,
	"-c", "protocol.ext.allow=never",
	"-c", "core.pager=cat",
	"-c", "core.fsmonitor=false",
	"-c", "commit.gpgsign=false",
}

func (c *Client) exec(ctx context.Context, inv invocation) ([]byte, error) {
	args := make([]string, 0, len(baseConfig)+len(inv.args))
	args = append(args, baseConfig...)
	args = append(args, inv.args...)
	op := opName(inv.args)

	cmd := exec.CommandContext(ctx, c.bin, args...)
	cmd.Dir = inv.dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	cmd.Env = append(cmd.Env, c.env...)
	cmd.Env = append(cmd.Env, inv.env...)
	cmd.Stdin = inv.stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = 5 * time.Second

	start := time.Now()
	err := cmd.Run()
	logger := log.FromCtx(ctx)
	ev := logger.Debug().Str("module", "git").Str("op", op).Int64("duration_ms", time.Since(start).Milliseconds())
	if err != nil {
		code := -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		ev.Int("exit", code).Msg("git_exec_failed")
		return nil, &Error{Op: op, ExitCode: code, Stderr: scrub(stderr.String(), inv.secrets), Err: err}
	}
	ev.Int("exit", 0).Msg("git_exec")
	return stdout.Bytes(), nil
}

func (c *Client) out(ctx context.Context, dir string, args ...string) (string, error) {
	b, err := c.exec(ctx, invocation{dir: dir, args: args})
	return strings.TrimSpace(string(b)), err
}

// opName names a command for logs and errors: the first word that is not a
// -c option or its value.
func opName(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" {
			i++
			continue
		}
		return args[i]
	}
	return ""
}

func scrub(s string, secrets []string) string {
	for _, sec := range secrets {
		if sec != "" {
			s = strings.ReplaceAll(s, sec, "***")
		}
	}
	return s
}

func exitCode(err error) int {
	var ge *Error
	if errors.As(err, &ge) {
		return ge.ExitCode
	}
	return -1
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: git: %s", ports.ErrInvalid, fmt.Sprintf(format, a...))
}

var hexRev = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func validRev(rev string) error {
	if rev == "" {
		return invalid("empty revision")
	}
	if strings.HasPrefix(rev, "-") || strings.ContainsAny(rev, ": \t\r\n\x00") {
		return invalid("revision %q is not allowed", rev)
	}
	return nil
}

func validURL(raw string) error {
	if raw == "" {
		return invalid("empty url")
	}
	if strings.HasPrefix(raw, "-") || (strings.Contains(raw, "::") && !strings.Contains(raw, "://")) || strings.ContainsAny(raw, "\r\n\x00") {
		return invalid("url is not allowed")
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return invalid("url does not parse")
		}
		if u.User != nil {
			if _, has := u.User.Password(); has {
				return invalid("url must not carry a password; pass a token instead")
			}
		}
	}
	return nil
}

// repoState checks that dir is the root of a repository and says whether it is bare.
func (c *Client) repoState(ctx context.Context, dir string) (bare bool, err error) {
	if fi, statErr := os.Stat(dir); statErr != nil || !fi.IsDir() {
		return false, fmt.Errorf("%w: git: %s is not a directory", ports.ErrNotFound, dir)
	}
	out, err := c.out(ctx, dir, "rev-parse", "--is-bare-repository", "--show-prefix")
	if err != nil {
		return false, fmt.Errorf("%w: git: %s is not a repository", ports.ErrNotFound, dir)
	}
	lines := strings.Split(out, "\n")
	if len(lines) > 1 && strings.TrimSpace(lines[1]) != "" {
		return false, invalid("%s is inside a repository but is not its root", dir)
	}
	return lines[0] == "true", nil
}

func (c *Client) requireRepo(ctx context.Context, dir string) error {
	_, err := c.repoState(ctx, dir)
	return err
}

func (c *Client) requireWorkTree(ctx context.Context, dir string) error {
	bare, err := c.repoState(ctx, dir)
	if err != nil {
		return err
	}
	if bare {
		return invalid("%s is a bare repository", dir)
	}
	return nil
}
