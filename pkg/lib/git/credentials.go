package git

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// credentials is the credential.helper=store file of one command. It lives in a
// directory of its own so removing it leaves nothing behind.
type credentials struct {
	dir  string
	file string
}

// helper is the credential.helper value that reads the file.
func (c *credentials) helper() string {
	return "store --file='" + c.file + "'"
}

// remove deletes the file and its directory.
func (c *credentials) remove() {
	if c != nil {
		_ = os.RemoveAll(c.dir)
	}
}

// newCredentials writes one https credential line per distinct host of urls. It
// returns nil when there is no token or no http(s) url: ssh and file remotes do
// not use a credential helper.
func (c *Client) newCredentials(token, user string, urls []string) (*credentials, error) {
	if token == "" {
		return nil, nil
	}
	if user == "" {
		user = DefaultTokenUser
	}
	seen := map[string]bool{}
	var lines []string
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			continue
		}
		entry := url.URL{Scheme: u.Scheme, Host: u.Host, User: url.UserPassword(user, token)}
		line := entry.String()
		if !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil, nil
	}
	dir, err := os.MkdirTemp(c.cfg.TempDir, "qa-git-cred-")
	if err != nil {
		return nil, fmt.Errorf("git: credential dir: %w", err)
	}
	if strings.ContainsAny(dir, "'\n") {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("%w: temp dir path may not contain quotes or newlines", ports.ErrInvalid)
	}
	file := filepath.Join(dir, "credentials")
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("git: credential file: %w", err)
	}
	return &credentials{dir: dir, file: file}, nil
}

// checkURL refuses a url that carries a password or an https user: credentials
// belong in Options.Token.
func checkURL(raw string) error {
	if strings.TrimSpace(raw) == "" || strings.HasPrefix(raw, "-") {
		return fmt.Errorf("%w: invalid repository url", ports.ErrInvalid)
	}
	if !strings.Contains(raw, "://") {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: invalid repository url", ports.ErrInvalid)
	}
	if u.User != nil {
		if _, hasPassword := u.User.Password(); hasPassword || u.Scheme == "http" || u.Scheme == "https" {
			return fmt.Errorf("%w: the repository url must not carry credentials; pass a token option", ports.ErrInvalid)
		}
	}
	return nil
}

// remoteURLs lists the urls configured for the repository in dir.
func (c *Client) remoteURLs(ctx context.Context, dir string) []string {
	res, err := c.run(ctx, call{op: "config", dir: dir, args: []string{"config", "--get-regexp", `^remote\..*\.(push)?url$`}})
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(res.stdout), "\n") {
		if _, v, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			out = append(out, v)
		}
	}
	return out
}
