package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Identity of the commits FORGE-QA authors.
const (
	DefaultAuthorName  = "Forge QA"
	DefaultAuthorEmail = "forge-qa@forge-qa.invalid"
)

// DefaultTokenUser is the user name sent with a token. Bitbucket, GitHub and
// GitLab accept any non-empty name next to an access token.
const DefaultTokenUser = "x-access-token"

const defaultTimeout = 5 * time.Minute

// maxStderr bounds the stderr text kept in an Error.
const maxStderr = 1024

// Options tunes the network operations. The zero value is a full clone without a
// token that may push only qa/* and feature/* branches.
type Options struct {
	// Depth is the shallow clone depth; 0 clones the full history.
	Depth int
	// Token is the short-lived access token for https remotes. It is written to a
	// credential file for the duration of one command and never to the config.
	Token string
	// TokenUser is the user name sent with Token; empty means DefaultTokenUser.
	TokenUser string
	// AllowAny lets Push write branches outside qa/* and feature/*. The
	// default branches main and master stay refused.
	AllowAny bool
}

// Config builds a Client.
type Config struct {
	// Bin is the git executable; empty means "git" from PATH.
	Bin string
	// AuthorName and AuthorEmail identify FORGE-QA commits.
	AuthorName  string
	AuthorEmail string
	// Options are the defaults of the ports.Git methods.
	Options Options
	// TempDir holds credential files; empty means os.TempDir().
	TempDir string
	// Timeout bounds one git command; 0 means five minutes.
	Timeout time.Duration
}

// Client runs git. It keeps no state between calls and is safe for concurrent
// use.
type Client struct {
	cfg Config
}

var _ ports.Git = (*Client)(nil)

// New returns a Client with the defaults filled in.
func New(cfg Config) *Client {
	if cfg.Bin == "" {
		cfg.Bin = "git"
	}
	if cfg.AuthorName == "" {
		cfg.AuthorName = DefaultAuthorName
	}
	if cfg.AuthorEmail == "" {
		cfg.AuthorEmail = DefaultAuthorEmail
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	if cfg.TempDir == "" {
		cfg.TempDir = os.TempDir()
	}
	return &Client{cfg: cfg}
}

// Error is a failed git command. Stderr is redacted and cut to 1 KiB; the
// arguments are not kept because a URL may sit in them.
type Error struct {
	Op       string
	ExitCode int
	Stderr   string
	kind     error
}

// Error implements error.
func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		return fmt.Sprintf("git %s: exit %d", e.Op, e.ExitCode)
	}
	return fmt.Sprintf("git %s: exit %d: %s", e.Op, e.ExitCode, msg)
}

// Unwrap exposes the port sentinel the failure maps to, if any.
func (e *Error) Unwrap() error { return e.kind }

// result is the output of one git command.
type result struct {
	stdout []byte
	stderr []byte
}

// call is one git invocation.
type call struct {
	op     string
	dir    string
	args   []string
	stdin  string
	env    []string
	creds  *credentials
	secret string
}

