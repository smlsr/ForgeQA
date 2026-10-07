package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// network runs a command that may talk to a remote. With a token it adds a
// one-shot credential helper that reads the token from a 0600 file in a 0700
// directory; the directory is removed when the command ends, whatever its
// outcome. The token is not in any argument, in the environment or in the
// repository's configuration, because the helper is passed with git -c.
func (c *Client) network(ctx context.Context, dir, token string, args ...string) error {
	if token == "" {
		_, err := c.exec(ctx, invocation{dir: dir, args: args})
		return err
	}
	credDir, err := os.MkdirTemp(c.tmpDir, "forge-qa-git-cred-")
	if err != nil {
		return fmt.Errorf("git: credential dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(credDir) }()
	file := filepath.Join(credDir, "token")
	if err := os.WriteFile(file, []byte(token), 0o600); err != nil {
		return fmt.Errorf("git: credential file: %w", err)
	}
	helper := "!f() { test \"$1\" = get && printf 'username=%s\\npassword=%s\\n' " +
		shellQuote(c.tokenUser) + " \"$(cat " + shellQuote(file) + ")\"; }; f"
	full := append([]string{"-c", "credential.helper=", "-c", "credential.helper=" + helper}, args...)
	_, err = c.exec(ctx, invocation{dir: dir, args: full, secrets: []string{token}})
	return err
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