var userinfoRE = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/@\s]+@`)

func (c *Client) run(ctx context.Context, k call) (result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	var dir string
	if k.dir != "" {
		abs, err := filepath.Abs(k.dir)
		if err != nil {
			return result{}, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
		}
		if st, err := os.Stat(abs); err != nil || !st.IsDir() {
			return result{}, fmt.Errorf("%w: %s is not a directory", ports.ErrNotFound, filepath.Base(abs))
		}
		dir = abs
	}

	argv := []string{
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "commit.gpgsign=false",
		"-c", "protocol.ext.allow=never",
		"-c", "core.quotepath=off",
	}
	if k.creds != nil {
		argv = append(argv, "-c", "credential.helper=", "-c", "credential.helper="+k.creds.helper())
	}
	argv = append(argv, k.args...)

	cmd := exec.CommandContext(ctx, c.cfg.Bin, argv...)
	cmd.Dir = dir
	cmd.Env = c.environ(dir, k.env)
	if k.stdin != "" {
		cmd.Stdin = strings.NewReader(k.stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	start := time.Now()
	err := cmd.Run()
	took := time.Since(start)
	res := result{stdout: stdout.Bytes(), stderr: stderr.Bytes()}

	exit := 0
	if err != nil {
		var ee *exec.ExitError
		switch {
		case errors.As(err, &ee):
			exit = ee.ExitCode()
		case ctx.Err() != nil:
			return res, fmt.Errorf("git %s: %w", k.op, ctx.Err())
		default:
			return res, fmt.Errorf("git %s: %w", k.op, err)
		}
	}
	l := log.FromCtx(ctx)
	l.Debug().Str("module", "git").Str("op", k.op).Int("exit", exit).Dur("took", took).Msg("git_command")
	if err == nil {
		return res, nil
	}
	text := c.scrub(string(res.stderr), k.secret)
	if len(text) > maxStderr {
		text = text[:maxStderr]
	}
	return res, &Error{Op: k.op, ExitCode: exit, Stderr: text, kind: classify(text)}
}

// environ returns the environment of one command: nothing inherited from GIT_*,
// no system or global config, no prompts, and discovery that stops at dir.
func (c *Client) environ(dir string, extra []string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_LITERAL_PATHSPECS=1",
		"GIT_OPTIONAL_LOCKS=0",
		"LC_ALL=C",
		"GIT_AUTHOR_NAME="+c.cfg.AuthorName,
		"GIT_AUTHOR_EMAIL="+c.cfg.AuthorEmail,
		"GIT_COMMITTER_NAME="+c.cfg.AuthorName,
		"GIT_COMMITTER_EMAIL="+c.cfg.AuthorEmail,
	)
	if dir != "" {
		env = append(env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
	}
	return append(env, extra...)
}

func (c *Client) scrub(s string, secret string) string {
	if secret != "" {
		s = strings.ReplaceAll(s, secret, redact.Mask)
		if esc := url.QueryEscape(secret); esc != secret {
			s = strings.ReplaceAll(s, esc, redact.Mask)
		}
	}
	s = userinfoRE.ReplaceAllString(s, "${1}"+redact.Mask+"@")
	return redact.String(s)
}

// classify maps git's wording for a missing object or repository to ErrNotFound.
func classify(stderr string) error {
	for _, w := range []string{
		"unknown revision", "bad revision", "Not a valid object name", "not a git repository",
		"did not match any", "bad object", "does not exist in", "exists on disk, but not in",
		"Remote branch", "no such path", "couldn't find remote ref", "invalid object name", "ambiguous argument", "invalid reference",
	} {
		if strings.Contains(stderr, w) {
			return ports.ErrNotFound
		}
	}
	return nil
}

func exitCode(err error) int {
	var ge *Error
	if errors.As(err, &ge) {
		return ge.ExitCode
	}
	return -1
}

var (
	branchRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
	revRE    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/~^@{}-]*$`)
)

// ValidBranch reports whether name is a branch name this package accepts: a
// conservative subset of what git allows.
func ValidBranch(name string) bool {
	switch {
	case !branchRE.MatchString(name), len(name) > 200:
		return false
	case strings.Contains(name, ".."), strings.Contains(name, "//"), strings.Contains(name, "/."):
		return false
	case strings.HasSuffix(name, "/"), strings.HasSuffix(name, "."), strings.HasSuffix(name, ".lock"):
		return false
	}
	return true
}

func checkBranch(name string) error {
	if !ValidBranch(name) {
		return fmt.Errorf("%w: invalid branch name %q", ports.ErrInvalid, name)
	}
	return nil
}

func checkRev(rev string) error {
	if !revRE.MatchString(rev) || len(rev) > 256 {
		return fmt.Errorf("%w: invalid revision %q", ports.ErrInvalid, rev)
	}
	return nil
}

func checkDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("%w: directory is empty", ports.ErrInvalid)
	}
	return nil
}
